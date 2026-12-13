package collector

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"pigradient/server/config"
)

func newTestCollector(t *testing.T, body string) (*Collector, chan SensorRecord) {
	t.Helper()
	target := config.NewTargetStore("http://example.invalid", 1, t.TempDir())
	out := make(chan SensorRecord, 8)
	c := NewCollector(target, out)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	target.SetDeviceURL(srv.URL)
	return c, out
}

func TestPollSkipsZeroedSensorFrame(t *testing.T) {
	// Observed firmware dropouts keep CO2 alive while PM, temperature and
	// humidity all report zero for a few seconds.
	c, out := newTestCollector(t, `{
		"serialno": "f85b1b034824",
		"rco2": 610,
		"pm01": 0, "pm02": 0, "pm10": 0, "pm02Compensated": 0,
		"atmp": 0, "rhum": 0
	}`)

	ok, msg := c.poll(context.Background())
	if !ok || msg != "" {
		t.Fatalf("expected a reachable monitor, got ok=%v msg=%q", ok, msg)
	}
	select {
	case rec := <-out:
		t.Fatalf("zeroed sensor frame was queued: %+v", rec)
	default:
	}
}

func TestPollQueuesCleanAirFrameWithValidClimate(t *testing.T) {
	// PM2.5 may legitimately be zero while temperature and humidity are sane.
	c, out := newTestCollector(t, `{
		"serialno": "f85b1b034824",
		"rco2": 610,
		"pm01": 0, "pm02": 0, "pm10": 0, "pm02Compensated": 3.9,
		"atmp": 24.5, "rhum": 35.8
	}`)

	ok, msg := c.poll(context.Background())
	if !ok || msg != "" {
		t.Fatalf("expected a reachable monitor, got ok=%v msg=%q", ok, msg)
	}
	select {
	case rec := <-out:
		if rec.PM02Comp != 3.9 || rec.ATmp != 24.5 || rec.RHum != 35.8 {
			t.Fatalf("unexpected record: %+v", rec)
		}
	default:
		t.Fatal("clean-air frame with valid climate was not queued")
	}
}

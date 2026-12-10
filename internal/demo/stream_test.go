package demo

import (
	"context"
	"errors"
	"fan2go-tui/internal/client"
	"testing"
	"time"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
)

func startServer(t *testing.T, tickPeriod time.Duration) *Server {
	server := NewServer("127.0.0.1", 0, NewSimulator())
	server.SetTickPeriod(tickPeriod)
	if err := server.Start(); err != nil {
		t.Fatalf("failed to start server: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			t.Errorf("shutdown: %v", err)
		}
	})
	return server
}

func TestServer_Stream(t *testing.T) {
	server := startServer(t, 10*time.Millisecond)
	streamClient := client.NewStreamClient("127.0.0.1", server.Port())

	var events []apiv1.Event
	errDone := errors.New("done")
	err := streamClient.Stream(t.Context(), apiv1.StreamOptions{Interval: 25 * time.Millisecond}, func(event apiv1.Event) error {
		events = append(events, event)
		if len(events) == 2 {
			server.Simulator().SetWarnings(nil)
		}
		if len(events) == 5 {
			return errDone
		}
		return nil
	})
	if !errors.Is(err, errDone) {
		t.Fatalf("Stream: %v", err)
	}

	snapshot := events[0].Snapshot
	if snapshot == nil {
		t.Fatalf("expected a snapshot first, got %q", events[0].Type)
	}
	if len(snapshot.Fans) != 4 || len(snapshot.Curves) != 4 || len(snapshot.Sensors) != 4 || len(snapshot.Controllers) != 4 {
		t.Errorf("unexpected snapshot: %+v", snapshot)
	}
	if len(snapshot.Warnings) != 1 || snapshot.Generation == "" {
		t.Errorf("expected the simulated warning and a generation, got %v, %q", snapshot.Warnings, snapshot.Generation)
	}
	fan, err := client.FanFromApi("cpu-fan", snapshot.Fans["cpu-fan"])
	if err != nil || fan.Config.Curve != "cpu-linear-curve" || len(fan.FanCurveData) == 0 || fan.MaxPwm != 255 {
		t.Errorf("unexpected cpu-fan: %+v, %v", fan, err)
	}
	if sensor := snapshot.Sensors["cpu-temp"]; sensor.Value < 20000 || sensor.Label == "" {
		t.Errorf("expected the raw sensor value in millidegrees and a label, got %+v", sensor)
	}

	var warnings, values int
	for _, event := range events[1:] {
		switch event.Type {
		case apiv1.EventValues:
			values++
			if event.Values.Generation != snapshot.Generation || len(event.Values.Fans) != 4 {
				t.Errorf("unexpected values: %+v", event.Values)
			}
		case apiv1.EventWarnings:
			warnings++
			if len(event.Warnings) != 0 {
				t.Errorf("expected no warnings, got %v", event.Warnings)
			}
		default:
			t.Errorf("unexpected event %q", event.Type)
		}
	}
	if warnings != 1 || values != 3 {
		t.Errorf("expected one warnings event and 3 values events, got %d, %d", warnings, values)
	}
}

func TestServer_StreamEndsOnShutdown(t *testing.T) {
	server := NewServer("127.0.0.1", 0, NewSimulator())
	server.SetTickPeriod(10 * time.Millisecond)
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	streamClient := client.NewStreamClient("127.0.0.1", server.Port())

	done := make(chan error, 1)
	connected := make(chan struct{})
	go func() {
		done <- streamClient.Stream(t.Context(), apiv1.StreamOptions{}, func(event apiv1.Event) error {
			if event.Type == apiv1.EventSnapshot {
				close(connected)
			}
			return nil
		})
	}()
	select {
	case <-connected:
	case <-time.After(5 * time.Second):
		t.Fatalf("expected the snapshot")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		t.Errorf("expected the shutdown not to wait for the stream: %v", err)
	}
	select {
	case err := <-done:
		if err == nil {
			t.Errorf("expected an error")
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("expected the stream to end")
	}
}

func TestStreamInterval(t *testing.T) {
	tick := 250 * time.Millisecond
	for _, test := range []struct {
		raw      string
		expected time.Duration
	}{
		{"", tick},
		{"0s", tick},
		{"100ms", tick},
		{"250ms", tick},
		{"251ms", 2 * tick},
		{"1s", 4 * tick},
	} {
		if actual, err := streamInterval(test.raw, tick); err != nil || actual != test.expected {
			t.Errorf("streamInterval(%q) = %v, %v, expected %v", test.raw, actual, err, test.expected)
		}
	}
	for _, raw := range []string{"abc", "-1s"} {
		if _, err := streamInterval(raw, tick); err == nil {
			t.Errorf("streamInterval(%q): expected an error", raw)
		}
	}
}

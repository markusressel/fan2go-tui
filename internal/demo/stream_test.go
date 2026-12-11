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
	if len(snapshot.Warnings) != 2 || snapshot.Generation == "" {
		t.Errorf("expected the 2 simulated warnings and a generation, got %v, %q", snapshot.Warnings, snapshot.Generation)
	}
	fan, err := client.FanFromApi("cpu-fan", snapshot.Fans["cpu-fan"])
	if err != nil || fan.Config.Curve != "cpu-linear-curve" || len(fan.FanCurveData) == 0 || *fan.MaxPwm != 255 {
		t.Errorf("unexpected cpu-fan: %+v, %v", fan, err)
	}
	if sensor := snapshot.Sensors["cpu-temp"]; *sensor.Value < 20000 || sensor.Label == "" {
		t.Errorf("expected the raw sensor value in millidegrees and a label, got %+v", sensor)
	}

	var warnings, values int
	for i, event := range events[1:] {
		switch event.Type {
		case apiv1.EventHistory:
			// the simulation may have ticked before the connection
			if i != 0 {
				t.Errorf("expected the history right after the snapshot, got it as event %d", i+1)
			}
			values-- // instead of a values event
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
	if warnings != 1 || (values != 3 && values != 1) {
		t.Errorf("expected one warnings event and 3 values events (or a history and 2), got %d, %d", warnings, values)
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

func TestStreamHistory(t *testing.T) {
	for _, test := range []struct {
		raw      string
		expected time.Duration
		none     bool
	}{
		{"", 0, false},
		{"0", 0, true},
		{"0s", 0, true},
		{"5m", 5 * time.Minute, false},
	} {
		if actual, none, err := streamHistory(test.raw); err != nil || actual != test.expected || none != test.none {
			t.Errorf("streamHistory(%q) = %v, %v, %v, expected %v, %v", test.raw, actual, none, err, test.expected, test.none)
		}
	}
	for _, raw := range []string{"abc", "-1s"} {
		if _, _, err := streamHistory(raw); err == nil {
			t.Errorf("streamHistory(%q): expected an error", raw)
		}
	}
}

// The simulator records its ticks like the daemon records its control cycles: one entry per tick, oldest first, the
// last one the tick of the snapshot.
func TestSimulator_History(t *testing.T) {
	simulator := NewSimulator()
	if simulator.History("gen", 0) != nil {
		t.Errorf("expected no history before the first tick")
	}
	for range 5 {
		simulator.Tick(0.25)
	}
	snapshot, history, err := simulator.SnapshotAndHistory("gen", 0)
	if err != nil {
		t.Fatal(err)
	}
	if history == nil || history.Generation != "gen" || len(history.Times) != 5 || !history.Times[4].Equal(snapshot.Time) {
		t.Fatalf("expected 5 entries up to the snapshot, got %+v", history)
	}
	for i := 1; i < len(history.Times); i++ {
		if !history.Times[i].After(history.Times[i-1]) {
			t.Errorf("expected increasing times, got %v", history.Times)
		}
	}
	fan := history.Fans["cpu-fan"]
	if len(history.Fans) != 4 || len(fan.Pwm) != 5 || len(fan.Rpm) != 5 || fan.Pwm[4] != snapshot.Fans["cpu-fan"].Pwm {
		t.Errorf("unexpected fan series %+v", history.Fans)
	}
	if sensor := history.Sensors["cpu-temp"]; len(sensor.Value) != 5 || sensor.Value[4] != snapshot.Sensors["cpu-temp"].Value {
		t.Errorf("expected the raw sensor values, got %+v", sensor)
	}
	if curve := history.Curves["cpu-linear-curve"]; len(curve.Value) != 5 {
		t.Errorf("unexpected curve series %+v", curve)
	}

	// only the ticks after the last maxHistory
	limited := simulator.History("gen", snapshot.Time.Sub(history.Times[2]))
	if limited == nil || len(limited.Times) != 2 || !limited.Times[0].Equal(history.Times[3]) {
		t.Errorf("expected the last 2 entries, got %+v", limited)
	}
}

// The stream sends the history after the snapshot unless asked for none, and with the default interval a values
// event for each tick after the snapshot.
func TestServer_StreamHistory(t *testing.T) {
	server := startServer(t, 10*time.Millisecond)
	deadline := time.Now().Add(5 * time.Second)
	for server.Simulator().Values("").Seq < 3 {
		if time.Now().After(deadline) {
			t.Fatalf("expected the simulation to tick")
		}
		time.Sleep(5 * time.Millisecond)
	}
	streamClient := client.NewStreamClient("127.0.0.1", server.Port())
	errDone := errors.New("done")

	var events []apiv1.Event
	err := streamClient.Stream(t.Context(), apiv1.StreamOptions{}, func(event apiv1.Event) error {
		events = append(events, event)
		if len(events) == 5 {
			return errDone
		}
		return nil
	})
	if !errors.Is(err, errDone) {
		t.Fatalf("Stream: %v", err)
	}
	snapshot, history := events[0].Snapshot, events[1].History
	if snapshot == nil || history == nil || len(history.Times) < 3 || history.Generation != snapshot.Generation ||
		!history.Times[len(history.Times)-1].Equal(snapshot.Time) {
		t.Fatalf("expected the snapshot and the history up to it, got %q, %q", events[0].Type, events[1].Type)
	}
	seq, last := snapshot.Seq, snapshot.Time
	for _, event := range events[2:] {
		if event.Values == nil || event.Values.Seq <= seq || !event.Values.Time.After(last) {
			t.Fatalf("expected values events of new ticks, got %+v", event)
		}
		seq, last = event.Values.Seq, event.Values.Time
	}

	events = nil
	err = streamClient.Stream(t.Context(), apiv1.StreamOptions{NoHistory: true}, func(event apiv1.Event) error {
		events = append(events, event)
		if len(events) == 2 {
			return errDone
		}
		return nil
	})
	if !errors.Is(err, errDone) || events[1].Type != apiv1.EventValues {
		t.Errorf("expected no history, got %q, %v", events[1].Type, err)
	}
}

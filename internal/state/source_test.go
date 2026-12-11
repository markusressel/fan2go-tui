package state

import (
	"context"
	"encoding/json"
	"errors"
	"fan2go-tui/internal/client"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
)

var testTiming = Timing{
	InitialBackoff: time.Millisecond,
	MaxBackoff:     4 * time.Millisecond,
	FallbackRetry:  time.Hour,
	IdleTimeout:    10 * time.Second,
	RedrawInterval: 200 * time.Millisecond,
}

// updates records the calls of onUpdate.
type updates struct {
	mutex  sync.Mutex
	errors []error
	count  int
}

func (u *updates) onUpdate(err error) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	u.count++
	if err != nil {
		u.errors = append(u.errors, err)
	}
}

func (u *updates) get() (int, []error) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	return u.count, append([]error(nil), u.errors...)
}

func eventually(t *testing.T, condition func() bool, format string, args ...any) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out: "+format, args...)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// sseServer is a fan2go daemon that speaks the event stream: handle is called for every connection (counted from 1)
// with a function that sends an event (or, with the type pingEvent, a keep-alive comment); the connection ends when
// handle returns.
type sseServer struct {
	*httptest.Server
	connections atomic.Int32
	mutex       sync.Mutex
	queries     []url.Values
}

func newSseServer(t *testing.T, handle func(connection int, r *http.Request, send func(eventType string, data any))) *sseServer {
	server := &sseServer{}
	server.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != apiv1.StreamPath {
			http.NotFound(w, r)
			return
		}
		connection := int(server.connections.Add(1))
		server.mutex.Lock()
		server.queries = append(server.queries, r.URL.Query())
		server.mutex.Unlock()

		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		send := func(eventType string, data any) {
			if eventType == pingEvent {
				_, _ = fmt.Fprint(w, ": ping\n\n")
				w.(http.Flusher).Flush()
				return
			}
			payload, err := json.Marshal(data)
			if err != nil {
				t.Errorf("marshal: %v", err)
				return
			}
			_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", eventType, payload)
			w.(http.Flusher).Flush()
		}
		handle(connection, r, send)
	}))
	t.Cleanup(server.Close)
	return server
}

// getQueries returns the query parameters of each connection.
func (s *sseServer) getQueries() []url.Values {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return append([]url.Values(nil), s.queries...)
}

func (s *sseServer) streamClient() *apiv1.Client {
	return &apiv1.Client{BaseURL: s.URL}
}

// runSource runs source until the test ends, and waits for Run to return then.
func runSource(t *testing.T, source *DataSource) context.CancelFunc {
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		source.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Errorf("Run did not return after cancelling")
		}
	})
	return cancel
}

func TestDataSource_AppliesStreamEvents(t *testing.T) {
	server := newSseServer(t, func(connection int, r *http.Request, send func(string, any)) {
		send(apiv1.EventSnapshot, testSnapshot())
		send(apiv1.EventHistory, testHistory("gen-1", -3, -2, -1, 0))
		for seq := uint64(2); seq <= 4; seq++ {
			send(apiv1.EventValues, testValues(seq, int(seq)))
		}
		send(apiv1.EventFan, apiv1.FanUpdate{ID: "cpu-fan", Fan: apiv1.Fan{
			Config:    json.RawMessage(`{"id": "cpu-fan", "curve": "new-curve"}`),
			FanValues: apiv1.FanValues{Pwm: intPtr(4), Rpm: intPtr(40)},
		}})
		send(apiv1.EventWarnings, []apiv1.WarningEntry{{Kind: "sensor", ID: "cpu-temp", Code: "stale"}})
		send("someFutureEvent", map[string]int{"a": 1})
		<-r.Context().Done()
	})

	store := NewStore()
	var u updates
	source := NewDataSource(server.streamClient(), &mockApiClient{}, store, 500*time.Millisecond, u.onUpdate)
	source.SetTiming(testTiming)
	runSource(t, source)

	eventually(t, func() bool {
		sensor := store.GetSensorState("cpu-temp")
		return sensor != nil && len(sensor.Warnings) == 1
	}, "expected all events to be applied")

	fan := store.GetFanState("cpu-fan")
	if fan.Rpm.Len() != 7 || fan.Rpm.Values[6] != 40 || fan.Rpm.Values[0] != -25 {
		t.Errorf("expected 3 samples from the history, one from the snapshot and one per values event, got %v", fan.Rpm.Values)
	}
	if fan.Fan.Config.Curve != "new-curve" || len(fan.Warnings) != 0 {
		t.Errorf("expected the fan event and the warnings event to be applied, got %+v, %v", fan.Fan, fan.Warnings)
	}
	// every control cycle, and the history as far as the store keeps it
	if queries := server.getQueries(); len(queries) != 1 || queries[0].Has(apiv1.IntervalParam) ||
		queries[0].Get(apiv1.HistoryParam) != Retention.String() {
		t.Errorf("expected one connection without an interval and with the history of the retention, got %v", queries)
	}
	if count, errs := u.get(); count == 0 || len(errs) != 0 {
		t.Errorf("expected updates without errors, got %d, %v", count, errs)
	}
	if source.Polling() {
		t.Errorf("expected the data source not to poll")
	}
}

// After the daemon ended the stream (e.g. on a config reload), the data source reconnects and applies the new
// snapshot: items missing from it are removed.
func TestDataSource_ReconnectsAfterTheStreamEnded(t *testing.T) {
	server := newSseServer(t, func(connection int, r *http.Request, send func(string, any)) {
		snapshot := testSnapshot()
		if connection == 1 {
			send(apiv1.EventSnapshot, snapshot)
			return
		}
		snapshot.Generation = "gen-2"
		snapshot.Time = testTime.Add(time.Minute)
		delete(snapshot.Fans, "case-fan")
		send(apiv1.EventSnapshot, snapshot)
		<-r.Context().Done()
	})

	store := NewStore()
	var u updates
	source := NewDataSource(server.streamClient(), &mockApiClient{}, store, 100*time.Millisecond, u.onUpdate)
	source.SetTiming(testTiming)
	runSource(t, source)

	eventually(t, func() bool { return server.connections.Load() == 2 && store.GetFanState("case-fan") == nil },
		"expected a reconnect and the new snapshot")
	if fan := store.GetFanState("cpu-fan"); fan == nil || fan.Rpm.Len() != 2 {
		t.Errorf("expected cpu-fan to keep its history, got %+v", fan)
	}
	if _, errs := u.get(); len(errs) != 1 {
		t.Errorf("expected the end of the stream to be reported once, got %v", errs)
	}
}

// fakeStream is a StreamClient that runs one function of script per connection, and cancels the data source when
// the script is done.
type fakeStream struct {
	script      []func(onEvent func(apiv1.Event) error) error
	cancel      context.CancelFunc
	connections int
}

func (f *fakeStream) Stream(ctx context.Context, opts apiv1.StreamOptions, onEvent func(apiv1.Event) error) error {
	if f.connections >= len(f.script) {
		f.cancel()
		<-ctx.Done()
		return ctx.Err()
	}
	f.connections++
	return f.script[f.connections-1](onEvent)
}

func failing(err error) func(func(apiv1.Event) error) error {
	return func(func(apiv1.Event) error) error { return err }
}

func TestDataSource_Backoff(t *testing.T) {
	connectionRefused := errors.New("connection refused")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stream := &fakeStream{cancel: cancel, script: []func(func(apiv1.Event) error) error{
		failing(connectionRefused),
		failing(connectionRefused),
		failing(connectionRefused),
		failing(connectionRefused),
		failing(connectionRefused),
		// a snapshot resets the backoff
		func(onEvent func(apiv1.Event) error) error {
			_ = onEvent(apiv1.Event{Type: apiv1.EventSnapshot, Snapshot: testSnapshot()})
			return errors.New("connection reset")
		},
		failing(connectionRefused),
	}}

	store := NewStore()
	var u updates
	source := NewDataSource(stream, &mockApiClient{}, store, time.Second, u.onUpdate)
	source.SetTiming(Timing{InitialBackoff: 500 * time.Millisecond, MaxBackoff: 5 * time.Second, FallbackRetry: time.Minute, IdleTimeout: time.Minute, RedrawInterval: time.Second})
	var sleeps []time.Duration
	source.sleep = func(ctx context.Context, d time.Duration) { sleeps = append(sleeps, d) }
	source.Run(ctx)

	expected := []time.Duration{500 * time.Millisecond, time.Second, 2 * time.Second, 4 * time.Second, 5 * time.Second, 500 * time.Millisecond, time.Second}
	if fmt.Sprint(sleeps) != fmt.Sprint(expected) {
		t.Errorf("expected the delays %v, got %v", expected, sleeps)
	}
	if count, errs := u.get(); len(errs) != 7 || count != 8 {
		t.Errorf("expected 7 errors and one update, got %d calls, %v", count, errs)
	}
	if !store.HasData() {
		t.Errorf("expected the snapshot in the store")
	}
}

// Values events update the store on every event, but the UI at most about once per Timing.RedrawInterval; the other
// events right away.
func TestDataSource_ThrottlesUpdatesOfValues(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	now := time.Now()
	var source *DataSource
	stream := &fakeStream{cancel: cancel, script: []func(func(apiv1.Event) error) error{
		func(onEvent func(apiv1.Event) error) error {
			_ = onEvent(apiv1.Event{Type: apiv1.EventSnapshot, Snapshot: testSnapshot()})
			_ = onEvent(apiv1.Event{Type: apiv1.EventHistory, History: testHistory("gen-1", -1)})
			// 50ms apart: only the first one 150ms (3/4 of RedrawInterval) after the history is drawn
			for seq := uint64(2); seq < 12; seq++ {
				now = now.Add(50 * time.Millisecond)
				_ = onEvent(apiv1.Event{Type: apiv1.EventValues, Values: testValues(seq, int(seq))})
			}
			_ = onEvent(apiv1.Event{Type: apiv1.EventWarnings, Warnings: nil})
			return errors.New("connection reset")
		},
	}}

	store := NewStore()
	var u updates
	source = NewDataSource(stream, &mockApiClient{}, store, time.Second, u.onUpdate)
	source.SetTiming(testTiming)
	source.now = func() time.Time { return now }
	source.sleep = func(context.Context, time.Duration) {}
	var scheduled scheduledRedraws
	source.afterFunc = scheduled.afterFunc
	source.Run(ctx)

	// the snapshot, the history, the values events at 150ms, 300ms, 450ms (10 events in 500ms) and the warnings, which
	// also cancels the redraw scheduled for the skipped event at 500ms
	if count, _ := u.get(); count != 7 { // + the error that ended the fake stream
		t.Errorf("expected 7 updates, got %d", count)
	}
	if fan := store.GetFanState("cpu-fan"); fan.Rpm.Len() != 12 {
		t.Errorf("expected all values events and the history in the store, got %d samples", fan.Rpm.Len())
	}
}

// restDaemon is a fan2go daemon with the REST API, and with an event stream only if stream is set.
type restDaemon struct {
	*httptest.Server
	stream         atomic.Bool
	restRequests   atomic.Int32
	streamRequests atomic.Int32
}

func newRestDaemon(t *testing.T) *restDaemon {
	daemon := &restDaemon{}
	daemon.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case apiv1.StreamPath:
			daemon.streamRequests.Add(1)
			if !daemon.stream.Load() {
				http.NotFound(w, r)
				return
			}
			snapshot := testSnapshot()
			snapshot.Fans = map[string]apiv1.Fan{"stream-fan": {}}
			payload, _ := json.Marshal(snapshot)
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprintf(w, "event: snapshot\ndata: %s\n\n", payload)
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		case "/fan":
			daemon.restRequests.Add(1)
			_, _ = w.Write([]byte(`{"rest-fan": {"config": {"id": "rest-fan"}, "pwm": 10, "rpm": 100}}`))
		case "/curve":
			daemon.restRequests.Add(1)
			_, _ = w.Write([]byte(`{"rest-curve": {"config": {"id": "rest-curve"}, "value": 10}}`))
		case "/sensor":
			daemon.restRequests.Add(1)
			_, _ = w.Write([]byte(`{"rest-sensor": {"configuration": {"id": "rest-sensor"}, "movingAvg": 40000}}`))
		case "/warnings":
			_, _ = w.Write([]byte(`[{"kind": "fan", "id": "rest-fan", "code": "flatRpmCurve", "message": "flat"}]`))
		case "/controller":
			_, _ = w.Write([]byte(`{"rest-fan": {"fanId": "rest-fan", "state": "running", "since": "2026-12-11T01:00:00Z"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(daemon.Close)
	return daemon
}

func (d *restDaemon) apiClient(t *testing.T) client.Fan2goApiClient {
	u, err := url.Parse(d.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, _ := strconv.Atoi(u.Port())
	return client.NewApiClient(u.Hostname(), port)
}

func TestDataSource_FallsBackToPolling(t *testing.T) {
	daemon := newRestDaemon(t)
	store := NewStore()
	var u updates
	source := NewDataSource(&apiv1.Client{BaseURL: daemon.URL}, daemon.apiClient(t), store, 10*time.Millisecond, u.onUpdate)
	source.SetTiming(testTiming)
	var offset atomic.Int64
	source.now = func() time.Time { return time.Now().Add(time.Duration(offset.Load())) }
	runSource(t, source)

	eventually(t, func() bool { return daemon.restRequests.Load() >= 6 }, "expected the REST API to be polled")
	if sensor := store.GetSensorState("rest-sensor"); sensor == nil || *sensor.Sensor.Value != 40000 {
		t.Errorf("expected the polled sensor, got %+v", sensor)
	}
	// every poll adds a sample, at the time of the poll
	if fan := store.GetFanState("rest-fan"); fan == nil || fan.Rpm.Len() < 2 || fan.Rpm.Values[0] != 100 {
		t.Errorf("expected a sample per poll, got %+v", fan)
	}
	// the warnings of /warnings are shown when polling too
	if fan := store.GetFanState("rest-fan"); fan == nil || len(fan.Warnings) != 1 || fan.Warnings[0].Code != "flatRpmCurve" {
		t.Errorf("expected the polled warning of the fan, got %+v", fan)
	}
	// and the controller states of /controller
	if fan := store.GetFanState("rest-fan"); fan == nil || fan.Controller == nil || fan.Controller.State != "running" {
		t.Errorf("expected the polled controller state of the fan, got %+v", fan)
	}
	if !source.Polling() || daemon.streamRequests.Load() != 1 {
		t.Errorf("expected the data source to poll after one attempt to connect to the stream, got %v, %d attempts",
			source.Polling(), daemon.streamRequests.Load())
	}
	if _, errs := u.get(); len(errs) != 0 {
		t.Errorf("expected no errors, got %v", errs)
	}

	// the daemon was updated, and the data source tries the stream again after Timing.FallbackRetry
	daemon.stream.Store(true)
	offset.Store(int64(testTiming.FallbackRetry + time.Second))
	eventually(t, func() bool { return store.GetFanState("stream-fan") != nil }, "expected the data source to use the stream")
	if source.Polling() || store.GetFanState("rest-fan") != nil {
		t.Errorf("expected the data source to stop polling and the snapshot to replace the items")
	}
	polled := daemon.restRequests.Load()
	time.Sleep(50 * time.Millisecond)
	if daemon.restRequests.Load() != polled {
		t.Errorf("expected no more polls")
	}
}

func TestDataSource_ReconnectsAnIdleStream(t *testing.T) {
	server := newSseServer(t, func(connection int, r *http.Request, send func(string, any)) {
		send(apiv1.EventSnapshot, testSnapshot())
		<-r.Context().Done()
	})
	store := NewStore()
	var u updates
	source := NewDataSource(server.streamClient(), &mockApiClient{}, store, time.Millisecond, u.onUpdate)
	timing := testTiming
	timing.IdleTimeout = 50 * time.Millisecond
	source.SetTiming(timing)
	runSource(t, source)

	eventually(t, func() bool { return server.connections.Load() >= 2 }, "expected a reconnect")
	_, errs := u.get()
	if len(errs) == 0 || !errors.Is(errs[0], errIdle) {
		t.Errorf("expected the idle stream to be reported, got %v", errs)
	}
}

// pingEvent makes the send function of an sseServer send a keep-alive comment.
const pingEvent = ":ping"

// scheduledRedraws is a DataSource.afterFunc that records the calls instead of running them.
type scheduledRedraws struct {
	mutex   sync.Mutex
	delays  []time.Duration
	funcs   []func()
	stopped []bool
}

func (r *scheduledRedraws) afterFunc(d time.Duration, f func()) func() bool {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	i := len(r.funcs)
	r.delays = append(r.delays, d)
	r.funcs = append(r.funcs, f)
	r.stopped = append(r.stopped, false)
	return func() bool {
		r.mutex.Lock()
		defer r.mutex.Unlock()
		r.stopped[i] = true
		return true
	}
}

// The values of a values event that came too soon after the last redraw are drawn at the end of the redraw interval,
// also if no event follows.
func TestDataSource_RedrawsSkippedValues(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	now := time.Now()
	var scheduled scheduledRedraws
	var u updates
	stream := &fakeStream{cancel: cancel, script: []func(func(apiv1.Event) error) error{
		func(onEvent func(apiv1.Event) error) error {
			_ = onEvent(apiv1.Event{Type: apiv1.EventSnapshot, Snapshot: testSnapshot()})
			// drawn: 150ms after the snapshot
			now = now.Add(150 * time.Millisecond)
			_ = onEvent(apiv1.Event{Type: apiv1.EventValues, Values: testValues(2, 2)})
			// skipped twice: 50ms and 100ms after the last redraw; one redraw is scheduled, 150ms after the last one
			now = now.Add(50 * time.Millisecond)
			_ = onEvent(apiv1.Event{Type: apiv1.EventValues, Values: testValues(3, 3)})
			now = now.Add(50 * time.Millisecond)
			_ = onEvent(apiv1.Event{Type: apiv1.EventValues, Values: testValues(4, 4)})

			scheduled.mutex.Lock()
			if len(scheduled.funcs) != 1 || scheduled.delays[0] != 100*time.Millisecond {
				t.Errorf("expected one redraw scheduled in 100ms, got %v", scheduled.delays)
			}
			redraw := scheduled.funcs[0]
			scheduled.mutex.Unlock()

			// the daemon pauses: the scheduled redraw draws the last values
			before, _ := u.get()
			now = now.Add(100 * time.Millisecond)
			redraw()
			if after, _ := u.get(); after != before+1 {
				t.Errorf("expected the scheduled redraw to call onUpdate")
			}
			// a second call (e.g. a timer that fired while it was stopped) does nothing
			redraw()
			if after, _ := u.get(); after != before+1 {
				t.Errorf("expected only one redraw")
			}
			// a values event right after the scheduled redraw is skipped and schedules the next one
			now = now.Add(10 * time.Millisecond)
			_ = onEvent(apiv1.Event{Type: apiv1.EventValues, Values: testValues(5, 5)})
			return errors.New("connection reset")
		},
	}}
	source := NewDataSource(stream, &mockApiClient{}, NewStore(), time.Second, u.onUpdate)
	source.SetTiming(testTiming)
	source.now = func() time.Time { return now }
	source.sleep = func(context.Context, time.Duration) {}
	source.afterFunc = scheduled.afterFunc
	source.Run(ctx)

	scheduled.mutex.Lock()
	defer scheduled.mutex.Unlock()
	if len(scheduled.funcs) != 2 || !scheduled.stopped[1] {
		t.Errorf("expected a second redraw that is stopped when Run returns, got %d scheduled, stopped %v", len(scheduled.funcs), scheduled.stopped)
	}
}

// A daemon whose control cycle is longer than the idle timeout keeps the stream alive with its pings.
func TestDataSource_PingsKeepTheStreamAlive(t *testing.T) {
	server := newSseServer(t, func(connection int, r *http.Request, send func(string, any)) {
		send(apiv1.EventSnapshot, testSnapshot())
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case <-ticker.C:
				send(pingEvent, nil)
			}
		}
	})
	store := NewStore()
	var u updates
	source := NewDataSource(server.streamClient(), &mockApiClient{}, store, time.Millisecond, u.onUpdate)
	timing := testTiming
	timing.IdleTimeout = 50 * time.Millisecond
	source.SetTiming(timing)
	runSource(t, source)

	eventually(t, store.HasData, "expected the snapshot")
	time.Sleep(300 * time.Millisecond)
	if connections := server.connections.Load(); connections != 1 {
		t.Errorf("expected the pings to keep the first connection, got %d connections", connections)
	}
}

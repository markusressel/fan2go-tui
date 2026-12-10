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
	InitialBackoff:   time.Millisecond,
	MaxBackoff:       4 * time.Millisecond,
	FallbackRetry:    time.Hour,
	IntervalDebounce: 20 * time.Millisecond,
	MinIdleTimeout:   10 * time.Second,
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
// with a function that sends an event; the connection ends when handle returns.
type sseServer struct {
	*httptest.Server
	connections atomic.Int32
	mutex       sync.Mutex
	intervals   []string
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
		server.intervals = append(server.intervals, r.URL.Query().Get(apiv1.IntervalParam))
		server.mutex.Unlock()

		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		send := func(eventType string, data any) {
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

func (s *sseServer) getIntervals() []string {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return append([]string(nil), s.intervals...)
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
		for seq := uint64(2); seq <= 4; seq++ {
			send(apiv1.EventValues, testValues(seq, int(seq)))
		}
		send(apiv1.EventFan, apiv1.FanUpdate{ID: "cpu-fan", Fan: apiv1.Fan{
			Config:    json.RawMessage(`{"id": "cpu-fan", "curve": "new-curve"}`),
			FanValues: apiv1.FanValues{Pwm: 4, Rpm: 40},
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
	if len(fan.RpmValues) != 4 || fan.RpmValues[3] != 40 {
		t.Errorf("expected one sample from the snapshot and one per values event, got %v", fan.RpmValues)
	}
	if fan.Fan.Config.Curve != "new-curve" || len(fan.Warnings) != 0 {
		t.Errorf("expected the fan event and the warnings event to be applied, got %+v, %v", fan.Fan, fan.Warnings)
	}
	if intervals := server.getIntervals(); len(intervals) != 1 || intervals[0] != "500ms" {
		t.Errorf("expected one connection with the interval 500ms, got %v", intervals)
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
	if fan := store.GetFanState("cpu-fan"); fan == nil || len(fan.RpmValues) != 2 {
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
	source.SetTiming(Timing{InitialBackoff: 500 * time.Millisecond, MaxBackoff: 5 * time.Second, FallbackRetry: time.Minute, IntervalDebounce: time.Second, MinIdleTimeout: time.Minute})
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

// Values events update the store on every event, but the UI at most about once per interval.
func TestDataSource_ThrottlesUpdatesOfValues(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	now := time.Now()
	var source *DataSource
	stream := &fakeStream{cancel: cancel, script: []func(func(apiv1.Event) error) error{
		func(onEvent func(apiv1.Event) error) error {
			_ = onEvent(apiv1.Event{Type: apiv1.EventSnapshot, Snapshot: testSnapshot()})
			for seq := uint64(2); seq < 12; seq++ {
				_ = onEvent(apiv1.Event{Type: apiv1.EventValues, Values: testValues(seq, int(seq))})
			}
			now = now.Add(time.Second)
			_ = onEvent(apiv1.Event{Type: apiv1.EventValues, Values: testValues(12, 12)})
			_ = onEvent(apiv1.Event{Type: apiv1.EventWarnings, Warnings: nil})
			return errors.New("connection reset")
		},
	}}

	store := NewStore()
	var u updates
	source = NewDataSource(stream, &mockApiClient{}, store, time.Second, u.onUpdate)
	source.now = func() time.Time { return now }
	source.sleep = func(context.Context, time.Duration) {}
	source.Run(ctx)

	// the snapshot, the values event a second later and the warnings event
	if count, _ := u.get(); count != 4 { // + the error that ended the fake stream
		t.Errorf("expected 4 updates, got %d", count)
	}
	if fan := store.GetFanState("cpu-fan"); len(fan.RpmValues) != 12 {
		t.Errorf("expected all values events in the store, got %d samples", len(fan.RpmValues))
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
	if sensor := store.GetSensorState("rest-sensor"); sensor == nil || sensor.Sensor.Value != 40000 {
		t.Errorf("expected the polled sensor, got %+v", sensor)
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

// fakeTimer is a debounce timer of the data source that only fires when the test calls fire.
type fakeTimer struct {
	f       func()
	stopped atomic.Bool
}

func (t *fakeTimer) Stop() bool { return !t.stopped.Swap(true) }

func (t *fakeTimer) fire() { t.f() }

// fakeTimers records the debounce timers of a data source.
type fakeTimers struct {
	mutex  sync.Mutex
	timers []*fakeTimer
}

func (f *fakeTimers) afterFunc(_ time.Duration, fn func()) stopper {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	timer := &fakeTimer{f: fn}
	f.timers = append(f.timers, timer)
	return timer
}

func (f *fakeTimers) get() []*fakeTimer {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	return append([]*fakeTimer(nil), f.timers...)
}

// contextRecorder is a StreamClient that remembers the context of the last connection.
type contextRecorder struct {
	StreamClient
	last atomic.Pointer[context.Context]
}

func (c *contextRecorder) Stream(ctx context.Context, opts apiv1.StreamOptions, onEvent func(apiv1.Event) error) error {
	c.last.Store(&ctx)
	return c.StreamClient.Stream(ctx, opts, onEvent)
}

func TestDataSource_SetIntervalReconnects(t *testing.T) {
	server := newSseServer(t, func(connection int, r *http.Request, send func(string, any)) {
		send(apiv1.EventSnapshot, testSnapshot())
		<-r.Context().Done()
	})
	store := NewStore()
	var u updates
	stream := &contextRecorder{StreamClient: server.streamClient()}
	source := NewDataSource(stream, &mockApiClient{}, store, 500*time.Millisecond, u.onUpdate)
	source.SetTiming(testTiming)
	var timers fakeTimers
	source.afterFunc = timers.afterFunc
	runSource(t, source)
	eventually(t, store.HasData, "expected the snapshot")

	// key repeats: each one restarts the debounce, only the last interval is used
	for _, interval := range []time.Duration{600, 700, 800} {
		source.SetInterval(interval * time.Millisecond)
	}
	debounces := timers.get()
	if len(debounces) != 3 || !debounces[0].stopped.Load() || !debounces[1].stopped.Load() || debounces[2].stopped.Load() {
		t.Fatalf("expected each interval to restart the debounce")
	}
	debounces[2].fire()
	eventually(t, func() bool { return server.connections.Load() == 2 }, "expected a reconnect")
	if intervals := server.getIntervals(); fmt.Sprint(intervals) != "[500ms 800ms]" {
		t.Errorf("expected one reconnect with the last interval, got %v", intervals)
	}

	// the same interval again doesn't reconnect: the current connection isn't cancelled
	source.SetInterval(800 * time.Millisecond)
	timers.get()[3].fire()
	if err := (*stream.last.Load()).Err(); err != nil {
		t.Errorf("expected no reconnect, but the stream was cancelled: %v", err)
	}
	if _, errs := u.get(); len(errs) != 0 {
		t.Errorf("expected a reconnect for a new interval not to be reported as an error, got %v", errs)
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
	timing.MinIdleTimeout = 50 * time.Millisecond
	source.SetTiming(timing)
	runSource(t, source)

	eventually(t, func() bool { return server.connections.Load() >= 2 }, "expected a reconnect")
	_, errs := u.get()
	if len(errs) == 0 || !errors.Is(errs[0], errIdle) {
		t.Errorf("expected the idle stream to be reported, got %v", errs)
	}
}

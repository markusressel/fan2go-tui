package state

import (
	"context"
	"errors"
	"fan2go-tui/internal/client"
	"fan2go-tui/internal/logging"
	"sync"
	"time"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
)

// StreamClient connects to the push API of the fan2go daemon, see apiv1.Client.
type StreamClient interface {
	Stream(ctx context.Context, opts apiv1.StreamOptions, onEvent func(apiv1.Event) error) error
}

// Timing are the delays of a DataSource.
type Timing struct {
	// InitialBackoff is the delay before reconnecting after the stream ended with an error. It doubles with every
	// failed attempt up to MaxBackoff, and is reset when a snapshot arrived.
	InitialBackoff time.Duration
	MaxBackoff     time.Duration
	// FallbackRetry is how long the data source polls after the daemon turned out to have no event stream, before it
	// tries the stream again.
	FallbackRetry time.Duration
	// IntervalDebounce is how long a new interval has to stay unchanged before the stream is reconnected with it, so
	// a held + or - key doesn't reconnect on every key repeat.
	IntervalDebounce time.Duration
	// MinIdleTimeout is the shortest time without an event after which the stream is considered dead and
	// reconnected. The timeout is ten intervals, but at least this.
	MinIdleTimeout time.Duration
}

// DefaultTiming are the delays used by the UI.
var DefaultTiming = Timing{
	InitialBackoff:   500 * time.Millisecond,
	MaxBackoff:       5 * time.Second,
	FallbackRetry:    5 * time.Minute,
	IntervalDebounce: 300 * time.Millisecond,
	MinIdleTimeout:   15 * time.Second,
}

var (
	// errReconnect ends the stream to connect again with a new interval
	errReconnect = errors.New("reconnecting with a new interval")
	// errIdle ends a stream that sent no event for too long
	errIdle = errors.New("the event stream of the fan2go daemon sent no data")
)

// DataSource keeps the Store up to date with the data of the fan2go daemon. It uses the push API (the event stream)
// and falls back to polling the REST API if the daemon has none (older daemons).
type DataSource struct {
	stream   StreamClient
	poller   *Poller
	store    *Store
	onUpdate func(error)
	timing   Timing

	// now, sleep and afterFunc can be replaced in tests
	now       func() time.Time
	sleep     func(ctx context.Context, d time.Duration)
	afterFunc func(d time.Duration, f func()) stopper

	mutex sync.Mutex
	// interval is the minimum time between two values events, and the poll interval
	interval time.Duration
	// streamInterval is the interval of the current stream connection, 0 if there is none
	streamInterval  time.Duration
	cancelStream    context.CancelCauseFunc
	debounceTimer   stopper
	intervalChanged chan struct{}
	// fallbackUntil is when to try the event stream again after the daemon had none
	fallbackUntil time.Time
	lastNotify    time.Time
}

// NewDataSource creates a data source that connects with stream, and polls with apiClient if the daemon has no event
// stream. onUpdate is called after the store was updated (nil) and when the connection failed (the error). Values
// events update the store on every event, but call onUpdate at most about once per interval.
func NewDataSource(stream StreamClient, apiClient client.Fan2goApiClient, store *Store, interval time.Duration, onUpdate func(error)) *DataSource {
	if onUpdate == nil {
		onUpdate = func(error) {}
	}
	return &DataSource{
		stream:          stream,
		poller:          NewPoller(apiClient, store, onUpdate),
		store:           store,
		onUpdate:        onUpdate,
		timing:          DefaultTiming,
		now:             time.Now,
		sleep:           sleepContext,
		afterFunc:       func(d time.Duration, f func()) stopper { return time.AfterFunc(d, f) },
		interval:        interval,
		intervalChanged: make(chan struct{}, 1),
	}
}

// stopper is the part of *time.Timer the data source uses.
type stopper interface {
	Stop() bool
}

func sleepContext(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

// SetTiming replaces the delays, before Run.
func (s *DataSource) SetTiming(timing Timing) {
	s.timing = timing
}

// Interval returns the current interval.
func (s *DataSource) Interval() time.Duration {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.interval
}

// SetInterval changes the interval. The stream is reconnected with it once it stayed unchanged for
// Timing.IntervalDebounce; polling uses it from the next poll on.
func (s *DataSource) SetInterval(interval time.Duration) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.interval = interval
	if s.debounceTimer != nil {
		s.debounceTimer.Stop()
	}
	s.debounceTimer = s.afterFunc(s.timing.IntervalDebounce, s.applyInterval)
}

func (s *DataSource) applyInterval() {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.cancelStream != nil && s.streamInterval != s.interval {
		s.cancelStream(errReconnect)
	}
	select {
	case s.intervalChanged <- struct{}{}:
	default:
	}
}

// Polling returns whether the data source polls, as the daemon has no event stream.
func (s *DataSource) Polling() bool {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.polling()
}

func (s *DataSource) polling() bool {
	return !s.fallbackUntil.IsZero() && s.now().Before(s.fallbackUntil)
}

// Run keeps the store up to date until ctx is done.
func (s *DataSource) Run(ctx context.Context) {
	backoff := s.timing.InitialBackoff
	for ctx.Err() == nil {
		if s.Polling() {
			s.poll(ctx)
			continue
		}

		err := s.runStream(ctx, &backoff)
		switch {
		case ctx.Err() != nil:
			return
		case errors.Is(err, errReconnect):
			continue
		case err == nil:
			// not returned by apiv1.Client, but a stream that ended is an error
			err = errors.New("the event stream ended")
		case errors.Is(err, apiv1.ErrStreamNotSupported):
			logging.Info("%v, polling for %v", err, s.timing.FallbackRetry)
			s.mutex.Lock()
			s.fallbackUntil = s.now().Add(s.timing.FallbackRetry)
			s.mutex.Unlock()
			backoff = s.timing.InitialBackoff
			continue
		}

		logging.Warning("event stream: %v, reconnecting in %v", err, backoff)
		s.onUpdate(err)
		s.sleep(ctx, backoff)
		backoff = min(2*backoff, s.timing.MaxBackoff)
	}
}

// runStream connects to the event stream and applies its events until it ends.
func (s *DataSource) runStream(ctx context.Context, backoff *time.Duration) error {
	streamCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	s.mutex.Lock()
	interval := s.interval
	s.streamInterval = interval
	s.cancelStream = cancel
	s.mutex.Unlock()
	defer func() {
		s.mutex.Lock()
		s.streamInterval = 0
		s.cancelStream = nil
		s.mutex.Unlock()
	}()

	idleTimeout := max(10*interval, s.timing.MinIdleTimeout)
	idleTimer := time.AfterFunc(idleTimeout, func() { cancel(errIdle) })
	defer idleTimer.Stop()

	err := s.stream.Stream(streamCtx, apiv1.StreamOptions{Interval: interval}, func(event apiv1.Event) error {
		idleTimer.Reset(idleTimeout)
		s.applyEvent(event, interval, backoff)
		return nil
	})
	if cause := context.Cause(streamCtx); ctx.Err() == nil && (errors.Is(cause, errReconnect) || errors.Is(cause, errIdle)) {
		return cause
	}
	return err
}

func (s *DataSource) applyEvent(event apiv1.Event, interval time.Duration, backoff *time.Duration) {
	switch event.Type {
	case apiv1.EventSnapshot:
		if err := s.store.ApplySnapshot(event.Snapshot); err != nil {
			logging.Warning("snapshot: %v", err)
		}
		*backoff = s.timing.InitialBackoff
		s.notify(true, interval)
	case apiv1.EventValues:
		s.store.ApplyValues(event.Values)
		s.notify(false, interval)
	case apiv1.EventFan:
		if err := s.store.ApplyFan(event.Fan); err != nil {
			logging.Warning("fan event: %v", err)
		}
		s.notify(true, interval)
	case apiv1.EventWarnings:
		s.store.SetWarnings(event.Warnings)
		s.notify(true, interval)
	default:
		logging.Debug("ignoring event of unknown type %q", event.Type)
	}
}

// notify calls onUpdate, for values events (force false) only if the last call is at least about one interval ago.
func (s *DataSource) notify(force bool, interval time.Duration) {
	now := s.now()
	if !force && now.Sub(s.lastNotify) < interval*3/4 {
		return
	}
	s.lastNotify = now
	s.onUpdate(nil)
}

// poll polls the REST API every interval until the time to try the event stream again.
func (s *DataSource) poll(ctx context.Context) {
	s.poller.FetchAndUpdate()
	ticker := time.NewTicker(s.Interval())
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.intervalChanged:
			ticker.Reset(s.Interval())
		case <-ticker.C:
			if !s.Polling() {
				return
			}
			s.poller.FetchAndUpdate()
		}
	}
}

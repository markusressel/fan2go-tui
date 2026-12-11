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
	// IdleTimeout is the time without an event or a keep-alive ping after which the stream is considered dead and
	// reconnected. The daemon pings every apiv1.PingInterval, also when its control cycle is longer than that.
	IdleTimeout time.Duration
	// RedrawInterval is the shortest time between two calls of onUpdate for values events, so the UI redraws at most
	// about 1 / RedrawInterval times per second however short the control cycle of the daemon is. Other events call
	// onUpdate right away.
	RedrawInterval time.Duration
}

// DefaultTiming are the delays used by the UI.
var DefaultTiming = Timing{
	InitialBackoff: 500 * time.Millisecond,
	MaxBackoff:     5 * time.Second,
	FallbackRetry:  5 * time.Minute,
	IdleTimeout:    2*apiv1.PingInterval + 5*time.Second,
	RedrawInterval: 200 * time.Millisecond,
}

// DefaultPollInterval is the poll interval if none is given.
const DefaultPollInterval = 500 * time.Millisecond

// errIdle ends a stream that sent no event for too long
var errIdle = errors.New("the event stream of the fan2go daemon sent no data")

// DataSource keeps the Store up to date with the data of the fan2go daemon. It uses the push API (the event stream)
// with the values of every control cycle and the history the daemon recorded before, and falls back to polling the
// REST API if the daemon has none (older daemons).
type DataSource struct {
	stream   StreamClient
	poller   *Poller
	store    *Store
	onUpdate func(error)
	timing   Timing

	// pollInterval is the time between two polls of a daemon without the push API
	pollInterval time.Duration

	// now, sleep and afterFunc can be replaced in tests
	now   func() time.Time
	sleep func(ctx context.Context, d time.Duration)
	// afterFunc calls f after d on its own goroutine, like time.AfterFunc, and returns a function that stops it
	afterFunc func(d time.Duration, f func()) (stop func() bool)

	mutex sync.Mutex
	// fallbackUntil is when to try the event stream again after the daemon had none
	fallbackUntil time.Time
	lastNotify    time.Time
	// stopRedraw stops the scheduled redraw of values events that notify skipped, nil if none is scheduled
	stopRedraw func() bool
}

// NewDataSource creates a data source that connects with stream, and polls with apiClient if the daemon has no event
// stream, every pollInterval. onUpdate is called after the store was updated (nil) and when the connection failed
// (the error). Values events update the store on every event, but call onUpdate at most about once per
// Timing.RedrawInterval.
func NewDataSource(stream StreamClient, apiClient client.Fan2goApiClient, store *Store, pollInterval time.Duration, onUpdate func(error)) *DataSource {
	if onUpdate == nil {
		onUpdate = func(error) {}
	}
	if pollInterval <= 0 {
		pollInterval = DefaultPollInterval
	}
	store.SetPollInterval(pollInterval)
	return &DataSource{
		stream:       stream,
		poller:       NewPoller(apiClient, store, onUpdate),
		store:        store,
		onUpdate:     onUpdate,
		timing:       DefaultTiming,
		pollInterval: pollInterval,
		now:          time.Now,
		sleep:        sleepContext,
		afterFunc: func(d time.Duration, f func()) func() bool {
			return time.AfterFunc(d, f).Stop
		},
	}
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
	defer s.cancelRedraw()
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

// streamOptions are the options of every connection: the values of every control cycle (the graphs bucket them, see
// Samples.Buckets), and the history of the daemon as far as the store keeps it.
var streamOptions = apiv1.StreamOptions{Interval: 0, MaxHistory: Retention}

// runStream connects to the event stream and applies its events until it ends.
func (s *DataSource) runStream(ctx context.Context, backoff *time.Duration) error {
	streamCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	idleTimeout := s.timing.IdleTimeout
	idleTimer := time.AfterFunc(idleTimeout, func() { cancel(errIdle) })
	defer idleTimer.Stop()

	opts := streamOptions
	// a daemon with a control cycle of apiv1.PingInterval or longer sends no event for longer than IdleTimeout
	opts.OnPing = func() { idleTimer.Reset(idleTimeout) }
	err := s.stream.Stream(streamCtx, opts, func(event apiv1.Event) error {
		idleTimer.Reset(idleTimeout)
		s.applyEvent(event, backoff)
		return nil
	})
	if cause := context.Cause(streamCtx); ctx.Err() == nil && errors.Is(cause, errIdle) {
		return cause
	}
	return err
}

func (s *DataSource) applyEvent(event apiv1.Event, backoff *time.Duration) {
	switch event.Type {
	case apiv1.EventSnapshot:
		if err := s.store.ApplySnapshot(event.Snapshot); err != nil {
			logging.Warning("snapshot: %v", err)
		}
		*backoff = s.timing.InitialBackoff
		s.notify(true)
	case apiv1.EventHistory:
		if err := s.store.ApplyHistory(event.History); err != nil {
			logging.Warning("history: %v", err)
		}
		s.notify(true)
	case apiv1.EventValues:
		s.store.ApplyValues(event.Values)
		s.notify(false)
	case apiv1.EventFan:
		if err := s.store.ApplyFan(event.Fan); err != nil {
			logging.Warning("fan event: %v", err)
		}
		s.notify(true)
	case apiv1.EventWarnings:
		warnings := event.Warnings
		if warnings == nil {
			// "null": the daemon has the warnings API (it sent the event), there are no warnings
			warnings = []apiv1.WarningEntry{}
		}
		s.store.SetWarnings(warnings)
		s.notify(true)
	default:
		logging.Debug("ignoring event of unknown type %q", event.Type)
	}
}

// notify calls onUpdate, for values events (force false) only if the last call is at least about one
// Timing.RedrawInterval ago. The tolerance of a quarter keeps events that arrive exactly once per RedrawInterval
// (with some jitter) from skipping every second redraw. A skipped values event schedules a redraw at the end of the
// interval, so its values are drawn even if no event follows (e.g. the daemon pauses).
func (s *DataSource) notify(force bool) {
	s.mutex.Lock()
	now := s.now()
	if wait := s.timing.RedrawInterval*3/4 - now.Sub(s.lastNotify); !force && wait > 0 {
		if s.stopRedraw == nil {
			s.stopRedraw = s.afterFunc(wait, s.redrawSkipped)
		}
		s.mutex.Unlock()
		return
	}
	s.lastNotify = now
	s.cancelRedrawLocked()
	s.mutex.Unlock()
	s.onUpdate(nil)
}

// redrawSkipped calls onUpdate for the values events notify skipped, unless a redraw happened in the meantime.
func (s *DataSource) redrawSkipped() {
	s.mutex.Lock()
	if s.stopRedraw == nil {
		s.mutex.Unlock()
		return
	}
	s.stopRedraw = nil
	s.lastNotify = s.now()
	s.mutex.Unlock()
	s.onUpdate(nil)
}

func (s *DataSource) cancelRedraw() {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.cancelRedrawLocked()
}

func (s *DataSource) cancelRedrawLocked() {
	if s.stopRedraw != nil {
		s.stopRedraw()
		s.stopRedraw = nil
	}
}

// poll polls the REST API every poll interval until the time to try the event stream again.
func (s *DataSource) poll(ctx context.Context) {
	s.poller.FetchAndUpdate()
	ticker := time.NewTicker(s.pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if !s.Polling() {
				return
			}
			s.poller.FetchAndUpdate()
		}
	}
}

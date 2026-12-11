package demo

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fan2go-tui/internal/logging"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"time"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
)

// newGeneration returns a random generation, see apiv1.Snapshot.Generation.
func newGeneration() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Snapshot returns the state of the simulation as a snapshot of the push API.
func (s *Simulator) Snapshot(generation string) (*apiv1.Snapshot, error) {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	return s.snapshot(generation)
}

// SnapshotAndHistory returns the snapshot and the history of the ticks before it (see History) of the same tick.
func (s *Simulator) SnapshotAndHistory(generation string, maxHistory time.Duration) (*apiv1.Snapshot, *apiv1.History, error) {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	snapshot, err := s.snapshot(generation)
	if err != nil {
		return nil, nil, err
	}
	return snapshot, s.historyOf(generation, maxHistory), nil
}

func (s *Simulator) snapshot(generation string) (*apiv1.Snapshot, error) {
	snapshot := &apiv1.Snapshot{
		Generation:  generation,
		Seq:         s.seq,
		Time:        s.lastTick,
		Fans:        make(map[string]apiv1.Fan, len(s.fans)),
		Sensors:     make(map[string]apiv1.Sensor, len(s.sensors)),
		Curves:      make(map[string]apiv1.Curve, len(s.curves)),
		Controllers: s.controllers(),
		Warnings:    slices.Clone(s.warnings),
	}
	for id, fan := range s.fans {
		config, err := json.Marshal(fan.Config)
		if err != nil {
			return nil, err
		}
		snapshot.Fans[id] = apiv1.Fan{
			Label:        fan.Label,
			Config:       config,
			MinPwm:       fan.MinPwm,
			StartPwm:     fan.StartPwm,
			MaxPwm:       fan.MaxPwm,
			FanCurveData: maps.Clone(fan.FanCurveData),
			FanValues:    fan.FanValues,
		}
	}
	for id, sensor := range s.sensors {
		config, err := json.Marshal(sensor.Config)
		if err != nil {
			return nil, err
		}
		snapshot.Sensors[id] = apiv1.Sensor{Label: sensor.Label, Config: config, SensorValues: sensor.SensorValues}
	}
	for id, curve := range s.curves {
		config, err := json.Marshal(curve.Config)
		if err != nil {
			return nil, err
		}
		snapshot.Curves[id] = apiv1.Curve{Config: config, CurveValues: curve.CurveValues}
	}
	return snapshot, nil
}

// Values returns the current values of the simulation as a values event of the push API.
func (s *Simulator) Values(generation string) *apiv1.Values {
	s.mutex.RLock()
	defer s.mutex.RUnlock()

	values := &apiv1.Values{
		Generation:  generation,
		Seq:         s.seq,
		Time:        s.lastTick,
		Fans:        make(map[string]apiv1.FanValues, len(s.fans)),
		Sensors:     make(map[string]apiv1.SensorValues, len(s.sensors)),
		Curves:      make(map[string]apiv1.CurveValues, len(s.curves)),
		Controllers: s.controllers(),
	}
	for id, fan := range s.fans {
		values.Fans[id] = fan.FanValues
	}
	for id, sensor := range s.sensors {
		values.Sensors[id] = sensor.SensorValues
	}
	for id, curve := range s.curves {
		values.Curves[id] = curve.CurveValues
	}
	return values
}

// historyRetention is how long the simulator keeps the values of its ticks, like the daemon.
const historyRetention = 15 * time.Minute

// historyEntry are the values of one tick.
type historyEntry struct {
	time    time.Time
	fans    map[string]apiv1.FanValues
	sensors map[string]*float64
	curves  map[string]*float64
}

// recordHistory adds the values of the current tick to the history, and drops the ticks older than historyRetention.
// The mutex must be held.
func (s *Simulator) recordHistory() {
	entry := historyEntry{
		time:    s.lastTick,
		fans:    make(map[string]apiv1.FanValues, len(s.fans)),
		sensors: make(map[string]*float64, len(s.sensors)),
		curves:  make(map[string]*float64, len(s.curves)),
	}
	for id, fan := range s.fans {
		entry.fans[id] = fan.FanValues
	}
	for id, sensor := range s.sensors {
		entry.sensors[id] = sensor.Value
	}
	for id, curve := range s.curves {
		entry.curves[id] = curve.Value
	}
	s.history = append(s.history, entry)

	cutoff := s.lastTick.Add(-historyRetention)
	drop := 0
	for drop < len(s.history) && s.history[drop].time.Before(cutoff) {
		drop++
	}
	s.history = s.history[drop:]
}

// History returns the values of the ticks of the last maxHistory (all recorded ones if 0) as a history event of the
// push API, nil if there are none. Like the daemon, the last entry is the tick of the current snapshot.
func (s *Simulator) History(generation string, maxHistory time.Duration) *apiv1.History {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	return s.historyOf(generation, maxHistory)
}

func (s *Simulator) historyOf(generation string, maxHistory time.Duration) *apiv1.History {
	entries := s.history
	if maxHistory > 0 {
		cutoff := s.lastTick.Add(-maxHistory)
		first := 0
		for first < len(entries) && !entries[first].time.After(cutoff) {
			first++
		}
		entries = entries[first:]
	}
	if len(entries) == 0 {
		return nil
	}

	history := &apiv1.History{
		Generation: generation,
		Times:      make([]time.Time, len(entries)),
		Fans:       make(map[string]apiv1.FanSeries, len(s.fans)),
		Sensors:    make(map[string]apiv1.SensorSeries, len(s.sensors)),
		Curves:     make(map[string]apiv1.CurveSeries, len(s.curves)),
	}
	for i, entry := range entries {
		history.Times[i] = entry.time
	}
	for id := range s.fans {
		series := apiv1.FanSeries{
			Pwm:          make([]*int, len(entries)),
			TargetPwm:    make([]*int, len(entries)),
			Rpm:          make([]*int, len(entries)),
			RpmMovingAvg: make([]*float64, len(entries)),
		}
		for i, entry := range entries {
			values := entry.fans[id]
			series.Pwm[i] = values.Pwm
			series.TargetPwm[i] = values.TargetPwm
			series.Rpm[i] = values.Rpm
			series.RpmMovingAvg[i] = values.RpmMovingAvg
		}
		history.Fans[id] = series
	}
	for id := range s.sensors {
		series := apiv1.SensorSeries{Value: make([]*float64, len(entries))}
		for i, entry := range entries {
			series.Value[i] = entry.sensors[id]
		}
		history.Sensors[id] = series
	}
	for id := range s.curves {
		series := apiv1.CurveSeries{Value: make([]*float64, len(entries))}
		for i, entry := range entries {
			series.Value[i] = entry.curves[id]
		}
		history.Curves[id] = series
	}
	return history
}

// tickSignal returns a channel that is closed by the next tick.
func (s *Simulator) tickSignal() <-chan struct{} {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	return s.ticked
}

// controllers returns the state of the controller of each fan: all of them run since the start of the simulation.
func (s *Simulator) controllers() map[string]apiv1.ControllerState {
	result := make(map[string]apiv1.ControllerState, len(s.fans))
	for id := range s.fans {
		result[id] = apiv1.ControllerState{State: "running", Since: &s.started}
	}
	return result
}

// Controllers returns the state of the controller of each fan, see controllers.
func (s *Simulator) Controllers() map[string]apiv1.ControllerState {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	return s.controllers()
}

// Warnings returns the current warnings and a number that changes whenever they change.
func (s *Simulator) Warnings() ([]apiv1.WarningEntry, uint64) {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	return slices.Clone(s.warnings), s.warningsVersion
}

// SetWarnings replaces the warnings; connected streams send them in a warnings event.
func (s *Simulator) SetWarnings(warnings []apiv1.WarningEntry) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.warnings = slices.Clone(warnings)
	s.warningsVersion++
}

// streamInterval returns the time between two values events for the interval parameter raw of a request: at least
// one tick of the simulation, rounded up to whole ticks, like the daemon does with its control cycles.
func streamInterval(raw string, tickPeriod time.Duration) (time.Duration, error) {
	if raw == "" {
		return tickPeriod, nil
	}
	interval, err := time.ParseDuration(raw)
	if err != nil || interval < 0 {
		return 0, fmt.Errorf("invalid %s %q", apiv1.IntervalParam, raw)
	}
	ticks := (interval + tickPeriod - 1) / tickPeriod
	return max(ticks, 1) * tickPeriod, nil
}

// streamHistory returns the history parameter raw of a request: how much history to send, and whether to send none.
func streamHistory(raw string) (maxHistory time.Duration, none bool, err error) {
	if raw == "" {
		return 0, false, nil
	}
	maxHistory, err = time.ParseDuration(raw)
	if err != nil || maxHistory < 0 {
		return 0, false, fmt.Errorf("invalid %s %q", apiv1.HistoryParam, raw)
	}
	return maxHistory, maxHistory == 0, nil
}

func writeEvent(w http.ResponseWriter, flusher http.Flusher, eventType string, data any) error {
	payload, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", eventType, payload); err != nil {
		return err
	}
	flusher.Flush()
	return nil
}

// handleStream serves the push API (GET /stream/) like the daemon: a snapshot, the history of the ticks before it,
// then a values event per interval (every tick by default), and a warnings event when the warnings changed.
func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	interval, err := streamInterval(r.URL.Query().Get(apiv1.IntervalParam), s.tickPeriod)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	maxHistory, noHistory, err := streamHistory(r.URL.Query().Get(apiv1.HistoryParam))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	ticksPerEvent := uint64(interval / s.tickPeriod)
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "streaming is not supported"})
		return
	}

	snapshot, history, err := s.simulator.SnapshotAndHistory(s.generation, maxHistory)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	_, warningsVersion := s.simulator.Warnings()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	if err := writeEvent(w, flusher, apiv1.EventSnapshot, snapshot); err != nil {
		return
	}
	if history != nil && !noHistory {
		if err := writeEvent(w, flusher, apiv1.EventHistory, history); err != nil {
			return
		}
	}

	simDone := context.Background().Done()
	if s.simCtx != nil {
		simDone = s.simCtx.Done()
	}
	// values events follow the ticks, so each one is a tick of its own, at the time recorded in the history
	lastSeq := snapshot.Seq
	for {
		ticked := s.simulator.tickSignal()
		values := s.simulator.Values(s.generation)
		if values.Seq >= lastSeq+ticksPerEvent {
			lastSeq = values.Seq
			if warnings, version := s.simulator.Warnings(); version != warningsVersion {
				warningsVersion = version
				if warnings == nil {
					warnings = []apiv1.WarningEntry{}
				}
				if err := writeEvent(w, flusher, apiv1.EventWarnings, warnings); err != nil {
					return
				}
			}
			if err := writeEvent(w, flusher, apiv1.EventValues, values); err != nil {
				logging.Debug("demo stream: %v", err)
				return
			}
		}
		select {
		case <-r.Context().Done():
			return
		case <-simDone:
			return
		case <-ticked:
		}
	}
}

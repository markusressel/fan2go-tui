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

// controllers returns the state of the controller of each fan: all of them run since the start of the simulation.
func (s *Simulator) controllers() map[string]apiv1.ControllerState {
	result := make(map[string]apiv1.ControllerState, len(s.fans))
	for id := range s.fans {
		result[id] = apiv1.ControllerState{State: "running", Since: s.started}
	}
	return result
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

// handleStream serves the push API (GET /stream/) like the daemon: a snapshot, then a values event per interval, and
// a warnings event when the warnings changed.
func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	interval, err := streamInterval(r.URL.Query().Get(apiv1.IntervalParam), s.tickPeriod)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "streaming is not supported"})
		return
	}

	snapshot, err := s.simulator.Snapshot(s.generation)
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

	simDone := context.Background().Done()
	if s.simCtx != nil {
		simDone = s.simCtx.Done()
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-simDone:
			return
		case <-ticker.C:
			if warnings, version := s.simulator.Warnings(); version != warningsVersion {
				warningsVersion = version
				if warnings == nil {
					warnings = []apiv1.WarningEntry{}
				}
				if err := writeEvent(w, flusher, apiv1.EventWarnings, warnings); err != nil {
					return
				}
			}
			if err := writeEvent(w, flusher, apiv1.EventValues, s.simulator.Values(s.generation)); err != nil {
				logging.Debug("demo stream: %v", err)
				return
			}
		}
	}
}

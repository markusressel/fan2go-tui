package state

import (
	"errors"
	"fan2go-tui/internal/client"
	"slices"
	"sync"
	"time"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
)

// DefaultMaxHistory is the number of samples kept per series.
const DefaultMaxHistory = 1000

// FanState is a fan with the history of its values. The fan itself is never changed once it is in the store, an
// update replaces it, so the UI can keep and read it without a lock.
type FanState struct {
	Fan       *client.Fan
	RpmValues []float64
	PwmValues []float64
	// Times are the points in time of the samples in RpmValues and PwmValues (the time of the daemon's control cycle
	// with the push API, the time of the request when polling).
	Times []time.Time

	// Controller is the state of the controller of the fan, nil if unknown (e.g. when polling).
	Controller *apiv1.ControllerState
	// Warnings are the current warnings about the fan.
	Warnings []apiv1.WarningEntry
}

// CurveState is a curve with the history of its value, see FanState.
type CurveState struct {
	Curve  *client.Curve
	Values []float64
	Times  []time.Time

	Warnings []apiv1.WarningEntry
}

// SensorState is a sensor with the history of its value, in degrees Celsius (the value of the sensor / 1000), see
// FanState.
type SensorState struct {
	Sensor *client.Sensor
	Values []float64
	Times  []time.Time

	Warnings []apiv1.WarningEntry
}

type Store struct {
	mutex   sync.RWMutex
	Fans    map[string]*FanState
	Curves  map[string]*CurveState
	Sensors map[string]*SensorState

	controllers map[string]apiv1.ControllerState
	warnings    []apiv1.WarningEntry

	maxHistory int
}

func NewStore() *Store {
	return &Store{
		Fans:        make(map[string]*FanState),
		Curves:      make(map[string]*CurveState),
		Sensors:     make(map[string]*SensorState),
		controllers: make(map[string]apiv1.ControllerState),
		maxHistory:  DefaultMaxHistory,
	}
}

// appendSample appends value to history, dropping the oldest samples beyond maxHistory.
func appendSample[T any](history []T, value T, maxHistory int) []T {
	history = append(history, value)
	if len(history) > maxHistory {
		history = history[len(history)-maxHistory:]
	}
	return history
}

func (s *Store) appendFanSample(fs *FanState, t time.Time) {
	fs.RpmValues = appendSample(fs.RpmValues, float64(fs.Fan.Rpm), s.maxHistory)
	fs.PwmValues = appendSample(fs.PwmValues, float64(fs.Fan.Pwm), s.maxHistory)
	fs.Times = appendSample(fs.Times, t, s.maxHistory)
}

func (s *Store) appendCurveSample(cs *CurveState, t time.Time) {
	cs.Values = appendSample(cs.Values, cs.Curve.Value, s.maxHistory)
	cs.Times = appendSample(cs.Times, t, s.maxHistory)
}

func (s *Store) appendSensorSample(ss *SensorState, t time.Time) {
	ss.Values = appendSample(ss.Values, ss.Sensor.Value/1000.0, s.maxHistory)
	ss.Times = appendSample(ss.Times, t, s.maxHistory)
}

// UpdateFans replaces the fans with the given ones (from polling), appending one sample to the history of each.
func (s *Store) UpdateFans(fans map[string]*client.Fan) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.updateFans(fans, time.Now())
}

func (s *Store) updateFans(fans map[string]*client.Fan, t time.Time) {
	for id, fan := range fans {
		fs := s.Fans[id]
		if fs == nil {
			fs = &FanState{}
			s.Fans[id] = fs
		}
		fs.Fan = fan
		s.appendFanSample(fs, t)
	}

	// Remove fans that no longer exist
	for id := range s.Fans {
		if _, ok := fans[id]; !ok {
			delete(s.Fans, id)
		}
	}
}

// UpdateCurves replaces the curves with the given ones (from polling), see UpdateFans.
func (s *Store) UpdateCurves(curves map[string]*client.Curve) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.updateCurves(curves, time.Now())
}

func (s *Store) updateCurves(curves map[string]*client.Curve, t time.Time) {
	for id, curve := range curves {
		cs := s.Curves[id]
		if cs == nil {
			cs = &CurveState{}
			s.Curves[id] = cs
		}
		cs.Curve = curve
		s.appendCurveSample(cs, t)
	}

	for id := range s.Curves {
		if _, ok := curves[id]; !ok {
			delete(s.Curves, id)
		}
	}
}

// UpdateSensors replaces the sensors with the given ones (from polling), see UpdateFans.
func (s *Store) UpdateSensors(sensors map[string]*client.Sensor) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.updateSensors(sensors, time.Now())
}

func (s *Store) updateSensors(sensors map[string]*client.Sensor, t time.Time) {
	for id, sensor := range sensors {
		ss := s.Sensors[id]
		if ss == nil {
			ss = &SensorState{}
			s.Sensors[id] = ss
		}
		ss.Sensor = sensor
		s.appendSensorSample(ss, t)
	}

	for id := range s.Sensors {
		if _, ok := sensors[id]; !ok {
			delete(s.Sensors, id)
		}
	}
}

// ApplySnapshot replaces the contents of the store with a snapshot of the push API: items missing from it are removed,
// the others keep their history (e.g. across a reconnect) and get the values of the snapshot as a new sample. Items
// with an invalid config are kept with only their ID in the config; the errors are returned joined.
func (s *Store) ApplySnapshot(snapshot *apiv1.Snapshot) error {
	var errs []error
	fans := make(map[string]*client.Fan, len(snapshot.Fans))
	for id, fan := range snapshot.Fans {
		converted, err := client.FanFromApi(id, fan)
		errs = append(errs, err)
		fans[id] = converted
	}
	curves := make(map[string]*client.Curve, len(snapshot.Curves))
	for id, curve := range snapshot.Curves {
		converted, err := client.CurveFromApi(id, curve)
		errs = append(errs, err)
		curves[id] = converted
	}
	sensors := make(map[string]*client.Sensor, len(snapshot.Sensors))
	for id, sensor := range snapshot.Sensors {
		converted, err := client.SensorFromApi(id, sensor)
		errs = append(errs, err)
		sensors[id] = converted
	}

	s.mutex.Lock()
	defer s.mutex.Unlock()
	t := sampleTime(snapshot.Time)
	s.updateFans(fans, t)
	s.updateCurves(curves, t)
	s.updateSensors(sensors, t)
	s.controllers = make(map[string]apiv1.ControllerState, len(snapshot.Controllers))
	for id, controller := range snapshot.Controllers {
		s.controllers[id] = controller
	}
	s.warnings = slices.Clone(snapshot.Warnings)
	return errors.Join(errs...)
}

// ApplyValues applies a values event of the push API: it updates the values of the known items and appends exactly
// one sample per series of each item in the event. Values of unknown items are ignored, items without values in the
// event get no sample.
func (s *Store) ApplyValues(values *apiv1.Values) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	t := sampleTime(values.Time)

	for id, fanValues := range values.Fans {
		fs := s.Fans[id]
		if fs == nil {
			continue
		}
		fan := *fs.Fan
		fan.FanValues = fanValues
		fs.Fan = &fan
		s.appendFanSample(fs, t)
	}
	for id, curveValues := range values.Curves {
		cs := s.Curves[id]
		if cs == nil {
			continue
		}
		curve := *cs.Curve
		curve.CurveValues = curveValues
		cs.Curve = &curve
		s.appendCurveSample(cs, t)
	}
	for id, sensorValues := range values.Sensors {
		ss := s.Sensors[id]
		if ss == nil {
			continue
		}
		sensor := *ss.Sensor
		sensor.SensorValues = sensorValues
		ss.Sensor = &sensor
		s.appendSensorSample(ss, t)
	}
	for id, controller := range values.Controllers {
		s.controllers[id] = controller
	}
}

// ApplyFan applies a fan event of the push API: it replaces the static data and the values of the fan, keeping its
// history, or adds the fan if it is new. On an invalid config, the fan is kept with only its ID in the config.
func (s *Store) ApplyFan(update *apiv1.FanUpdate) error {
	fan, err := client.FanFromApi(update.ID, update.Fan)

	s.mutex.Lock()
	defer s.mutex.Unlock()
	fs := s.Fans[update.ID]
	if fs == nil {
		fs = &FanState{}
		s.Fans[update.ID] = fs
	}
	fs.Fan = fan
	return err
}

// SetWarnings replaces all warnings, as in a warnings event of the push API.
func (s *Store) SetWarnings(warnings []apiv1.WarningEntry) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.warnings = slices.Clone(warnings)
}

// GetWarnings returns all current warnings.
func (s *Store) GetWarnings() []apiv1.WarningEntry {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	return slices.Clone(s.warnings)
}

func (s *Store) warningsOf(kind string, id string) []apiv1.WarningEntry {
	var result []apiv1.WarningEntry
	for _, warning := range s.warnings {
		if warning.Kind == kind && warning.ID == id {
			result = append(result, warning)
		}
	}
	return result
}

// sampleTime is the time of a sample: the time of the event, or now if the event has none.
func sampleTime(t time.Time) time.Time {
	if t.IsZero() {
		return time.Now()
	}
	return t
}

// GetFanState returns a copy of the state of the fan, or nil if there is none. A copy, as the data source appends to
// the value history while the UI reads it.
func (s *Store) GetFanState(id string) *FanState {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	fs := s.Fans[id]
	if fs == nil {
		return nil
	}
	result := &FanState{
		Fan:       fs.Fan,
		RpmValues: slices.Clone(fs.RpmValues),
		PwmValues: slices.Clone(fs.PwmValues),
		Times:     slices.Clone(fs.Times),
		Warnings:  s.warningsOf("fan", id),
	}
	if controller, ok := s.controllers[id]; ok {
		result.Controller = &controller
	}
	return result
}

// GetCurveState returns a copy of the state of the curve, or nil if there is none, see GetFanState.
func (s *Store) GetCurveState(id string) *CurveState {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	cs := s.Curves[id]
	if cs == nil {
		return nil
	}
	return &CurveState{
		Curve:    cs.Curve,
		Values:   slices.Clone(cs.Values),
		Times:    slices.Clone(cs.Times),
		Warnings: s.warningsOf("curve", id),
	}
}

// GetSensorState returns a copy of the state of the sensor, or nil if there is none, see GetFanState.
func (s *Store) GetSensorState(id string) *SensorState {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	ss := s.Sensors[id]
	if ss == nil {
		return nil
	}
	return &SensorState{
		Sensor:   ss.Sensor,
		Values:   slices.Clone(ss.Values),
		Times:    slices.Clone(ss.Times),
		Warnings: s.warningsOf("sensor", id),
	}
}

func (s *Store) GetFans() map[string]*client.Fan {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	result := make(map[string]*client.Fan)
	for id, fs := range s.Fans {
		result[id] = fs.Fan
	}
	return result
}

func (s *Store) GetCurves() map[string]*client.Curve {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	result := make(map[string]*client.Curve)
	for id, cs := range s.Curves {
		result[id] = cs.Curve
	}
	return result
}

func (s *Store) GetSensors() map[string]*client.Sensor {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	result := make(map[string]*client.Sensor)
	for id, ss := range s.Sensors {
		result[id] = ss.Sensor
	}
	return result
}

func (s *Store) HasData() bool {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	return len(s.Fans) > 0 || len(s.Curves) > 0 || len(s.Sensors) > 0
}

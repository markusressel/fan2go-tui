package state

import (
	"errors"
	"fan2go-tui/internal/client"
	"fmt"
	"math"
	"slices"
	"sync"
	"time"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
)

// FanState is a fan with the history of its values. The fan itself is never changed once it is in the store, an
// update replaces it, so the UI can keep and read it without a lock. The same holds for the samples, see Samples.
type FanState struct {
	Fan *client.Fan
	// Rpm and Pwm are the values of the fan over the last Retention (at the time of the daemon's control cycle with
	// the push API, the time of the request when polling). A value the fan doesn't have is NaN (a gap).
	Rpm Samples
	Pwm Samples
	// CurvePwm is the PWM value on the axis of the RPM curve, see client.Fan.CurvePwm.
	CurvePwm Samples

	// Controller is the state of the controller of the fan, nil if unknown (e.g. when polling a daemon without
	// GET /controller/).
	Controller *apiv1.ControllerState
	// Warnings are the current warnings about the fan.
	Warnings []apiv1.WarningEntry

	// reported is the fan as the last snapshot reported it while Fan shows the limits and the RPM curve of the
	// previous generation instead (see holdStaticData), nil otherwise.
	reported *client.Fan
}

// CurveState is a curve with the history of its value, see FanState.
type CurveState struct {
	Curve   *client.Curve
	History Samples

	Warnings []apiv1.WarningEntry
}

// SensorState is a sensor with the history of its value, in degrees Celsius (the value of the sensor / 1000), see
// FanState.
type SensorState struct {
	Sensor  *client.Sensor
	History Samples

	Warnings []apiv1.WarningEntry
}

type Store struct {
	mutex   sync.RWMutex
	Fans    map[string]*FanState
	Curves  map[string]*CurveState
	Sensors map[string]*SensorState

	controllers map[string]apiv1.ControllerState
	// warnings are all current warnings of the daemon (from the push API or /warnings), nil if the daemon has no
	// warnings API. The slice is replaced, never changed.
	warnings []apiv1.WarningEntry

	// generation is that of the last snapshot, liveSince the time of its sample: the history event that follows it
	// fills the samples before liveSince.
	generation string
	liveSince  time.Time

	retention time.Duration
	// holdGap is the holdGap of the samples handed out, see SetPollInterval
	holdGap time.Duration
}

func NewStore() *Store {
	return &Store{
		Fans:        make(map[string]*FanState),
		Curves:      make(map[string]*CurveState),
		Sensors:     make(map[string]*SensorState),
		controllers: make(map[string]apiv1.ControllerState),
		retention:   Retention,
	}
}

// SetPollInterval sets the time between two polls of a daemon without the push API. The graphs hold their lines over
// two poll intervals (see Samples.Buckets): polled samples are further apart than the control cycles of the push API,
// and the empty buckets between them are not gaps.
func (s *Store) SetPollInterval(interval time.Duration) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.holdGap = 2 * interval
}

// handOut returns samples to hand out to the UI, with the holdGap of the store.
func (s *Store) handOut(samples Samples) Samples {
	samples.holdGap = s.holdGap
	return samples
}

func (s *Store) appendFanSample(fs *FanState, t time.Time) {
	fs.Rpm = fs.Rpm.append(t, intOrNaN(fs.Fan.Rpm), s.retention)
	fs.Pwm = fs.Pwm.append(t, intOrNaN(fs.Fan.Pwm), s.retention)
	fs.CurvePwm = fs.CurvePwm.append(t, intOrNaN(fs.Fan.CurvePwm()), s.retention)
}

func (s *Store) appendCurveSample(cs *CurveState, t time.Time) {
	cs.History = cs.History.append(t, floatOrNaN(cs.Curve.Value, 1), s.retention)
}

func (s *Store) appendSensorSample(ss *SensorState, t time.Time) {
	ss.History = ss.History.append(t, floatOrNaN(ss.Sensor.Value, 1/1000.0), s.retention)
}

// intOrNaN returns the value as a sample, NaN (a gap) if it is nil.
func intOrNaN(value *int) float64 {
	if value == nil {
		return math.NaN()
	}
	return float64(*value)
}

// floatOrNaN returns the value times factor as a sample, NaN (a gap) if it is nil.
func floatOrNaN(value *float64, factor float64) float64 {
	if value == nil {
		return math.NaN()
	}
	return *value * factor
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
		fs.reported = nil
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
	s.generation = snapshot.Generation
	s.liveSince = t
	previous := make(map[string]*client.Fan, len(s.Fans))
	for id, fs := range s.Fans {
		previous[id] = fs.Fan
	}
	s.updateFans(fans, t)
	s.updateCurves(curves, t)
	s.updateSensors(sensors, t)
	s.controllers = make(map[string]apiv1.ControllerState, len(snapshot.Controllers))
	for id, controller := range snapshot.Controllers {
		controller.State = client.NormalizeControllerState(controller.State)
		s.controllers[id] = controller
	}
	for id, fs := range s.Fans {
		s.holdStaticData(id, fs, previous[id])
	}
	// a daemon with the push API has the warnings API: no warnings is an empty list, not nil (no warnings API)
	s.warnings = slices.Clone(snapshot.Warnings)
	if s.warnings == nil {
		s.warnings = []apiv1.WarningEntry{}
	}
	return errors.Join(errs...)
}

// controllerInitializing is the state of a controller that hasn't loaded the limits and the RPM curve of its fan yet.
const controllerInitializing = "initializing"

// holdStaticData keeps the limits and the RPM curve of the previous fan while the controller of the fan is
// initializing: after a config reload, the daemon sends the snapshot of the new generation before its controllers have
// loaded them, and sends them in fan events a few seconds later. Without this, the RPM curve of the fan would be
// replaced by the fallback graph for that time. Only what the snapshot doesn't know (nil limits, no curve data) is
// taken from the previous fan; a fan event with the data replaces it, and so does the snapshot's data once the
// controller leaves the initializing state without a fan event.
func (s *Store) holdStaticData(id string, fs *FanState, previous *client.Fan) {
	if previous == nil || fs.Fan == nil || s.controllers[id].State != controllerInitializing {
		return
	}
	fan := *fs.Fan
	held := false
	for _, limit := range []struct{ current, previous **int }{
		{&fan.MinPwm, &previous.MinPwm},
		{&fan.StartPwm, &previous.StartPwm},
		{&fan.MaxPwm, &previous.MaxPwm},
	} {
		if *limit.current == nil && *limit.previous != nil {
			*limit.current = *limit.previous
			held = true
		}
	}
	if len(fan.FanCurveData) == 0 && len(previous.FanCurveData) > 0 {
		fan.FanCurveData = previous.FanCurveData
		held = true
	}
	if held {
		fs.reported = fs.Fan
		fs.Fan = &fan
	}
}

// releaseStaticData goes back to the limits and the RPM curve the snapshot reported for fans whose controller has
// left the initializing state without a fan event (see holdStaticData), keeping their current values.
func (s *Store) releaseStaticData() {
	for id, fs := range s.Fans {
		if fs.reported == nil || s.controllers[id].State == controllerInitializing {
			continue
		}
		fan := *fs.reported
		fan.FanValues = fs.Fan.FanValues
		fs.Fan = &fan
		fs.reported = nil
	}
}

// ApplyHistory applies a history event of the push API, which follows the snapshot: it adds the recorded samples
// of the known items before the sample of the snapshot to their series. Samples the store already has (at the same
// time, e.g. from an earlier connection) are kept, so a reconnect duplicates nothing and the times stay ordered.
// Series of unknown items are ignored, and the whole event if it belongs to another generation than the snapshot.
func (s *Store) ApplyHistory(history *apiv1.History) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if history.Generation != s.generation {
		return fmt.Errorf("history of generation %q after a snapshot of generation %q", history.Generation, s.generation)
	}

	var errs []error
	series := func(kind, id string, values []float64) (Samples, bool) {
		if len(values) != len(history.Times) {
			errs = append(errs, fmt.Errorf("%s %s: %d values for %d times", kind, id, len(values), len(history.Times)))
			return Samples{}, false
		}
		return Samples{Times: history.Times, Values: values}, true
	}
	for id, fanSeries := range history.Fans {
		fs := s.Fans[id]
		if fs == nil {
			continue
		}
		rpm, rpmOk := series("fan", id, intsToFloats(fanSeries.Rpm))
		pwm, pwmOk := series("fan", id, intsToFloats(fanSeries.Pwm))
		curvePwm, curvePwmOk := series("fan", id, curvePwmSeries(fanSeries.TargetPwm, fanSeries.Pwm))
		if rpmOk && pwmOk && curvePwmOk {
			fs.Rpm = fs.Rpm.merge(rpm, s.liveSince, s.retention)
			fs.Pwm = fs.Pwm.merge(pwm, s.liveSince, s.retention)
			fs.CurvePwm = fs.CurvePwm.merge(curvePwm, s.liveSince, s.retention)
		}
	}
	for id, curveSeries := range history.Curves {
		if cs := s.Curves[id]; cs != nil {
			if values, ok := series("curve", id, floatsOrNaN(curveSeries.Value, 1)); ok {
				cs.History = cs.History.merge(values, s.liveSince, s.retention)
			}
		}
	}
	for id, sensorSeries := range history.Sensors {
		if ss := s.Sensors[id]; ss != nil {
			if values, ok := series("sensor", id, floatsOrNaN(sensorSeries.Value, 1/1000.0)); ok {
				ss.History = ss.History.merge(values, s.liveSince, s.retention)
			}
		}
	}
	return errors.Join(errs...)
}

// intsToFloats returns the values of a series of the history as samples, a gap (null) as NaN.
func intsToFloats(values []*int) []float64 {
	result := make([]float64, len(values))
	for i, value := range values {
		result[i] = intOrNaN(value)
	}
	return result
}

// floatsOrNaN returns the values of a series of the history times factor as samples, a gap (null) as NaN.
func floatsOrNaN(values []*float64, factor float64) []float64 {
	result := make([]float64, len(values))
	for i, value := range values {
		result[i] = floatOrNaN(value, factor)
	}
	return result
}

// curvePwmSeries returns the PWM values on the axis of the RPM curve (see client.Fan.CurvePwm): the target PWM
// values, the raw PWM value where there is no target. A daemon before fan2go 1.0 has no targetPwm series at all.
func curvePwmSeries(target []*int, pwm []*int) []float64 {
	if len(target) != len(pwm) {
		return intsToFloats(pwm)
	}
	result := make([]float64, len(pwm))
	for i := range pwm {
		if target[i] != nil {
			result[i] = float64(*target[i])
		} else {
			result[i] = intOrNaN(pwm[i])
		}
	}
	return result
}

// ApplyValues applies a values event of the push API: it updates the values of the known items and appends exactly
// one sample per series of each known item. Values of unknown items are ignored. A known item missing from the event
// keeps its last value (the contract of the push API), and that value is its sample, so its graph has no gap.
func (s *Store) ApplyValues(values *apiv1.Values) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	t := sampleTime(values.Time)

	for id, fs := range s.Fans {
		if fs.Fan == nil {
			continue
		}
		if fanValues, ok := values.Fans[id]; ok {
			fan := *fs.Fan
			fan.FanValues = fanValues
			fs.Fan = &fan
		}
		s.appendFanSample(fs, t)
	}
	for id, cs := range s.Curves {
		if cs.Curve == nil {
			continue
		}
		if curveValues, ok := values.Curves[id]; ok {
			curve := *cs.Curve
			curve.CurveValues = curveValues
			cs.Curve = &curve
		}
		s.appendCurveSample(cs, t)
	}
	for id, ss := range s.Sensors {
		if ss.Sensor == nil {
			continue
		}
		if sensorValues, ok := values.Sensors[id]; ok {
			sensor := *ss.Sensor
			sensor.SensorValues = sensorValues
			ss.Sensor = &sensor
		}
		s.appendSensorSample(ss, t)
	}
	for id, controller := range values.Controllers {
		controller.State = client.NormalizeControllerState(controller.State)
		s.controllers[id] = controller
	}
	s.releaseStaticData()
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
	previous := fs.Fan
	fs.Fan = fan
	fs.reported = nil
	s.holdStaticData(update.ID, fs, previous)
	return err
}

// SetControllers replaces the states of the controllers of all fans (by the ID of the fan), from GET /controller/
// when polling. nil (a daemon without the controller API) leaves the fans without a controller state.
func (s *Store) SetControllers(controllers map[string]apiv1.ControllerState) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.controllers = make(map[string]apiv1.ControllerState, len(controllers))
	for id, controller := range controllers {
		s.controllers[id] = controller
	}
	s.releaseStaticData()
}

// SetWarnings replaces all current warnings of the daemon, from a warnings event of the push API or /warnings of the
// REST API. nil means that the daemon has no warnings API (it is older), see GetWarningCount.
func (s *Store) SetWarnings(warnings []apiv1.WarningEntry) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.warnings = slices.Clone(warnings)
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

// GetFanState returns the state of the fan, or nil if there is none. The data source keeps updating the store while
// the UI reads it: the result is a copy of the state, and its samples are never changed (see Samples).
func (s *Store) GetFanState(id string) *FanState {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	fs := s.Fans[id]
	if fs == nil {
		return nil
	}
	result := &FanState{
		Fan:      fs.Fan,
		Rpm:      s.handOut(fs.Rpm),
		Pwm:      s.handOut(fs.Pwm),
		CurvePwm: s.handOut(fs.CurvePwm),
		Warnings: s.warningsOf("fan", id),
	}
	if controller, ok := s.controllers[id]; ok {
		result.Controller = &controller
	}
	return result
}

// GetCurveState returns the state of the curve, or nil if there is none, see GetFanState.
func (s *Store) GetCurveState(id string) *CurveState {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	cs := s.Curves[id]
	if cs == nil {
		return nil
	}
	return &CurveState{
		Curve:    cs.Curve,
		History:  s.handOut(cs.History),
		Warnings: s.warningsOf("curve", id),
	}
}

// GetSensorState returns the state of the sensor, or nil if there is none, see GetFanState.
func (s *Store) GetSensorState(id string) *SensorState {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	ss := s.Sensors[id]
	if ss == nil {
		return nil
	}
	return &SensorState{
		Sensor:   ss.Sensor,
		History:  s.handOut(ss.History),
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

// GetWarningCount returns the number of current warnings of the daemon, and whether the daemon has a warnings API.
func (s *Store) GetWarningCount() (count int, supported bool) {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	return len(s.warnings), s.warnings != nil
}

func (s *Store) HasData() bool {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	return len(s.Fans) > 0 || len(s.Curves) > 0 || len(s.Sensors) > 0
}

package state

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
)

var testTime = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

func testSnapshot() *apiv1.Snapshot {
	return &apiv1.Snapshot{
		Generation: "gen-1",
		Seq:        1,
		Time:       testTime,
		Fans: map[string]apiv1.Fan{
			"cpu-fan": {
				Config:       json.RawMessage(`{"id": "cpu-fan", "curve": "cpu-curve"}`),
				MaxPwm:       intPtr(255),
				FanCurveData: map[int]float64{0: 0, 255: 1800},
				FanValues:    apiv1.FanValues{Pwm: intPtr(100), Rpm: intPtr(1000)},
			},
			"case-fan": {Config: json.RawMessage(`{"id": "case-fan"}`), FanValues: apiv1.FanValues{Pwm: intPtr(50), Rpm: intPtr(500)}},
		},
		Sensors: map[string]apiv1.Sensor{
			"cpu-temp": {Config: json.RawMessage(`{"id": "cpu-temp", "hwMon": {"platform": "k10temp"}}`), SensorValues: apiv1.SensorValues{Value: floatPtr(45000)}},
		},
		Curves: map[string]apiv1.Curve{
			"cpu-curve": {Config: json.RawMessage(`{"id": "cpu-curve", "linear": {"sensor": "cpu-temp"}}`), CurveValues: apiv1.CurveValues{Value: floatPtr(120)}},
		},
		Controllers: map[string]apiv1.ControllerState{"cpu-fan": {State: "running"}},
		Warnings:    []apiv1.WarningEntry{{Kind: "fan", ID: "cpu-fan", Code: "flatRpmCurve", Message: "flat"}},
	}
}

func testValues(seq uint64, value int) *apiv1.Values {
	return &apiv1.Values{
		Generation:  "gen-1",
		Seq:         seq,
		Time:        testTime.Add(time.Duration(seq) * time.Second),
		Fans:        map[string]apiv1.FanValues{"cpu-fan": {Pwm: intPtr(value), Rpm: intPtr(10 * value)}, "unknown-fan": {Pwm: intPtr(1)}},
		Sensors:     map[string]apiv1.SensorValues{"cpu-temp": {Value: floatPtr(float64(1000 * value))}},
		Curves:      map[string]apiv1.CurveValues{"cpu-curve": {Value: floatPtr(float64(value))}},
		Controllers: map[string]apiv1.ControllerState{"cpu-fan": {State: "stopped", Error: "boom"}},
	}
}

func TestStore_ApplySnapshot(t *testing.T) {
	store := NewStore()
	if err := store.ApplySnapshot(testSnapshot()); err != nil {
		t.Fatalf("ApplySnapshot: %v", err)
	}

	fan := store.GetFanState("cpu-fan")
	if fan == nil || fan.Fan.Config.Curve != "cpu-curve" || *fan.Fan.Pwm != 100 || *fan.Fan.MaxPwm != 255 || len(fan.Fan.FanCurveData) != 2 {
		t.Fatalf("unexpected fan: %+v", fan)
	}
	if fan.Rpm.Len() != 1 || fan.Rpm.Values[0] != 1000 || fan.Pwm.Values[0] != 100 || !fan.Rpm.Times[0].Equal(testTime) {
		t.Errorf("expected one sample at the time of the snapshot, got %v %v", fan.Rpm, fan.Pwm)
	}
	if fan.Controller == nil || fan.Controller.State != "running" {
		t.Errorf("unexpected controller: %v", fan.Controller)
	}
	if len(fan.Warnings) != 1 || fan.Warnings[0].Code != "flatRpmCurve" {
		t.Errorf("unexpected warnings: %v", fan.Warnings)
	}
	if other := store.GetFanState("case-fan"); other == nil || other.Controller != nil || len(other.Warnings) != 0 {
		t.Errorf("unexpected case-fan: %+v", other)
	}
	sensor := store.GetSensorState("cpu-temp")
	if sensor == nil || sensor.Sensor.Config.HwMon == nil || *sensor.Sensor.Value != 45000 || sensor.History.Values[0] != 45 {
		t.Errorf("unexpected sensor (the history is in degrees): %+v", sensor)
	}
	curve := store.GetCurveState("cpu-curve")
	if curve == nil || curve.Curve.Config.Linear == nil || curve.History.Values[0] != 120 {
		t.Errorf("unexpected curve: %+v", curve)
	}

	// the next snapshot (e.g. after a reconnect or a config reload) replaces the items: the ones that still exist
	// keep their history, the others are removed
	next := testSnapshot()
	next.Time = testTime.Add(time.Minute)
	delete(next.Fans, "case-fan")
	next.Fans["cpu-fan"] = apiv1.Fan{Config: json.RawMessage(`{"id": "cpu-fan", "curve": "other-curve"}`), FanValues: apiv1.FanValues{Pwm: intPtr(200), Rpm: intPtr(2000)}}
	next.Controllers = nil
	next.Warnings = nil
	if err := store.ApplySnapshot(next); err != nil {
		t.Fatalf("ApplySnapshot: %v", err)
	}
	if store.GetFanState("case-fan") != nil {
		t.Errorf("expected case-fan to be removed")
	}
	fan = store.GetFanState("cpu-fan")
	if fan.Fan.Config.Curve != "other-curve" || fan.Rpm.Len() != 2 || fan.Rpm.Values[1] != 2000 {
		t.Errorf("expected the new config and the history, got %+v", fan)
	}
	if fan.Controller != nil || len(fan.Warnings) != 0 {
		t.Errorf("expected the controllers and warnings of the snapshot, got %v %v", fan.Controller, fan.Warnings)
	}
}

func TestStore_ApplySnapshotWithAnInvalidConfig(t *testing.T) {
	snapshot := testSnapshot()
	snapshot.Sensors["cpu-temp"] = apiv1.Sensor{Config: json.RawMessage(`{"id": 1}`), SensorValues: apiv1.SensorValues{Value: floatPtr(1000)}}

	store := NewStore()
	if err := store.ApplySnapshot(snapshot); err == nil {
		t.Errorf("expected an error")
	}
	if sensor := store.GetSensorState("cpu-temp"); sensor == nil || sensor.Sensor.Config.ID != "cpu-temp" || sensor.History.Values[0] != 1 {
		t.Errorf("expected the sensor with only its id in the config, got %+v", sensor)
	}
	if store.GetFanState("cpu-fan") == nil {
		t.Errorf("expected the other items")
	}
}

func TestStore_ApplyValues(t *testing.T) {
	store := NewStore()
	_ = store.ApplySnapshot(testSnapshot())
	before := store.GetFanState("cpu-fan").Fan

	for seq := uint64(2); seq <= 4; seq++ {
		store.ApplyValues(testValues(seq, int(seq)))
	}

	fan := store.GetFanState("cpu-fan")
	// exactly one sample per values event and series
	if fan.Rpm.Len() != 4 || fan.Pwm.Len() != 4 {
		t.Fatalf("expected 4 samples, got %v %v", fan.Rpm, fan.Pwm)
	}
	if fan.Pwm.Values[3] != 4 || fan.Rpm.Values[3] != 40 || !fan.Rpm.Times[3].Equal(testTime.Add(4*time.Second)) {
		t.Errorf("unexpected last sample: %v %v", fan.Pwm, fan.Rpm)
	}
	if *fan.Fan.Pwm != 4 || fan.Fan.Config.Curve != "cpu-curve" || len(fan.Fan.FanCurveData) != 2 {
		t.Errorf("expected the new values and the static data, got %+v", fan.Fan)
	}
	if *before.Pwm != 100 {
		t.Errorf("expected the fan returned before to stay unchanged, got %d", before.Pwm)
	}
	if fan.Controller == nil || fan.Controller.State != "stopped" || fan.Controller.Error != "boom" {
		t.Errorf("unexpected controller: %v", fan.Controller)
	}
	// case-fan had no values in the events: it keeps its last value, which is its sample (no gap in the graph)
	other := store.GetFanState("case-fan")
	if other.Rpm.Len() != 4 || other.Rpm.Values[3] != other.Rpm.Values[0] || *other.Fan.Rpm != int(other.Rpm.Values[0]) {
		t.Errorf("expected the last value as sample for items without values, got %v %+v", other.Rpm, other.Fan)
	}
	if store.GetFanState("unknown-fan") != nil {
		t.Errorf("expected values of unknown items to be ignored")
	}
	if sensor := store.GetSensorState("cpu-temp"); sensor.History.Len() != 4 || sensor.History.Values[3] != 4 || *sensor.Sensor.Value != 4000 {
		t.Errorf("unexpected sensor: %v %+v", sensor.History, sensor.Sensor)
	}
	if curve := store.GetCurveState("cpu-curve"); curve.History.Len() != 4 || curve.History.Values[3] != 4 {
		t.Errorf("unexpected curve: %v", curve.History)
	}
}

// The store keeps the samples of the last Retention, whatever the rate of the samples: 4500 at the default control
// cycle of 200ms.
// A value an item doesn't have (null) is a gap in its samples, not 0. A daemon before fan2go 1.0 sent snake_case
// controller states.
func TestStore_ApplyValuesWithMissingValues(t *testing.T) {
	store := NewStore()
	_ = store.ApplySnapshot(testSnapshot())
	values := testValues(1, 4)
	values.Fans["cpu-fan"] = apiv1.FanValues{Pwm: intPtr(4), TargetPwm: intPtr(3)}
	values.Sensors["cpu-temp"] = apiv1.SensorValues{}
	values.Curves["cpu-curve"] = apiv1.CurveValues{}
	values.Controllers["cpu-fan"] = apiv1.ControllerState{State: "waiting_for_sensors"}
	store.ApplyValues(values)

	fan := store.GetFanState("cpu-fan")
	if fan.Fan.Rpm != nil || format(fan.Rpm.Values) != "1000 _" || format(fan.Pwm.Values) != "100 4" {
		t.Errorf("expected a gap in the RPM, got %v %v", format(fan.Rpm.Values), format(fan.Pwm.Values))
	}
	if format(fan.CurvePwm.Values) != "100 3" {
		t.Errorf("expected the target PWM on the axis of the RPM curve, got %v", format(fan.CurvePwm.Values))
	}
	if sensor := store.GetSensorState("cpu-temp"); format(sensor.History.Values) != "45 _" {
		t.Errorf("expected a gap in the sensor, got %v", format(sensor.History.Values))
	}
	if curve := store.GetCurveState("cpu-curve"); format(curve.History.Values) != "120 _" {
		t.Errorf("expected a gap in the curve, got %v", format(curve.History.Values))
	}
	if fan.Controller == nil || fan.Controller.State != "waitingForSensors" {
		t.Errorf("expected the camelCase state, got %+v", fan.Controller)
	}
}

func TestStore_ApplyValuesKeepsTheRetention(t *testing.T) {
	store := NewStore()
	_ = store.ApplySnapshot(testSnapshot())
	cycle := 200 * time.Millisecond
	var last time.Time
	for seq := range uint64(Retention/cycle + 500) {
		values := testValues(seq+2, int(seq))
		last = testTime.Add(time.Duration(seq+1) * cycle)
		values.Time = last
		store.ApplyValues(values)
	}
	for _, samples := range []Samples{store.GetFanState("cpu-fan").Rpm, store.GetCurveState("cpu-curve").History} {
		// the sample exactly Retention before the newest one is kept
		if samples.Len() != int(Retention/cycle)+1 || !samples.Times[0].Equal(last.Add(-Retention)) ||
			!samples.Times[samples.Len()-1].Equal(last) {
			t.Errorf("expected the samples of the last %v, got %d from %v to %v", Retention, samples.Len(),
				samples.Times[0], samples.Times[samples.Len()-1])
		}
	}
}

// A values event of the same control cycle as the newest sample (e.g. the cycle of the snapshot) adds no sample: the
// times stay strictly increasing.
func TestStore_ApplyValuesSkipsSamplesThatAreNotNewer(t *testing.T) {
	store := NewStore()
	_ = store.ApplySnapshot(testSnapshot())
	values := testValues(2, 7)
	values.Time = testTime
	store.ApplyValues(values)
	values = testValues(3, 8)
	values.Time = testTime.Add(-time.Second)
	store.ApplyValues(values)

	fan := store.GetFanState("cpu-fan")
	if fan.Rpm.Len() != 1 || fan.Rpm.Values[0] != 1000 {
		t.Errorf("expected only the sample of the snapshot, got %v", fan.Rpm)
	}
	if *fan.Fan.Rpm != 80 {
		t.Errorf("expected the values of the fan to be updated anyway, got %d", fan.Fan.Rpm)
	}
}

func TestStore_ApplyFan(t *testing.T) {
	store := NewStore()
	_ = store.ApplySnapshot(testSnapshot())
	store.ApplyValues(testValues(2, 2))

	err := store.ApplyFan(&apiv1.FanUpdate{ID: "cpu-fan", Fan: apiv1.Fan{
		Config:       json.RawMessage(`{"id": "cpu-fan", "curve": "new-curve"}`),
		FanCurveData: map[int]float64{0: 0, 128: 900, 255: 1700},
		FanValues:    apiv1.FanValues{Pwm: intPtr(7), Rpm: intPtr(70)},
	}})
	if err != nil {
		t.Fatalf("ApplyFan: %v", err)
	}
	fan := store.GetFanState("cpu-fan")
	if fan.Fan.Config.Curve != "new-curve" || len(fan.Fan.FanCurveData) != 3 || *fan.Fan.Pwm != 7 {
		t.Errorf("expected the new static data, got %+v", fan.Fan)
	}
	if fan.Rpm.Len() != 2 {
		t.Errorf("expected the history to be kept, got %v", fan.Rpm)
	}

	// a new fan is added
	if err := store.ApplyFan(&apiv1.FanUpdate{ID: "new-fan"}); err != nil {
		t.Fatalf("ApplyFan: %v", err)
	}
	if fan := store.GetFanState("new-fan"); fan == nil || fan.Fan.Config.ID != "new-fan" {
		t.Errorf("expected the new fan, got %+v", fan)
	}
}

func TestStore_SetWarnings(t *testing.T) {
	store := NewStore()
	_ = store.ApplySnapshot(testSnapshot())
	store.SetWarnings([]apiv1.WarningEntry{
		{Kind: "sensor", ID: "cpu-temp", Code: "stale"},
		{Kind: "curve", ID: "cpu-curve", Code: "error"},
	})
	if warnings := store.GetFanState("cpu-fan").Warnings; len(warnings) != 0 {
		t.Errorf("expected the warnings to be replaced, got %v", warnings)
	}
	if warnings := store.GetSensorState("cpu-temp").Warnings; len(warnings) != 1 || warnings[0].Code != "stale" {
		t.Errorf("unexpected sensor warnings: %v", warnings)
	}
	if warnings := store.GetCurveState("cpu-curve").Warnings; len(warnings) != 1 || warnings[0].Code != "error" {
		t.Errorf("unexpected curve warnings: %v", warnings)
	}
	if count, supported := store.GetWarningCount(); count != 2 || !supported {
		t.Errorf("expected 2 warnings, got %d (supported: %v)", count, supported)
	}
}

// A daemon with the push API has the warnings API: a snapshot without warnings means that there are none.
func TestStore_SnapshotWithoutWarnings(t *testing.T) {
	store := NewStore()
	snapshot := testSnapshot()
	snapshot.Warnings = nil
	_ = store.ApplySnapshot(snapshot)
	if count, supported := store.GetWarningCount(); count != 0 || !supported {
		t.Errorf("expected no warnings of a daemon with the warnings API, got %d (supported: %v)", count, supported)
	}
}

// The controller states polled from /controller replace those of the stream, and nil (a daemon without the
// controller API) removes them.
func TestStore_SetControllers(t *testing.T) {
	store := NewStore()
	_ = store.ApplySnapshot(testSnapshot())
	since := time.Date(2026, 12, 11, 1, 0, 0, 0, time.UTC)
	controllers := map[string]apiv1.ControllerState{"cpu-fan": {State: "failed", Since: &since, Error: "stuck"}}
	store.SetControllers(controllers)
	controllers["cpu-fan"] = apiv1.ControllerState{State: "changed"}

	expected := &apiv1.ControllerState{State: "failed", Since: &since, Error: "stuck"}
	if controller := store.GetFanState("cpu-fan").Controller; !reflect.DeepEqual(controller, expected) {
		t.Errorf("expected the controller state %+v, got %+v", expected, controller)
	}

	store.SetControllers(nil)
	if controller := store.GetFanState("cpu-fan").Controller; controller != nil {
		t.Errorf("expected no controller state, got %+v", controller)
	}
}

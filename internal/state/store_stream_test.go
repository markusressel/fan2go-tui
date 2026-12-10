package state

import (
	"encoding/json"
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
				MaxPwm:       255,
				FanCurveData: map[int]float64{0: 0, 255: 1800},
				FanValues:    apiv1.FanValues{Pwm: 100, Rpm: 1000},
			},
			"case-fan": {Config: json.RawMessage(`{"id": "case-fan"}`), FanValues: apiv1.FanValues{Pwm: 50, Rpm: 500}},
		},
		Sensors: map[string]apiv1.Sensor{
			"cpu-temp": {Config: json.RawMessage(`{"id": "cpu-temp", "hwMon": {"platform": "k10temp"}}`), SensorValues: apiv1.SensorValues{Value: 45000}},
		},
		Curves: map[string]apiv1.Curve{
			"cpu-curve": {Config: json.RawMessage(`{"id": "cpu-curve", "linear": {"sensor": "cpu-temp"}}`), CurveValues: apiv1.CurveValues{Value: 120}},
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
		Fans:        map[string]apiv1.FanValues{"cpu-fan": {Pwm: value, Rpm: 10 * value}, "unknown-fan": {Pwm: 1}},
		Sensors:     map[string]apiv1.SensorValues{"cpu-temp": {Value: float64(1000 * value)}},
		Curves:      map[string]apiv1.CurveValues{"cpu-curve": {Value: float64(value)}},
		Controllers: map[string]apiv1.ControllerState{"cpu-fan": {State: "stopped", Error: "boom"}},
	}
}

func TestStore_ApplySnapshot(t *testing.T) {
	store := NewStore()
	if err := store.ApplySnapshot(testSnapshot()); err != nil {
		t.Fatalf("ApplySnapshot: %v", err)
	}

	fan := store.GetFanState("cpu-fan")
	if fan == nil || fan.Fan.Config.Curve != "cpu-curve" || fan.Fan.Pwm != 100 || fan.Fan.MaxPwm != 255 || len(fan.Fan.FanCurveData) != 2 {
		t.Fatalf("unexpected fan: %+v", fan)
	}
	if len(fan.RpmValues) != 1 || fan.RpmValues[0] != 1000 || fan.PwmValues[0] != 100 || !fan.Times[0].Equal(testTime) {
		t.Errorf("expected one sample at the time of the snapshot, got %v %v %v", fan.RpmValues, fan.PwmValues, fan.Times)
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
	if sensor == nil || sensor.Sensor.Config.HwMon == nil || sensor.Sensor.Value != 45000 || sensor.Values[0] != 45 {
		t.Errorf("unexpected sensor (the history is in degrees): %+v", sensor)
	}
	curve := store.GetCurveState("cpu-curve")
	if curve == nil || curve.Curve.Config.Linear == nil || curve.Values[0] != 120 {
		t.Errorf("unexpected curve: %+v", curve)
	}

	// the next snapshot (e.g. after a reconnect or a config reload) replaces the items: the ones that still exist
	// keep their history, the others are removed
	next := testSnapshot()
	delete(next.Fans, "case-fan")
	next.Fans["cpu-fan"] = apiv1.Fan{Config: json.RawMessage(`{"id": "cpu-fan", "curve": "other-curve"}`), FanValues: apiv1.FanValues{Pwm: 200, Rpm: 2000}}
	next.Controllers = nil
	next.Warnings = nil
	if err := store.ApplySnapshot(next); err != nil {
		t.Fatalf("ApplySnapshot: %v", err)
	}
	if store.GetFanState("case-fan") != nil {
		t.Errorf("expected case-fan to be removed")
	}
	fan = store.GetFanState("cpu-fan")
	if fan.Fan.Config.Curve != "other-curve" || len(fan.RpmValues) != 2 || fan.RpmValues[1] != 2000 {
		t.Errorf("expected the new config and the history, got %+v", fan)
	}
	if fan.Controller != nil || len(fan.Warnings) != 0 {
		t.Errorf("expected the controllers and warnings of the snapshot, got %v %v", fan.Controller, fan.Warnings)
	}
}

func TestStore_ApplySnapshotWithAnInvalidConfig(t *testing.T) {
	snapshot := testSnapshot()
	snapshot.Sensors["cpu-temp"] = apiv1.Sensor{Config: json.RawMessage(`{"id": 1}`), SensorValues: apiv1.SensorValues{Value: 1000}}

	store := NewStore()
	if err := store.ApplySnapshot(snapshot); err == nil {
		t.Errorf("expected an error")
	}
	if sensor := store.GetSensorState("cpu-temp"); sensor == nil || sensor.Sensor.Config.ID != "cpu-temp" || sensor.Values[0] != 1 {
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
	if len(fan.RpmValues) != 4 || len(fan.PwmValues) != 4 || len(fan.Times) != 4 {
		t.Fatalf("expected 4 samples, got %v %v %v", fan.RpmValues, fan.PwmValues, fan.Times)
	}
	if fan.PwmValues[3] != 4 || fan.RpmValues[3] != 40 || !fan.Times[3].Equal(testTime.Add(4*time.Second)) {
		t.Errorf("unexpected last sample: %v %v %v", fan.PwmValues, fan.RpmValues, fan.Times)
	}
	if fan.Fan.Pwm != 4 || fan.Fan.Config.Curve != "cpu-curve" || len(fan.Fan.FanCurveData) != 2 {
		t.Errorf("expected the new values and the static data, got %+v", fan.Fan)
	}
	if before.Pwm != 100 {
		t.Errorf("expected the fan returned before to stay unchanged, got %d", before.Pwm)
	}
	if fan.Controller == nil || fan.Controller.State != "stopped" || fan.Controller.Error != "boom" {
		t.Errorf("unexpected controller: %v", fan.Controller)
	}
	// case-fan had no values in the events
	if other := store.GetFanState("case-fan"); len(other.RpmValues) != 1 {
		t.Errorf("expected no samples for items without values, got %v", other.RpmValues)
	}
	if store.GetFanState("unknown-fan") != nil {
		t.Errorf("expected values of unknown items to be ignored")
	}
	if sensor := store.GetSensorState("cpu-temp"); len(sensor.Values) != 4 || sensor.Values[3] != 4 || sensor.Sensor.Value != 4000 {
		t.Errorf("unexpected sensor: %v %+v", sensor.Values, sensor.Sensor)
	}
	if curve := store.GetCurveState("cpu-curve"); len(curve.Values) != 4 || curve.Values[3] != 4 {
		t.Errorf("unexpected curve: %v", curve.Values)
	}
}

func TestStore_ApplyValuesKeepsMaxHistory(t *testing.T) {
	store := NewStore()
	_ = store.ApplySnapshot(testSnapshot())
	for seq := range uint64(DefaultMaxHistory + 10) {
		store.ApplyValues(testValues(seq+2, int(seq)))
	}
	fan := store.GetFanState("cpu-fan")
	if len(fan.RpmValues) != DefaultMaxHistory || len(fan.Times) != DefaultMaxHistory {
		t.Errorf("expected %d samples, got %d, %d", DefaultMaxHistory, len(fan.RpmValues), len(fan.Times))
	}
}

func TestStore_ApplyFan(t *testing.T) {
	store := NewStore()
	_ = store.ApplySnapshot(testSnapshot())
	store.ApplyValues(testValues(2, 2))

	err := store.ApplyFan(&apiv1.FanUpdate{ID: "cpu-fan", Fan: apiv1.Fan{
		Config:       json.RawMessage(`{"id": "cpu-fan", "curve": "new-curve"}`),
		FanCurveData: map[int]float64{0: 0, 128: 900, 255: 1700},
		FanValues:    apiv1.FanValues{Pwm: 7, Rpm: 70},
	}})
	if err != nil {
		t.Fatalf("ApplyFan: %v", err)
	}
	fan := store.GetFanState("cpu-fan")
	if fan.Fan.Config.Curve != "new-curve" || len(fan.Fan.FanCurveData) != 3 || fan.Fan.Pwm != 7 {
		t.Errorf("expected the new static data, got %+v", fan.Fan)
	}
	if len(fan.RpmValues) != 2 {
		t.Errorf("expected the history to be kept, got %v", fan.RpmValues)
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
	if len(store.GetWarnings()) != 2 {
		t.Errorf("expected 2 warnings, got %v", store.GetWarnings())
	}
}

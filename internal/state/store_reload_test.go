package state

import (
	"encoding/json"
	"testing"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
)

// reloadSnapshot is the first snapshot after a config reload: the controller of cpu-fan is still initializing, so
// the daemon doesn't know its limits and RPM curve yet.
func reloadSnapshot() *apiv1.Snapshot {
	snapshot := testSnapshot()
	snapshot.Generation = "gen-2"
	snapshot.Fans["cpu-fan"] = apiv1.Fan{
		Config:   json.RawMessage(`{"id": "cpu-fan", "curve": "cpu-curve"}`),
		StartPwm: intPtr(120),
	}
	snapshot.Controllers = map[string]apiv1.ControllerState{"cpu-fan": {State: "initializing"}}
	return snapshot
}

func TestStore_ApplySnapshot_HoldsStaticDataWhileInitializing(t *testing.T) {
	store := NewStore()
	_ = store.ApplySnapshot(testSnapshot())
	_ = store.ApplySnapshot(reloadSnapshot())

	fan := store.GetFanState("cpu-fan").Fan
	if len(fan.FanCurveData) != 2 || fan.MaxPwm == nil || *fan.MaxPwm != 255 {
		t.Errorf("expected the previous curve data and limits, got %+v", fan)
	}
	if fan.StartPwm == nil || *fan.StartPwm != 120 {
		t.Errorf("expected the start PWM of the snapshot, got %v", fan.StartPwm)
	}
	if fan.Pwm != nil || fan.Rpm != nil {
		t.Errorf("expected the values of the snapshot, got pwm %v rpm %v", fan.Pwm, fan.Rpm)
	}

	// values while initializing keep the held data
	values := testValues(2, 3)
	values.Generation = "gen-2"
	values.Controllers = map[string]apiv1.ControllerState{"cpu-fan": {State: "initializing"}}
	store.ApplyValues(values)
	fan = store.GetFanState("cpu-fan").Fan
	if len(fan.FanCurveData) != 2 || *fan.Pwm != 3 {
		t.Errorf("expected the held curve data and the new values, got %+v", fan)
	}

	// the fan event replaces it
	err := store.ApplyFan(&apiv1.FanUpdate{ID: "cpu-fan", Fan: apiv1.Fan{
		Config:       json.RawMessage(`{"id": "cpu-fan", "curve": "cpu-curve"}`),
		MinPwm:       intPtr(30),
		FanCurveData: map[int]float64{0: 0, 128: 900, 255: 1700},
	}})
	if err != nil {
		t.Fatalf("ApplyFan: %v", err)
	}
	values.Seq = 3
	values.Controllers = map[string]apiv1.ControllerState{"cpu-fan": {State: "running"}}
	store.ApplyValues(values)
	fan = store.GetFanState("cpu-fan").Fan
	if len(fan.FanCurveData) != 3 || fan.MaxPwm != nil || *fan.MinPwm != 30 {
		t.Errorf("expected the data of the fan event, got %+v", fan)
	}
}

func TestStore_ApplyValues_ReleasesHeldDataWithoutFanEvent(t *testing.T) {
	store := NewStore()
	_ = store.ApplySnapshot(testSnapshot())
	_ = store.ApplySnapshot(reloadSnapshot())

	values := testValues(2, 4)
	values.Generation = "gen-2"
	values.Controllers = map[string]apiv1.ControllerState{"cpu-fan": {State: "running"}}
	store.ApplyValues(values)

	fan := store.GetFanState("cpu-fan").Fan
	if len(fan.FanCurveData) != 0 || fan.MaxPwm != nil || *fan.StartPwm != 120 {
		t.Errorf("expected the data of the snapshot, got %+v", fan)
	}
	if *fan.Pwm != 4 {
		t.Errorf("expected the current values, got pwm %v", *fan.Pwm)
	}
}

func TestStore_ApplySnapshot_DoesNotHoldWhenRunning(t *testing.T) {
	store := NewStore()
	_ = store.ApplySnapshot(testSnapshot())
	snapshot := reloadSnapshot()
	snapshot.Controllers = map[string]apiv1.ControllerState{"cpu-fan": {State: "running"}}
	_ = store.ApplySnapshot(snapshot)

	if fan := store.GetFanState("cpu-fan").Fan; len(fan.FanCurveData) != 0 || fan.MaxPwm != nil {
		t.Errorf("expected the data of the snapshot, got %+v", fan)
	}
}

func TestStore_ApplySnapshot_DoesNotHoldForNewFans(t *testing.T) {
	store := NewStore()
	_ = store.ApplySnapshot(reloadSnapshot())

	if fan := store.GetFanState("cpu-fan").Fan; len(fan.FanCurveData) != 0 || fan.MaxPwm != nil {
		t.Errorf("expected the data of the snapshot, got %+v", fan)
	}
}

func TestStore_KeepsHoldingAcrossSnapshotsAndEmptyFanEvents(t *testing.T) {
	store := NewStore()
	_ = store.ApplySnapshot(testSnapshot())
	_ = store.ApplySnapshot(reloadSnapshot())
	// a reconnect while still initializing
	_ = store.ApplySnapshot(reloadSnapshot())
	// a fan event without the data
	err := store.ApplyFan(&apiv1.FanUpdate{ID: "cpu-fan", Fan: apiv1.Fan{Config: json.RawMessage(`{"id": "cpu-fan"}`)}})
	if err != nil {
		t.Fatalf("ApplyFan: %v", err)
	}
	if fan := store.GetFanState("cpu-fan").Fan; len(fan.FanCurveData) != 2 || fan.MaxPwm == nil || *fan.MaxPwm != 255 {
		t.Errorf("expected the previous curve data and limits, got %+v", fan)
	}

	// the controller states of polling release it too
	store.SetControllers(map[string]apiv1.ControllerState{"cpu-fan": {State: "running"}})
	if fan := store.GetFanState("cpu-fan").Fan; len(fan.FanCurveData) != 0 || fan.MaxPwm != nil {
		t.Errorf("expected the data of the fan event, got %+v", fan)
	}
}

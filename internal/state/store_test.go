package state

import (
	"fan2go-tui/internal/client"
	"testing"
	"time"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
)

func TestStore_Fans(t *testing.T) {
	store := NewStore()

	fanMap := map[string]*client.Fan{
		"fan-1": {Config: client.FanConfig{ID: "fan-1"}, FanValues: apiv1.FanValues{Rpm: intPtr(1000), Pwm: intPtr(100)}},
	}
	store.UpdateFans(fanMap)

	fans := store.GetFans()
	if len(fans) != 1 || *fans["fan-1"].Rpm != 1000 {
		t.Fatalf("expected fan-1 with rpm 1000")
	}

	fanState := store.GetFanState("fan-1")
	if fanState.Rpm.Len() != 1 || fanState.Rpm.Values[0] != 1000 {
		t.Fatalf("expected the RPM of fan-1 to have 1000")
	}
	if fanState.Pwm.Len() != 1 || fanState.Pwm.Values[0] != 100 {
		t.Fatalf("expected the PWM of fan-1 to have 100")
	}

	// Update again
	fanMap["fan-1"] = &client.Fan{Config: client.FanConfig{ID: "fan-1"}, FanValues: apiv1.FanValues{Rpm: intPtr(1500), Pwm: intPtr(150)}}
	store.UpdateFans(fanMap)

	fanState = store.GetFanState("fan-1")
	if fanState.Rpm.Len() != 2 || fanState.Rpm.Values[1] != 1500 {
		t.Fatalf("expected the RPM of fan-1 to append 1500")
	}

	// Test removal
	store.UpdateFans(map[string]*client.Fan{})
	if store.GetFanState("fan-1") != nil {
		t.Fatalf("expected fan-1 to be removed")
	}
}

func TestStore_Curves(t *testing.T) {
	store := NewStore()

	curveMap := map[string]*client.Curve{
		"curve-1": {Config: client.CurveConfig{ID: "curve-1"}, CurveValues: apiv1.CurveValues{Value: floatPtr(120)}},
	}
	store.UpdateCurves(curveMap)

	curves := store.GetCurves()
	if len(curves) != 1 || *curves["curve-1"].Value != 120 {
		t.Fatalf("expected curve-1 with value 120")
	}

	curveState := store.GetCurveState("curve-1")
	if curveState.History.Len() != 1 || curveState.History.Values[0] != 120 {
		t.Fatalf("expected curve-1 Values to have 120")
	}

	store.UpdateCurves(map[string]*client.Curve{})
	if store.GetCurveState("curve-1") != nil {
		t.Fatalf("expected curve-1 to be removed")
	}
}

func TestStore_Sensors(t *testing.T) {
	store := NewStore()

	sensorMap := map[string]*client.Sensor{
		"sensor-1": {Config: client.SensorConfig{ID: "sensor-1"}, SensorValues: apiv1.SensorValues{Value: floatPtr(45000)}},
	}
	store.UpdateSensors(sensorMap)

	sensors := store.GetSensors()
	if len(sensors) != 1 || *sensors["sensor-1"].Value != 45000 {
		t.Fatalf("expected sensor-1 with moving avg 45000")
	}

	sensorState := store.GetSensorState("sensor-1")
	if sensorState.History.Len() != 1 || sensorState.History.Values[0] != 45.0 {
		t.Fatalf("expected sensor-1 Values to have 45.0")
	}

	store.UpdateSensors(map[string]*client.Sensor{})
	if store.GetSensorState("sensor-1") != nil {
		t.Fatalf("expected sensor-1 to be removed")
	}
}

func TestStore_HasData(t *testing.T) {
	store := NewStore()
	if store.HasData() {
		t.Fatalf("expected empty store to return false for HasData")
	}

	store.UpdateFans(map[string]*client.Fan{
		"fan-1": {Config: client.FanConfig{ID: "fan-1"}},
	})
	if !store.HasData() {
		t.Fatalf("expected store with fans to return true for HasData")
	}
}

// Regression: the UI read the value history of the states returned by the getters while the poller appended to it,
// without the lock of the store (a data race, found by "go test -race"). The getters return copies of the states
// now, and the store never changes the samples it handed out (see Samples).
func TestStore_StatesAreCopies(t *testing.T) {
	store := NewStore()
	update := func(value int) {
		store.UpdateFans(map[string]*client.Fan{"fan": {Config: client.FanConfig{ID: "fan"}, FanValues: apiv1.FanValues{Rpm: intPtr(value), Pwm: intPtr(value)}}})
		store.UpdateCurves(map[string]*client.Curve{"curve": {Config: client.CurveConfig{ID: "curve"}, CurveValues: apiv1.CurveValues{Value: floatPtr(float64(value))}}})
		store.UpdateSensors(map[string]*client.Sensor{"sensor": {Config: client.SensorConfig{ID: "sensor"}, SensorValues: apiv1.SensorValues{Value: floatPtr(float64(value))}}})
	}
	update(1)

	fanState, curveState, sensorState := store.GetFanState("fan"), store.GetCurveState("curve"), store.GetSensorState("sensor")
	done := make(chan struct{})
	go func() {
		defer close(done)
		for value := 2; value < 100; value++ {
			update(value)
		}
	}()
	// read while the store is updated, like the UI does
	for range 100 {
		_ = fanState.Rpm.Buckets(time.Millisecond, 10)
		_ = fanState.Pwm.Buckets(time.Millisecond, 10)
		_ = curveState.History.Buckets(time.Millisecond, 10)
		_ = sensorState.History.Buckets(time.Millisecond, 10)
		// a newer state shares the arrays of the samples with the store, read it as well
		_ = store.GetFanState("fan").Rpm.Buckets(time.Millisecond, 10)
	}
	<-done

	if fanState.Rpm.Len() != 1 || fanState.Pwm.Len() != 1 || curveState.History.Len() != 1 || sensorState.History.Len() != 1 {
		t.Errorf("expected the returned states to keep their values")
	}
	if fanState = store.GetFanState("fan"); fanState.Rpm.Len() != 99 || fanState.Rpm.Values[98] != 99 {
		t.Errorf("expected the new state to have all values, got %v", fanState.Rpm.Values)
	}
}

// Regression: polled samples are a poll interval apart. With an interval longer than MinHoldGap, every empty bucket
// between two polls was a gap, and the graphs showed single dots instead of lines.
func TestStore_PolledSamplesHoldTheLine(t *testing.T) {
	store := NewStore()
	store.SetPollInterval(5 * time.Second)
	start := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	for i, rpm := range []int{1000, 1100, 1200} {
		fans := map[string]*client.Fan{"fan": {Config: client.FanConfig{ID: "fan"}, FanValues: apiv1.FanValues{Rpm: intPtr(rpm)}}}
		store.updateFans(fans, start.Add(time.Duration(i)*5*time.Second))
	}
	// a pause of more than two poll intervals is still a gap
	store.updateFans(map[string]*client.Fan{"fan": {Config: client.FanConfig{ID: "fan"}, FanValues: apiv1.FanValues{Rpm: intPtr(1300)}}}, start.Add(30*time.Second))

	buckets := store.GetFanState("fan").Rpm.Buckets(time.Second, 31)
	if expected, actual := "1000 1000 1000 1000 1000 1100 1100 1100 1100 1100 1200 _ _ _ _ _ _ _ _ _ _ _ _ _ _ _ _ _ _ _ 1300", format(buckets); actual != expected {
		t.Errorf("expected %q, got %q", expected, actual)
	}
}

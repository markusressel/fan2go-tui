package state

import (
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
)

// testHistory returns a history event with a sample at testTime + each offset (in seconds) for the items of
// testSnapshot: cpu-fan with the PWM offset and the RPM 10 * offset + 5 (to tell history samples from others),
// cpu-temp 1000 * offset, cpu-curve offset, and an unknown fan.
func testHistory(generation string, offsets ...int) *apiv1.History {
	history := &apiv1.History{
		Generation: generation,
		Fans:       map[string]apiv1.FanSeries{},
		Sensors:    map[string]apiv1.SensorSeries{},
		Curves:     map[string]apiv1.CurveSeries{},
	}
	var fan, unknown apiv1.FanSeries
	var sensor apiv1.SensorSeries
	var curve apiv1.CurveSeries
	for _, offset := range offsets {
		history.Times = append(history.Times, testTime.Add(time.Duration(offset)*time.Second))
		fan.Pwm = append(fan.Pwm, intPtr(offset))
		fan.Rpm = append(fan.Rpm, intPtr(10*offset+5))
		fan.RpmMovingAvg = append(fan.RpmMovingAvg, floatPtr(float64(10*offset)))
		unknown.Pwm = append(unknown.Pwm, intPtr(1))
		unknown.Rpm = append(unknown.Rpm, intPtr(1))
		sensor.Value = append(sensor.Value, floatPtr(float64(1000*offset)))
		curve.Value = append(curve.Value, floatPtr(float64(offset)))
	}
	history.Fans["cpu-fan"] = fan
	history.Fans["unknown-fan"] = unknown
	history.Sensors["cpu-temp"] = sensor
	history.Curves["cpu-curve"] = curve
	return history
}

// valuesAt returns a values event at testTime + offset seconds, with the RPM 10 * offset (see testHistory).
func valuesAt(offset int) *apiv1.Values {
	values := testValues(uint64(offset), offset)
	values.Time = testTime.Add(time.Duration(offset) * time.Second)
	return values
}

// offsets returns the times of samples as seconds after testTime.
func offsets(samples Samples) string {
	result := ""
	for i, sampleTime := range samples.Times {
		if i > 0 {
			result += " "
		}
		result += fmt.Sprint(sampleTime.Sub(testTime).Seconds())
	}
	return result
}

func snapshotAt(generation string, offset int) *apiv1.Snapshot {
	snapshot := testSnapshot()
	snapshot.Generation = generation
	snapshot.Time = testTime.Add(time.Duration(offset) * time.Second)
	return snapshot
}

func TestStore_ApplyHistory(t *testing.T) {
	store := NewStore()
	_ = store.ApplySnapshot(testSnapshot())
	before := store.GetFanState("cpu-fan")
	// the last entry is the cycle of the snapshot
	if err := store.ApplyHistory(testHistory("gen-1", -3, -2, -1, 0)); err != nil {
		t.Fatalf("ApplyHistory: %v", err)
	}
	store.ApplyValues(valuesAt(1))

	fan := store.GetFanState("cpu-fan")
	if offsets(fan.Rpm) != "-3 -2 -1 0 1" || format(fan.Rpm.Values) != "-25 -15 -5 1000 10" ||
		format(fan.Pwm.Values) != "-3 -2 -1 100 1" || offsets(fan.Pwm) != offsets(fan.Rpm) {
		t.Errorf("expected the history before the snapshot, got %v %v", fan.Rpm, fan.Pwm)
	}
	if sensor := store.GetSensorState("cpu-temp"); format(sensor.History.Values) != "-3 -2 -1 45 1" {
		t.Errorf("expected the sensor history in degrees, got %v", sensor.History.Values)
	}
	if curve := store.GetCurveState("cpu-curve"); format(curve.History.Values) != "-3 -2 -1 120 1" {
		t.Errorf("unexpected curve history %v", curve.History.Values)
	}
	// only the samples of the snapshot and of the values event (its last value)
	if other := store.GetFanState("case-fan"); offsets(other.Rpm) != "0 1" {
		t.Errorf("expected no history for an item without one, got %v", other.Rpm)
	}
	if store.GetFanState("unknown-fan") != nil {
		t.Errorf("expected the history of unknown items to be ignored")
	}
	if before.Rpm.Len() != 1 {
		t.Errorf("expected a state returned before to stay unchanged, got %v", before.Rpm)
	}
}

// Gaps of the history (null) are gaps of the samples, not 0. The PWM on the axis of the RPM curve is the target PWM,
// the raw PWM where there is no target.
func TestStore_ApplyHistoryWithGaps(t *testing.T) {
	store := NewStore()
	_ = store.ApplySnapshot(testSnapshot())
	history := testHistory("gen-1", -3, -2, -1)
	fan := history.Fans["cpu-fan"]
	fan.Rpm[1] = nil
	fan.TargetPwm = []*int{intPtr(7), nil, intPtr(9)}
	history.Fans["cpu-fan"] = fan
	history.Sensors["cpu-temp"].Value[0] = nil
	history.Curves["cpu-curve"].Value[2] = nil
	if err := store.ApplyHistory(history); err != nil {
		t.Fatalf("ApplyHistory: %v", err)
	}

	state := store.GetFanState("cpu-fan")
	if format(state.Rpm.Values) != "-25 _ -5 1000" {
		t.Errorf("expected a gap in the RPM, got %v", format(state.Rpm.Values))
	}
	if format(state.CurvePwm.Values) != "7 -2 9 100" {
		t.Errorf("expected the target PWM, else the raw PWM, got %v", format(state.CurvePwm.Values))
	}
	if sensor := store.GetSensorState("cpu-temp"); format(sensor.History.Values) != "_ -2 -1 45" {
		t.Errorf("expected a gap in the sensor history, got %v", format(sensor.History.Values))
	}
	if curve := store.GetCurveState("cpu-curve"); format(curve.History.Values) != "-3 -2 _ 120" {
		t.Errorf("expected a gap in the curve history, got %v", format(curve.History.Values))
	}
}

// A daemon before fan2go 1.0 sends no targetPwm series: the PWM on the axis of the RPM curve is the raw PWM.
func TestStore_ApplyHistoryWithoutTargetPwm(t *testing.T) {
	store := NewStore()
	_ = store.ApplySnapshot(testSnapshot())
	if err := store.ApplyHistory(testHistory("gen-1", -2, -1)); err != nil {
		t.Fatalf("ApplyHistory: %v", err)
	}
	if state := store.GetFanState("cpu-fan"); format(state.CurvePwm.Values) != "-2 -1 100" {
		t.Errorf("expected the raw PWM, got %v", format(state.CurvePwm.Values))
	}
}

// After a reconnect, the history overlaps the samples the store has from the connection before: those are kept, the
// history fills only the time before them and the time while disconnected.
func TestStore_ApplyHistoryAfterAReconnect(t *testing.T) {
	store := NewStore()
	_ = store.ApplySnapshot(snapshotAt("gen-1", 0))
	for offset := 1; offset <= 3; offset++ {
		store.ApplyValues(valuesAt(offset))
	}

	// disconnected after 3, reconnected at 6
	_ = store.ApplySnapshot(snapshotAt("gen-1", 6))
	if err := store.ApplyHistory(testHistory("gen-1", -2, -1, 0, 1, 2, 3, 4, 5, 6)); err != nil {
		t.Fatalf("ApplyHistory: %v", err)
	}
	store.ApplyValues(valuesAt(7))

	fan := store.GetFanState("cpu-fan")
	if offsets(fan.Rpm) != "-2 -1 0 1 2 3 4 5 6 7" {
		t.Errorf("expected each cycle once, in order, got %v", offsets(fan.Rpm))
	}
	if format(fan.Rpm.Values) != "-15 -5 1000 10 20 30 45 55 1000 70" {
		t.Errorf("expected the samples of the store to be kept, got %v", fan.Rpm.Values)
	}

	// the same history again (e.g. another reconnect at the same time) changes nothing
	_ = store.ApplyHistory(testHistory("gen-1", -2, -1, 0, 1, 2, 3, 4, 5, 6))
	if again := store.GetFanState("cpu-fan"); format(again.Rpm.Values) != format(fan.Rpm.Values) {
		t.Errorf("expected no duplicates, got %v", again.Rpm.Values)
	}
}

// A new generation (the daemon restarted or reloaded its config) starts a new history: the items that still exist
// keep their samples from before, followed by the new history.
func TestStore_ApplyHistoryOfANewGeneration(t *testing.T) {
	store := NewStore()
	_ = store.ApplySnapshot(snapshotAt("gen-1", 0))
	store.ApplyValues(valuesAt(1))
	store.ApplyValues(valuesAt(2))

	next := snapshotAt("gen-2", 10)
	delete(next.Fans, "case-fan")
	_ = store.ApplySnapshot(next)
	history := testHistory("gen-2", 8, 9, 10)
	history.Fans["case-fan"] = history.Fans["cpu-fan"]
	if err := store.ApplyHistory(history); err != nil {
		t.Fatalf("ApplyHistory: %v", err)
	}

	if fan := store.GetFanState("cpu-fan"); offsets(fan.Rpm) != "0 1 2 8 9 10" {
		t.Errorf("expected the old samples and the new history, got %v", offsets(fan.Rpm))
	}
	if store.GetFanState("case-fan") != nil {
		t.Errorf("expected the removed fan to stay removed")
	}

	// a history of another generation than the snapshot is ignored
	if err := store.ApplyHistory(testHistory("gen-1", 3, 4)); err == nil {
		t.Errorf("expected an error for a history of another generation")
	}
	if fan := store.GetFanState("cpu-fan"); offsets(fan.Rpm) != "0 1 2 8 9 10" {
		t.Errorf("expected the history of another generation to be ignored, got %v", offsets(fan.Rpm))
	}
}

func TestStore_ApplyHistoryWithSeriesOfTheWrongLength(t *testing.T) {
	store := NewStore()
	_ = store.ApplySnapshot(testSnapshot())
	history := testHistory("gen-1", -2, -1)
	history.Sensors["cpu-temp"] = apiv1.SensorSeries{Value: []*float64{floatPtr(1)}}
	if err := store.ApplyHistory(history); err == nil {
		t.Errorf("expected an error")
	}
	if sensor := store.GetSensorState("cpu-temp"); sensor.History.Len() != 1 {
		t.Errorf("expected the broken series to be ignored, got %v", sensor.History)
	}
	if fan := store.GetFanState("cpu-fan"); fan.Rpm.Len() != 3 {
		t.Errorf("expected the other series to be applied, got %v", fan.Rpm)
	}
}

func TestStore_ApplyHistoryKeepsTheRetention(t *testing.T) {
	store := NewStore()
	_ = store.ApplySnapshot(testSnapshot())
	retention := int(Retention.Seconds())
	if err := store.ApplyHistory(testHistory("gen-1", -retention-60, -retention, -1)); err != nil {
		t.Fatalf("ApplyHistory: %v", err)
	}
	if fan := store.GetFanState("cpu-fan"); offsets(fan.Rpm) != fmt.Sprintf("%d -1 0", -retention) {
		t.Errorf("expected the samples of the last %v, got %v", Retention, offsets(fan.Rpm))
	}
}

// The samples the getters return share their arrays with the store, which keeps appending, trimming and merging the
// history in: under -race, readers that keep and read them while the store changes must see neither a data race nor
// a change of the samples they got.
func TestStore_SamplesSharedWithReaders(t *testing.T) {
	store := NewStore()
	// a short retention, so the samples are also trimmed
	store.retention = 20 * time.Second
	const rounds = 200

	done := make(chan struct{})
	go func() {
		defer close(done)
		offset := 0
		for round := range rounds {
			// a reconnect every 10 rounds, a config reload (new generation) every 50
			generation := fmt.Sprint(round / 50)
			if round%10 == 0 {
				if err := store.ApplySnapshot(snapshotAt(generation, offset)); err != nil {
					t.Error(err)
				}
				// the history overlaps the samples the store has, and reaches beyond the retention
				if err := store.ApplyHistory(testHistory(generation, offset-30, offset-12, offset-11, offset-1)); err != nil {
					t.Error(err)
				}
			}
			offset++
			store.ApplyValues(valuesAt(offset))
		}
	}()

	type kept struct {
		samples Samples
		times   []time.Time
		values  []float64
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var all []kept
			for {
				select {
				case <-done:
					for _, k := range all {
						if !slices.EqualFunc(k.samples.Times, k.times, time.Time.Equal) || !slices.Equal(k.samples.Values, k.values) {
							t.Errorf("samples changed after they were handed out: %v, expected %v", k.samples, k.values)
							return
						}
					}
					return
				default:
				}
				fs := store.GetFanState("cpu-fan")
				if fs == nil {
					continue
				}
				for i := 1; i < fs.Rpm.Len(); i++ {
					if !fs.Rpm.Times[i].After(fs.Rpm.Times[i-1]) {
						t.Errorf("times not increasing at %d: %s", i, offsets(fs.Rpm))
						return
					}
				}
				_ = fs.Rpm.Buckets(time.Second, 30)
				all = append(all, kept{fs.Rpm, slices.Clone(fs.Rpm.Times), slices.Clone(fs.Rpm.Values)})
			}
		}()
	}
	wg.Wait()
}

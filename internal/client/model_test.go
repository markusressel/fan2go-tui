package client

import (
	"encoding/json"
	"testing"
	"time"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
)

func TestFanFromApi(t *testing.T) {
	fan, err := FanFromApi("cpu", apiv1.Fan{
		Label:        "CPU",
		Config:       json.RawMessage(`{"id": "cpu", "curve": "cpu-curve", "minPwm": 30, "hwMon": {"platform": "nct6798"}}`),
		MinPwm:       intPtr(30),
		MaxPwm:       intPtr(255),
		FanCurveData: map[int]float64{0: 0, 255: 1800},
		FanValues:    apiv1.FanValues{Pwm: intPtr(128), Rpm: intPtr(900)},
	})
	if err != nil {
		t.Fatalf("FanFromApi: %v", err)
	}
	if fan.Config.ID != "cpu" || fan.Config.Curve != "cpu-curve" || fan.Config.HwMon == nil || *fan.Config.MinPwm != 30 {
		t.Errorf("config not decoded: %+v", fan.Config)
	}
	if *fan.Pwm != 128 || *fan.Rpm != 900 || *fan.MaxPwm != 255 || len(fan.FanCurveData) != 2 || fan.Label != "CPU" {
		t.Errorf("unexpected fan: %+v", fan)
	}
}

func TestFromApiWithAnInvalidConfig(t *testing.T) {
	fan, err := FanFromApi("cpu", apiv1.Fan{Config: json.RawMessage(`{"curve": 1}`), FanValues: apiv1.FanValues{Rpm: intPtr(5)}})
	if err == nil || fan == nil || fan.Config.ID != "cpu" || *fan.Rpm != 5 {
		t.Errorf("expected the fan with only the id in its config and an error, got %+v, %v", fan, err)
	}
	curve, err := CurveFromApi("c", apiv1.Curve{Config: json.RawMessage(`[]`)})
	if err == nil || curve == nil || curve.Config.ID != "c" {
		t.Errorf("expected the curve with only the id in its config and an error, got %+v, %v", curve, err)
	}
	// a missing config is no error
	sensor, err := SensorFromApi("s", apiv1.Sensor{})
	if err != nil || sensor == nil || sensor.Config.ID != "s" {
		t.Errorf("expected the sensor with the id in its config, got %+v, %v", sensor, err)
	}
}

func TestSensorFromApi(t *testing.T) {
	sensor, err := SensorFromApi("cpu-temp", apiv1.Sensor{
		Label:        "Tdie",
		Config:       json.RawMessage(`{"id": "cpu-temp", "hwMon": {"platform": "k10temp", "index": 1}}`),
		SensorValues: apiv1.SensorValues{Value: floatPtr(48500), Stale: true},
	})
	if err != nil {
		t.Fatalf("SensorFromApi: %v", err)
	}
	if sensor.Config.HwMon == nil || sensor.Config.HwMon.Platform != "k10temp" || *sensor.Value != 48500 || !sensor.Stale {
		t.Errorf("unexpected sensor: %+v", sensor)
	}
}

// The REST API of fan2go 1.0 sends the field names of the push API, and null for values an item doesn't have.
func TestSensorFromRest(t *testing.T) {
	var sensor Sensor
	if err := json.Unmarshal([]byte(`{"label": "Tdie", "config": {"id": "cpu-temp"}, "value": 45250.5, "lastReadingTime": "2026-01-02T03:04:05Z", "readFailures": 2}`), &sensor); err != nil {
		t.Fatal(err)
	}
	if sensor.Config.ID != "cpu-temp" || *sensor.Value != 45250.5 || sensor.ReadFailures != 2 || sensor.Label != "Tdie" ||
		!sensor.LastReadingTime.Equal(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)) {
		t.Errorf("unexpected sensor: %+v", sensor)
	}

	var unread Sensor
	if err := json.Unmarshal([]byte(`{"config": {"id": "cpu-temp"}, "value": null, "lastReadingTime": null}`), &unread); err != nil {
		t.Fatal(err)
	}
	if unread.Value != nil || unread.LastReadingTime != nil {
		t.Errorf("expected no value before the first reading, got %+v", unread)
	}
}

// Daemons before fan2go 1.0 named the config of a sensor "configuration" and its value "movingAvg".
func TestSensorFromRestOfAnOlderDaemon(t *testing.T) {
	var sensor Sensor
	if err := json.Unmarshal([]byte(`{"label": "Tdie", "configuration": {"id": "cpu-temp"}, "movingAvg": 45250.5, "lastReadingTime": "0001-01-01T00:00:00Z", "readFailures": 2}`), &sensor); err != nil {
		t.Fatal(err)
	}
	if sensor.Config.ID != "cpu-temp" || *sensor.Value != 45250.5 || sensor.ReadFailures != 2 || sensor.Label != "Tdie" {
		t.Errorf("unexpected sensor: %+v", sensor)
	}
	if sensor.LastReadingTime != nil {
		t.Errorf("expected the zero time to mean no reading, got %v", sensor.LastReadingTime)
	}
}

// A sensor serializes in the form of the REST API of fan2go 1.0 (the demo server sends it), and decodes again.
func TestSensorRestRoundTrip(t *testing.T) {
	since := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	sensor := Sensor{Label: "Tdie", Config: SensorConfig{ID: "cpu-temp"}, SensorValues: apiv1.SensorValues{Value: floatPtr(45250.5), LastReadingTime: &since}}
	data, err := json.Marshal(&sensor)
	if err != nil {
		t.Fatal(err)
	}
	var back Sensor
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if back.Config.ID != "cpu-temp" || *back.Value != 45250.5 || !back.LastReadingTime.Equal(since) {
		t.Errorf("round trip: %s gave %+v", data, back)
	}
}

func TestFanFromRest(t *testing.T) {
	var fan Fan
	if err := json.Unmarshal([]byte(`{"label": "CPU", "config": {"id": "cpu"}, "minPwm": 30, "startPwm": null, "maxPwm": 255, "fanCurveData": null, "pwm": 128, "targetPwm": 120, "rpm": null, "rpmMovingAvg": null}`), &fan); err != nil {
		t.Fatal(err)
	}
	if fan.Config.ID != "cpu" || *fan.MinPwm != 30 || fan.StartPwm != nil || *fan.Pwm != 128 || *fan.TargetPwm != 120 ||
		fan.Rpm != nil || fan.RpmMovingAvg != nil {
		t.Errorf("unexpected fan: %+v", fan)
	}
	if *fan.CurvePwm() != 120 {
		t.Errorf("expected the target PWM on the axis of the RPM curve, got %d", *fan.CurvePwm())
	}
}

// Daemons before fan2go 1.0 had no targetPwm, and cmd and file fans named their RPM moving average "movingAvg".
func TestFanFromRestOfAnOlderDaemon(t *testing.T) {
	var fan Fan
	if err := json.Unmarshal([]byte(`{"config": {"id": "cmd"}, "movingAvg": 3, "rpm": 500, "pwm": 50, "rpmMovingAvg": 0}`), &fan); err != nil {
		t.Fatal(err)
	}
	if *fan.Rpm != 500 || *fan.Pwm != 50 || fan.TargetPwm != nil || *fan.RpmMovingAvg != 3 {
		t.Errorf("unexpected fan: %+v", fan)
	}
	if *fan.CurvePwm() != 50 {
		t.Errorf("expected the raw PWM on the axis of the RPM curve without a target, got %v", fan.CurvePwm())
	}
}

func TestNormalizeControllerState(t *testing.T) {
	for state, expected := range map[string]string{
		"running":                  "running",
		"waitingForSensors":        "waitingForSensors",
		"waiting_for_sensors":      "waitingForSensors",
		"stopped_pwm_write_failed": "stoppedPwmWriteFailed",
		"":                         "",
	} {
		if actual := NormalizeControllerState(state); actual != expected {
			t.Errorf("NormalizeControllerState(%q) = %q, expected %q", state, actual, expected)
		}
	}
}

// A fan without measured RPM curve but with simulatedMaxRpm gets a straight line from PWM 0 to 255, and its RPM is
// estimated from the PWM value.
func TestFanSimulatedRpm(t *testing.T) {
	fan := &Fan{Config: FanConfig{SimulatedMaxRpm: 1500}, FanValues: apiv1.FanValues{Pwm: intPtr(128)}}

	data, simulated := fan.RpmCurve()
	if !simulated || len(data) != 2 || data[0] != 0 || data[255] != 1500 {
		t.Fatalf("expected a simulated line from 0 to 1500 RPM, got %v (simulated %v)", data, simulated)
	}
	// 128/255 * 1500, rounded
	if rpm := fan.EstimatedRpm(); rpm == nil || *rpm != 753 {
		t.Errorf("expected the estimated RPM 753, got %v", rpm)
	}

	measured := &Fan{Config: FanConfig{SimulatedMaxRpm: 1500}, FanCurveData: map[int]float64{30: 1200}}
	if data, simulated := measured.RpmCurve(); simulated || len(data) != 1 {
		t.Errorf("expected the measured curve, got %v (simulated %v)", data, simulated)
	}
	withRpm := &Fan{Config: FanConfig{SimulatedMaxRpm: 1500}, FanValues: apiv1.FanValues{Pwm: intPtr(128), Rpm: intPtr(900)}}
	if data, simulated := withRpm.RpmCurve(); simulated || data != nil {
		t.Errorf("expected no curve for a fan with an RPM sensor, got %v (simulated %v)", data, simulated)
	}
	if rpm := withRpm.EstimatedRpm(); rpm == nil || *rpm != 900 {
		t.Errorf("expected the measured RPM 900, got %v", rpm)
	}
	neither := &Fan{FanValues: apiv1.FanValues{Pwm: intPtr(128)}}
	if data, simulated := neither.RpmCurve(); simulated || data != nil {
		t.Errorf("expected no curve, got %v (simulated %v)", data, simulated)
	}
	if rpm := neither.EstimatedRpm(); rpm != nil {
		t.Errorf("expected no RPM, got %v", *rpm)
	}
}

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
		MinPwm:       30,
		MaxPwm:       255,
		FanCurveData: map[int]float64{0: 0, 255: 1800},
		FanValues:    apiv1.FanValues{Pwm: 128, Rpm: 900},
	})
	if err != nil {
		t.Fatalf("FanFromApi: %v", err)
	}
	if fan.Config.ID != "cpu" || fan.Config.Curve != "cpu-curve" || fan.Config.HwMon == nil || *fan.Config.MinPwm != 30 {
		t.Errorf("config not decoded: %+v", fan.Config)
	}
	if fan.Pwm != 128 || fan.Rpm != 900 || fan.MaxPwm != 255 || len(fan.FanCurveData) != 2 || fan.Label != "CPU" {
		t.Errorf("unexpected fan: %+v", fan)
	}
}

func TestFromApiWithAnInvalidConfig(t *testing.T) {
	fan, err := FanFromApi("cpu", apiv1.Fan{Config: json.RawMessage(`{"curve": 1}`), FanValues: apiv1.FanValues{Rpm: 5}})
	if err == nil || fan == nil || fan.Config.ID != "cpu" || fan.Rpm != 5 {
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
		SensorValues: apiv1.SensorValues{Value: 48500, Stale: true},
	})
	if err != nil {
		t.Fatalf("SensorFromApi: %v", err)
	}
	if sensor.Config.HwMon == nil || sensor.Config.HwMon.Platform != "k10temp" || sensor.Value != 48500 || !sensor.Stale {
		t.Errorf("unexpected sensor: %+v", sensor)
	}
}

func TestRestSensorRoundTrip(t *testing.T) {
	var rest RestSensor
	if err := json.Unmarshal([]byte(`{"label": "Tdie", "configuration": {"id": "cpu-temp"}, "movingAvg": 45250.5, "lastReadingTime": "2026-01-02T03:04:05Z", "readFailures": 2}`), &rest); err != nil {
		t.Fatal(err)
	}
	sensor := rest.Sensor()
	if sensor.Config.ID != "cpu-temp" || sensor.Value != 45250.5 || sensor.ReadFailures != 2 || sensor.Label != "Tdie" ||
		!sensor.LastReadingTime.Equal(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)) {
		t.Errorf("unexpected sensor: %+v", sensor)
	}
	if back := NewRestSensor(sensor); *back != rest {
		t.Errorf("round trip: %+v != %+v", *back, rest)
	}
}

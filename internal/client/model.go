package client

import (
	"encoding/json"
	"fmt"
	"time"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
)

// FanFromApi converts a fan of the push API, decoding its config. The ID of the config is set to id if the config has
// none. On an invalid config, the fan is returned with only the ID in its config, together with the error.
func FanFromApi(id string, fan apiv1.Fan) (*Fan, error) {
	result := &Fan{
		Label:        fan.Label,
		MinPwm:       fan.MinPwm,
		StartPwm:     fan.StartPwm,
		MaxPwm:       fan.MaxPwm,
		FanCurveData: fan.FanCurveData,
		FanValues:    fan.FanValues,
	}
	err := decodeConfig("fan", id, fan.Config, &result.Config)
	if err != nil {
		result.Config = FanConfig{}
	}
	if result.Config.ID == "" {
		result.Config.ID = id
	}
	return result, err
}

// CurveFromApi converts a curve of the push API, decoding its config, see FanFromApi.
func CurveFromApi(id string, curve apiv1.Curve) (*Curve, error) {
	result := &Curve{CurveValues: curve.CurveValues}
	err := decodeConfig("curve", id, curve.Config, &result.Config)
	if err != nil {
		result.Config = CurveConfig{}
	}
	if result.Config.ID == "" {
		result.Config.ID = id
	}
	return result, err
}

// SensorFromApi converts a sensor of the push API, decoding its config, see FanFromApi.
func SensorFromApi(id string, sensor apiv1.Sensor) (*Sensor, error) {
	result := &Sensor{Label: sensor.Label, SensorValues: sensor.SensorValues}
	err := decodeConfig("sensor", id, sensor.Config, &result.Config)
	if err != nil {
		result.Config = SensorConfig{}
	}
	if result.Config.ID == "" {
		result.Config.ID = id
	}
	return result, err
}

func decodeConfig(kind string, id string, raw json.RawMessage, target any) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if err := json.Unmarshal(raw, target); err != nil {
		return fmt.Errorf("invalid config of %s %q: %w", kind, id, err)
	}
	return nil
}

// RestSensor is the JSON form of a sensor in the REST API (GET /sensor/<id>), which names some fields differently
// than the push API.
type RestSensor struct {
	Label               string       `json:"label,omitempty"`
	Config              SensorConfig `json:"configuration"`
	MovingAvg           float64      `json:"movingAvg"`
	LastReadingTime     time.Time    `json:"lastReadingTime,omitzero"`
	ConsecutiveFailures int          `json:"consecutiveFailures"`
	ReadFailures        int          `json:"readFailures"`
	Stale               bool         `json:"stale"`
}

// Sensor converts the REST form into the one the UI uses.
func (s *RestSensor) Sensor() *Sensor {
	return &Sensor{
		Label:  s.Label,
		Config: s.Config,
		SensorValues: apiv1.SensorValues{
			Value:               s.MovingAvg,
			LastReadingTime:     s.LastReadingTime,
			ConsecutiveFailures: s.ConsecutiveFailures,
			ReadFailures:        s.ReadFailures,
			Stale:               s.Stale,
		},
	}
}

// NewRestSensor converts a sensor into its REST form, e.g. for a server that simulates the REST API.
func NewRestSensor(sensor *Sensor) *RestSensor {
	return &RestSensor{
		Label:               sensor.Label,
		Config:              sensor.Config,
		MovingAvg:           sensor.Value,
		LastReadingTime:     sensor.LastReadingTime,
		ConsecutiveFailures: sensor.ConsecutiveFailures,
		ReadFailures:        sensor.ReadFailures,
		Stale:               sensor.Stale,
	}
}

package client

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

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

// CurvePwm returns the PWM value of the fan on the axis of its RPM curve: the target PWM value (before the pwmMap,
// like the keys of FanCurveData), or the raw PWM value where the daemon has no target (daemons before fan2go 1.0, a
// fan fan2go doesn't control at the moment). nil if neither is known.
func (f *Fan) CurvePwm() *int {
	if f.TargetPwm != nil {
		return f.TargetPwm
	}
	return f.Pwm
}

// SimulatesRpm tells whether the RPM of the fan is simulated: the daemon sends no RPM and the fan config has
// simulatedMaxRpm.
func (f *Fan) SimulatesRpm() bool {
	return f.Rpm == nil && f.Config.SimulatedMaxRpm > 0
}

// EstimatedRpm returns the measured RPM of the fan. Without it, it returns the RPM estimated from the PWM value and
// simulatedMaxRpm (the RPM at PWM 255), if the fan simulates its RPM (see SimulatesRpm). nil if neither is known.
func (f *Fan) EstimatedRpm() *int {
	if !f.SimulatesRpm() || f.Pwm == nil {
		return f.Rpm
	}
	estimate := int(math.Round(float64(*f.Pwm) * float64(f.Config.SimulatedMaxRpm) / 255))
	return &estimate
}

// RpmCurve returns the measured RPM curve of the fan (FanCurveData). Without it, it returns a straight line from 0 RPM
// at PWM 0 to simulatedMaxRpm at PWM 255 with simulated true, if the fan simulates its RPM. nil if neither is known.
func (f *Fan) RpmCurve() (data map[int]float64, simulated bool) {
	if len(f.FanCurveData) > 0 {
		return f.FanCurveData, false
	}
	if f.SimulatesRpm() {
		return map[int]float64{0: 0, 255: float64(f.Config.SimulatedMaxRpm)}, true
	}
	return nil, false
}

// UnmarshalJSON decodes a fan of the REST API (GET /fan/<id>). Besides the form of fan2go 1.0, it accepts the one of
// older daemons, whose cmd and file fans named their RPM moving average "movingAvg".
func (f *Fan) UnmarshalJSON(data []byte) error {
	type plain Fan
	var decoded struct {
		plain
		MovingAvg *float64 `json:"movingAvg"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*f = Fan(decoded.plain)
	if decoded.MovingAvg != nil && (f.RpmMovingAvg == nil || *f.RpmMovingAvg == 0) {
		f.RpmMovingAvg = decoded.MovingAvg
	}
	return nil
}

// UnmarshalJSON decodes a sensor of the REST API (GET /sensor/<id>). Besides the form of fan2go 1.0, it accepts the
// one of older daemons: the config as "configuration", the value as "movingAvg", and a zero lastReadingTime before
// the first reading.
func (s *Sensor) UnmarshalJSON(data []byte) error {
	type plain Sensor
	var decoded struct {
		plain
		Configuration *SensorConfig `json:"configuration"`
		MovingAvg     *float64      `json:"movingAvg"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*s = Sensor(decoded.plain)
	if decoded.Configuration != nil && s.Config.ID == "" {
		s.Config = *decoded.Configuration
	}
	if decoded.MovingAvg != nil && s.Value == nil {
		s.Value = decoded.MovingAvg
	}
	if s.LastReadingTime != nil && s.LastReadingTime.IsZero() {
		s.LastReadingTime = nil
	}
	return nil
}

// NormalizeControllerState returns a controller state in the form of fan2go 1.0: camelCase. Older daemons sent
// snake_case states (e.g. "waiting_for_sensors" instead of "waitingForSensors").
func NormalizeControllerState(state string) string {
	if !strings.Contains(state, "_") {
		return state
	}
	parts := strings.Split(state, "_")
	var result strings.Builder
	result.WriteString(parts[0])
	for _, part := range parts[1:] {
		if part == "" {
			continue
		}
		result.WriteString(strings.ToUpper(part[:1]))
		result.WriteString(part[1:])
	}
	return result.String()
}

// NormalizeControllerStates normalizes the states of the controllers in place, see NormalizeControllerState.
func NormalizeControllerStates(controllers map[string]apiv1.ControllerState) {
	for id, controller := range controllers {
		if normalized := NormalizeControllerState(controller.State); normalized != controller.State {
			controller.State = normalized
			controllers[id] = controller
		}
	}
}

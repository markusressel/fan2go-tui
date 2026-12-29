package txwidgets

import (
	"fan2go-tui/internal/client"
	"reflect"
	"testing"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
)

func TestSensorUsers(t *testing.T) {
	value := 127.5
	curves := map[string]*client.Curve{
		"pid":    {Config: client.CurveConfig{ID: "pid", PID: &client.PidCurveConfig{Sensor: "cpu"}}},
		"Linear": {Config: client.CurveConfig{ID: "Linear", Linear: &client.LinearCurveConfig{Sensor: "cpu"}}, CurveValues: apiv1.CurveValues{Value: &value}},
		"other":  {Config: client.CurveConfig{ID: "other", Linear: &client.LinearCurveConfig{Sensor: "gpu"}}},
		"sum":    {Config: client.CurveConfig{ID: "sum", Function: &client.FunctionCurveConfig{Curves: []string{"Linear"}}}},
	}

	expected := []ConfigInfoField{
		{Label: "Linear", Value: "50 % (128)"},
		{Label: "pid", Value: MissingValue},
	}
	if users := SensorUsers("cpu", curves); !reflect.DeepEqual(users, expected) {
		t.Errorf("expected %v, got %v", expected, users)
	}
}

func TestCurveUsers(t *testing.T) {
	pwm, rpm := 128, 1450
	value := 127.5
	fans := map[string]*client.Fan{
		"cpu-fan":  {Config: client.FanConfig{ID: "cpu-fan", Curve: "cpu"}, FanValues: apiv1.FanValues{Pwm: &pwm, Rpm: &rpm}},
		"case-fan": {Config: client.FanConfig{ID: "case-fan", Curve: "cpu"}},
		"sim-fan":  {Config: client.FanConfig{ID: "sim-fan", Curve: "cpu", SimulatedMaxRpm: 1500}, FanValues: apiv1.FanValues{Pwm: &pwm}},
		"gpu-fan":  {Config: client.FanConfig{ID: "gpu-fan", Curve: "gpu"}},
		"max-fan":  {Config: client.FanConfig{ID: "max-fan", Curve: "max"}},
		"avg-fan":  {Config: client.FanConfig{ID: "avg-fan", Curve: "avg"}},
	}
	function := func(id string, inputs ...string) *client.Curve {
		return &client.Curve{Config: client.CurveConfig{ID: id, Function: &client.FunctionCurveConfig{Curves: inputs}}}
	}
	curves := map[string]*client.Curve{
		"cpu": {Config: client.CurveConfig{ID: "cpu", Linear: &client.LinearCurveConfig{Sensor: "cpu"}}},
		"max": {Config: client.CurveConfig{ID: "max", Function: &client.FunctionCurveConfig{Curves: []string{"cpu", "gpu"}}}, CurveValues: apiv1.CurveValues{Value: &value}},
		"avg": function("avg", "max"),
		"sum": function("sum", "max"),
		"min": function("min", "gpu"),
	}

	expected := []ConfigInfoField{
		{Label: "case-fan", Value: "PWM " + MissingValue + ", RPM " + MissingValue},
		{Label: "cpu-fan", Value: "PWM 128, RPM 1450"},
		{Label: "sim-fan", Value: "PWM 128, RPM 753 S"},
		{Label: "max", Value: "50 % (128)", Ref: "max"},
		{Label: "├ max-fan", Value: "PWM " + MissingValue + ", RPM " + MissingValue},
		{Label: "├ avg", Value: MissingValue, Ref: "avg"},
		{Label: "│ └ avg-fan", Value: "PWM " + MissingValue + ", RPM " + MissingValue},
		{Label: "└ sum", Value: MissingValue, Ref: "sum"},
	}
	users := CurveUsers("cpu", fans, curves)
	if !reflect.DeepEqual(users, expected) {
		t.Errorf("expected %v, got %v", expected, users)
	}
	if id := UsedByID(users[6]); id != "avg-fan" {
		t.Errorf("expected the ID avg-fan, got %q", id)
	}
	if id := UsedByID(users[5]); id != "avg" {
		t.Errorf("expected the ID avg, got %q", id)
	}
}

// A cycle of function curves, which the daemon rejects, must not make the tree endless.
func TestCurveUsersCycle(t *testing.T) {
	curves := map[string]*client.Curve{
		"a": {Config: client.CurveConfig{ID: "a", Function: &client.FunctionCurveConfig{Curves: []string{"b"}}}},
		"b": {Config: client.CurveConfig{ID: "b", Function: &client.FunctionCurveConfig{Curves: []string{"a"}}}},
	}
	expected := []ConfigInfoField{{Label: "b", Value: MissingValue, Ref: "b"}}
	if users := CurveUsers("a", nil, curves); !reflect.DeepEqual(users, expected) {
		t.Errorf("expected %v, got %v", expected, users)
	}
}

func TestUsedBySections(t *testing.T) {
	if sections := UsedBySections(nil); len(sections) != 0 {
		t.Errorf("expected no section without users, got %v", sections)
	}
	users := []ConfigInfoField{{Label: "type", Value: "1"}}
	sections := UsedBySections(users)
	if len(sections) != 1 || sections[0].Title != UsedBySectionTitle || !reflect.DeepEqual(sections[0].Fields, users) {
		t.Errorf("expected one %q section with %v, got %v", UsedBySectionTitle, users, sections)
	}
}

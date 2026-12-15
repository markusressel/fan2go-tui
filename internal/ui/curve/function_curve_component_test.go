package curve

import (
	"fan2go-tui/internal/client"
	"fan2go-tui/internal/state"
	"fan2go-tui/internal/ui/theme"
	"math"
	"regexp"
	"strings"
	"testing"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
	"github.com/rivo/tview"
)

func TestFunctionWinner(t *testing.T) {
	nan := math.NaN()
	tests := []struct {
		function string
		values   []float64
		winner   int
	}{
		{client.FunctionMaximum, []float64{10, 30, 20}, 1},
		{client.FunctionMinimum, []float64{10, 30, 20}, 0},
		{client.FunctionMaximum, []float64{nan, 5, nan}, 1},
		{client.FunctionMaximum, []float64{nan, nan}, -1},
		{client.FunctionAverage, []float64{10, 30}, -1},
	}
	for _, test := range tests {
		if winner := functionWinner(test.function, test.values); winner != test.winner {
			t.Errorf("%s of %v: expected %d, got %d", test.function, test.values, test.winner, winner)
		}
	}
}

// The bars show each input with its value, the one that decides a maximum curve marked; the linear inputs get a marker
// at the temperature of their sensor.
func TestFunctionCurveComponent(t *testing.T) {
	value := func(v float64) apiv1.CurveValues { return apiv1.CurveValues{Value: &v} }
	cpuTemp := 60000.0
	store := state.NewStore()
	store.UpdateSensors(map[string]*client.Sensor{
		"cpu": {Config: client.SensorConfig{ID: "cpu"}, SensorValues: apiv1.SensorValues{Value: &cpuTemp}},
	})
	store.UpdateCurves(map[string]*client.Curve{
		"cpu_curve": {Config: client.CurveConfig{ID: "cpu_curve", Linear: &client.LinearCurveConfig{Sensor: "cpu", Steps: map[int]float64{40: 0, 80: 255}}}, CurveValues: value(127.5)},
		"gpu_curve": {Config: client.CurveConfig{ID: "gpu_curve", PID: &client.PidCurveConfig{Sensor: "gpu"}}, CurveValues: value(51)},
		"case_curve": {Config: client.CurveConfig{ID: "case_curve", Function: &client.FunctionCurveConfig{
			Type: client.FunctionMaximum, Curves: []string{"gpu_curve", "cpu_curve", "missing_curve"},
		}}, CurveValues: value(127.5)},
	})

	c := NewFunctionCurveComponent(tview.NewApplication(), store.GetCurveState("case_curve"), store)

	bars := c.Bars()
	if result := stripColorTags(bars.result); result != " → 50 %" {
		t.Errorf("expected the value of the function, got %q", result)
	}
	expected := map[string]struct {
		percent float64
		value   string
	}{
		"gpu_curve":     {20, "  20 %"},
		"cpu_curve":     {50, "  50 % ◀"},
		"missing_curve": {math.NaN(), " —"},
	}
	for id, input := range expected {
		bar := bars.inputs[id]
		if math.IsNaN(input.percent) != (bar.bar == nil) || (bar.bar != nil && bar.bar.Percent != input.percent) {
			t.Errorf("%s: expected a bar to %v %%, got %v", id, input.percent, bar.bar)
		}
		if value := stripColorTags(bar.value); value != input.value {
			t.Errorf("%s: expected %q, got %q", id, input.value, value)
		}
	}

	// The info pane shows the bars after the function and the inputs, which still open their curve.
	var opened string
	info := NewCurveInfoComponent(tview.NewApplication(), nil, nil, func(curveID string) { opened = curveID }, nil)
	info.SetFunctionBars(bars)
	info.SetCurve(store.GetCurveState("case_curve").Curve)
	textView := info.configComponent.GetPrimitive().(*tview.TextView)
	text := textView.GetText(true)
	for _, line := range []string{"Function maximum         → 50 %", "         - cpu_curve      50 % ◀"} {
		if !strings.Contains(text, line) {
			t.Errorf("expected %q in the info pane, got\n%s", line, text)
		}
	}
	textView.Highlight("field-1")
	if opened != "cpu_curve" {
		t.Errorf("expected cpu_curve to be opened, got %q", opened)
	}

	if current := c.currentText.GetText(true); current != "cpu_curve 60.0 °C → 50 %" {
		t.Errorf("expected the input that decides the value above the graph, got %q", current)
	}

	if point := c.inputPoint(1); point.X != 60 || point.Y != 50 {
		t.Errorf("expected the marker of cpu_curve at 60 °C and 50 %%, got %v", point)
	}
	if point := c.inputPoint(0); !math.IsNaN(point.X) {
		t.Errorf("expected no marker for the PID input, got %v", point)
	}
	if c.minX != 35 || c.maxX != 85 {
		t.Errorf("expected the range of cpu_curve, 35 to 85 °C, got %v to %v", c.minX, c.maxX)
	}
}

func stripColorTags(text string) string {
	return regexp.MustCompile(`\[(#[0-9a-f]{6}|-)(:(#[0-9a-f]{6}|-))?\]`).ReplaceAllString(text, "")
}

func TestLinearCurveAtMin(t *testing.T) {
	steps := &client.LinearCurveConfig{Steps: map[int]float64{50: 77, 60: 99, 70: 255}}
	minMax := &client.LinearCurveConfig{Min: 40, Max: 80}
	tests := []struct {
		config *client.LinearCurveConfig
		value  float64
		atMin  bool
	}{
		{steps, 77, true},
		{steps, 78, false},
		{minMax, 0, true},
		{minMax, 1, false},
	}
	for _, test := range tests {
		if atMin := linearCurveAtMin(test.config, test.value); atMin != test.atMin {
			t.Errorf("%v at %v: expected %v, got %v", test.config, test.value, test.atMin, atMin)
		}
	}
}

// An input at its lowest step is gray on the graph and in its bar, the others keep their color.
func TestFunctionCurveComponentInputAtMin(t *testing.T) {
	value := func(v float64) apiv1.CurveValues { return apiv1.CurveValues{Value: &v} }
	steps := map[int]float64{50: 77, 70: 255}
	store := state.NewStore()
	store.UpdateCurves(map[string]*client.Curve{
		"idle_curve": {Config: client.CurveConfig{ID: "idle_curve", Linear: &client.LinearCurveConfig{Sensor: "a", Steps: steps}}, CurveValues: value(77)},
		"busy_curve": {Config: client.CurveConfig{ID: "busy_curve", Linear: &client.LinearCurveConfig{Sensor: "b", Steps: steps}}, CurveValues: value(100)},
		"case_curve": {Config: client.CurveConfig{ID: "case_curve", Function: &client.FunctionCurveConfig{
			Type: client.FunctionMaximum, Curves: []string{"idle_curve", "busy_curve"},
		}}, CurveValues: value(100)},
	})

	c := NewFunctionCurveComponent(tview.NewApplication(), store.GetCurveState("case_curve"), store)

	if color := c.inputs[0].color; color != theme.Colors.Graph.CurveInputAtMin {
		t.Errorf("expected idle_curve gray, got %v", color)
	}
	if color := c.inputs[1].color; color != theme.Colors.Graph.CurveInputs[1] {
		t.Errorf("expected busy_curve in its color, got %v", color)
	}
	if bar := c.Bars().inputs["idle_curve"].bar; bar == nil || bar.Color != theme.Colors.Graph.CurveInputAtMin {
		t.Errorf("expected the bar of idle_curve gray, got %v", bar)
	}
}

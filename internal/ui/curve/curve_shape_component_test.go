package curve

import (
	"context"
	"fan2go-tui/internal/client"
	"fan2go-tui/internal/demo"
	"fan2go-tui/internal/state"
	"fan2go-tui/internal/testutil"
	"fan2go-tui/internal/ui/graph"
	"fan2go-tui/internal/ui/theme"
	"fmt"
	"maps"
	"math"
	"strings"
	"testing"
	"time"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// The points of a linear curve are its steps, or 0 at min and 255 at max without steps, extended by a margin at the
// first and last value. The graph interpolates linearly between them, like fan2go.
func TestLinearCurvePoints(t *testing.T) {
	tests := []struct {
		name       string
		config     client.LinearCurveConfig
		points     map[int]float64
		minX, maxX float64
		// values are the expected values of the graph at temperatures
		values map[float64]float64
	}{
		{
			name:   "steps",
			config: client.LinearCurveConfig{Steps: map[int]float64{40: 0, 50: 75, 65: 155, 80: 255}},
			points: map[int]float64{35: 0, 40: 0, 50: 75, 65: 155, 80: 255, 85: 255},
			minX:   35, maxX: 85,
			values: map[float64]float64{35: 0, 40: 0, 45: 37.5, 50: 75, 72.5: 205, 85: 255},
		},
		{
			name:   "min and max",
			config: client.LinearCurveConfig{Min: 40, Max: 80},
			points: map[int]float64{35: 0, 40: 0, 80: 255, 85: 255},
			minX:   35, maxX: 85,
			values: map[float64]float64{38: 0, 60: 127.5, 82: 255},
		},
		{
			name:   "wide steps have a margin of a tenth",
			config: client.LinearCurveConfig{Steps: map[int]float64{20: 50, 120: 250}},
			points: map[int]float64{10: 50, 20: 50, 120: 250, 130: 250},
			minX:   10, maxX: 130,
			values: map[float64]float64{15: 50, 70: 150, 125: 250},
		},
		{
			name:   "one step",
			config: client.LinearCurveConfig{Steps: map[int]float64{50: 100}},
			points: map[int]float64{45: 100, 50: 100, 55: 100},
			minX:   45, maxX: 55,
			values: map[float64]float64{47: 100, 53: 100},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			points, minX, maxX := linearCurvePoints(&test.config)
			if !maps.Equal(points, test.points) || minX != test.minX || maxX != test.maxX {
				t.Fatalf("expected %v in [%v, %v], got %v in [%v, %v]", test.points, test.minX, test.maxX, points, minX, maxX)
			}
			provider := graph.NewDiscreteIntSeriesValueProvider(points)
			for temperature, expected := range test.values {
				if value := provider.F(temperature); math.Abs(value-expected) > 1e-9 {
					t.Errorf("at %v °C: expected %v, got %v", temperature, expected, value)
				}
			}
		})
	}
}

// The curves page shows the shape of the linear curves of the simulated daemon, with their current temperature and
// value, and not of the other curves. The selection stays across refreshes.
func TestCurvesPage_ShowsShapeOfLinearCurves(t *testing.T) {
	sim := demo.NewSimulator()
	server := demo.NewServer("127.0.0.1", 0, sim)
	if err := server.Start(); err != nil {
		t.Fatalf("failed to start demo server: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
	})
	store := state.NewStore()
	poller := state.NewPoller(client.NewApiClient("127.0.0.1", server.Port()), store, func(error) {})
	poller.FetchAndUpdate()

	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatalf("failed to init screen: %v", err)
	}
	screen.SetSize(160, 50)
	app := tview.NewApplication()
	app.SetScreen(screen)
	curvesPage := NewCurvesPage(app, store, nil, nil)
	app.SetRoot(curvesPage.GetLayout(), true)
	testutil.RunApplication(t, app)

	testutil.OnUiThread(t, app, func() {
		_ = curvesPage.Refresh()
		if !curvesPage.SelectCurveByID("cpu-linear-curve") {
			t.Fatalf("expected cpu-linear-curve")
		}
	})

	testutil.OnUiThread(t, app, func() {
		for id, linear := range map[string]bool{
			"cpu-linear-curve":    true,
			"gpu-stepped-curve":   true,
			"case-function-curve": false,
			"exhaust-pid-curve":   false,
		} {
			item := curvesPage.curveListItemComponents[id]
			if hasShape := item.curveShapeComponent != nil; hasShape != linear {
				t.Errorf("%s: expected shape graph %v, got %v", id, linear, hasShape)
			}
		}
	})

	temperature := *store.GetSensorState("cpu-temp").Sensor.Value / 1000
	value := *store.GetCurveState("cpu-linear-curve").Curve.Value
	expected := fmt.Sprintf("%.1f °C → %.0f %%", temperature, value/255*100)
	testutil.WaitFor(t, app, "the current temperature and value of cpu-linear-curve shown", func() bool {
		return strings.Contains(screenText(screen), expected)
	})

	// cpu-linear-curve has no steps: its min and max are marked as steps.
	testutil.OnUiThread(t, app, func() {
		text := screenText(screen)
		if !strings.Contains(text, "40°/0%") && !strings.Contains(text, "80°/100%") {
			t.Errorf("expected a label of a step:\n%s", text)
		}
		if dots := stepDots(screen); dots != 2 {
			t.Errorf("expected 2 dots of steps, got %d:\n%s", dots, text)
		}
	})

	var index int
	testutil.OnUiThread(t, app, func() { index = curvesPage.GetSelectedIndex() })
	for range 3 {
		sim.Tick(0.25)
		poller.FetchAndUpdate()
		testutil.OnUiThread(t, app, func() { _ = curvesPage.Refresh() })
	}
	testutil.OnUiThread(t, app, func() {
		if selected := curvesPage.GetSelectedItem().CurveState.Curve.Config.ID; selected != "cpu-linear-curve" {
			t.Errorf("expected cpu-linear-curve still selected, got %s", selected)
		}
		if curvesPage.GetSelectedIndex() != index {
			t.Errorf("expected the selected index %d, got %d", index, curvesPage.GetSelectedIndex())
		}
	})
}

// screenText returns the text on screen, row by row.
func screenText(screen tcell.SimulationScreen) string {
	cells, width, _ := screen.GetContents()
	var text strings.Builder
	for i, cell := range cells {
		if len(cell.Runes) > 0 {
			text.WriteRune(cell.Runes[0])
		} else {
			text.WriteRune(' ')
		}
		if (i+1)%width == 0 {
			text.WriteRune('\n')
		}
	}
	return text.String()
}

// stepDots returns the number of dots of steps on screen.
func stepDots(screen tcell.SimulationScreen) int {
	cells, _, _ := screen.GetContents()
	dots := 0
	for _, cell := range cells {
		if foreground, _, _ := cell.Style.Decompose(); len(cell.Runes) > 0 && cell.Runes[0] == '●' && foreground == theme.Colors.Graph.CurveStep {
			dots++
		}
	}
	return dots
}

// Regression: the marker of the current value was not drawn when the temperature was outside the range of the graph,
// e.g. an idle CPU below the first step.
func TestCurveShapeComponent_CurrentPointStaysInRange(t *testing.T) {
	curveState := &state.CurveState{Curve: &client.Curve{
		CurveValues: apiv1.CurveValues{Value: floatPtr(0)},
		Config: client.CurveConfig{
			ID:     "cpu-curve",
			Linear: &client.LinearCurveConfig{Sensor: "cpu", Steps: map[int]float64{40: 0, 80: 255}},
		},
	}}
	_, minX, maxX := linearCurvePoints(curveState.Curve.Config.Linear)
	for _, tt := range []struct {
		temperature float64
		want        float64
	}{
		{30000, minX},
		{60000, 60},
		{95000, maxX},
	} {
		sensorState := &state.SensorState{Sensor: &client.Sensor{SensorValues: apiv1.SensorValues{Value: floatPtr(tt.temperature)}}}
		component := NewCurveShapeComponent(tview.NewApplication(), curveState, sensorState)
		if got := component.currentPoint().X; got != tt.want {
			t.Errorf("%v m°C: expected the marker at %v °C, got %v", tt.temperature, tt.want, got)
		}
	}
}

// Regression: the step dots were placed one row below the line in the middle of the graph, as they did not map
// values to rows like the line does.
func TestCurveShapeComponent_StepDotsAreOnTheLine(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(60, 24)
	app := tview.NewApplication()
	app.SetScreen(screen)
	curveState := &state.CurveState{Curve: &client.Curve{
		CurveValues: apiv1.CurveValues{Value: floatPtr(77)},
		Config: client.CurveConfig{
			ID:     "cpu-curve",
			Linear: &client.LinearCurveConfig{Sensor: "cpu", Steps: map[int]float64{70: 77, 75: 81, 80: 108, 85: 180, 88: 255}},
		},
	}}
	sensorState := &state.SensorState{Sensor: &client.Sensor{SensorValues: apiv1.SensorValues{Value: floatPtr(50000)}}}
	component := NewCurveShapeComponent(app, curveState, sensorState)
	app.SetRoot(component.GetLayout(), true)
	component.SetCurve(curveState, sensorState)
	app.ForceDraw()

	isLine := func(r rune) bool { return r >= 0x2801 && r <= 0x28FF }
	cells, width, height := screen.GetContents()
	dots := 0
	for y := 0; y < height; y++ {
		for x := 1; x < width-1; x++ {
			cell := cells[y*width+x]
			if foreground, _, _ := cell.Style.Decompose(); len(cell.Runes) == 0 || cell.Runes[0] != '●' || foreground != theme.Colors.Graph.CurveStep {
				continue
			}
			dots++
			left, right := cells[y*width+x-1].Runes, cells[y*width+x+1].Runes
			if !(len(left) > 0 && isLine(left[0])) && !(len(right) > 0 && isLine(right[0])) {
				t.Errorf("the step dot at column %d, row %d is not on the line", x, y)
			}
		}
	}
	if dots != 5 {
		t.Errorf("expected 5 step dots, got %d", dots)
	}
}

func TestCurvePercent(t *testing.T) {
	for value, want := range map[float64]float64{0: 0, 76.5: 30, 127.5: 50, 255: 100} {
		if got := curvePercent(value); got != want {
			t.Errorf("%v: expected %v %%, got %v", value, want, got)
		}
	}
}

func TestCurveShapeComponent_StepLabelsInPercent(t *testing.T) {
	component := &CurveShapeComponent{CurveState: &state.CurveState{Curve: &client.Curve{Config: client.CurveConfig{
		Linear: &client.LinearCurveConfig{Sensor: "cpu", Steps: map[int]float64{80: 76.5, 88: 255}},
	}}}}

	points := component.stepPoints()

	if len(points) != 2 || points[0].Label != "80°/30%" || points[0].Y != 30 || points[1].Label != "88°/100%" || points[1].Y != 100 {
		t.Errorf("expected the steps 80°/30%% and 88°/100%%, got %+v", points)
	}
}

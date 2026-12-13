package sensor

import (
	"fan2go-tui/internal/client"
	"fan2go-tui/internal/state"
	"math"
	"strconv"
	"strings"
	"testing"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// drawSensorGraph draws the graph of a sensor with the given value (m°C) and returns the lines of the screen.
func drawSensorGraph(t *testing.T, value float64) []string {
	t.Helper()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(80, 20)
	app := tview.NewApplication()
	app.SetScreen(screen)

	sensorState := &state.SensorState{Sensor: &client.Sensor{
		SensorValues: apiv1.SensorValues{Value: floatPtr(value)},
		Config:       client.SensorConfig{ID: "cpu-temp"},
	}}
	component := NewSensorGraphComponent(app, sensorState)
	app.SetRoot(component.GetLayout(), true)
	component.SetSensor(sensorState)
	app.ForceDraw()

	cells, width, height := screen.GetContents()
	lines := make([]string, height)
	for y := range lines {
		var line strings.Builder
		for x := 0; x < width; x++ {
			if runes := cells[y*width+x].Runes; len(runes) > 0 {
				line.WriteRune(runes[0])
			}
		}
		lines[y] = line.String()
	}
	return lines
}

// lowestYAxisLabel returns the lowest value labeled on the y axis, NaN without labels.
func lowestYAxisLabel(lines []string) float64 {
	lowest := math.NaN()
	for _, line := range lines {
		// The bottom label stands before the corner of the axes, the others before a tick.
		label, _, ok := strings.Cut(line, "┤")
		if !ok {
			label, _, ok = strings.Cut(line, "└")
		}
		if !ok {
			continue
		}
		if value, err := strconv.ParseFloat(strings.TrimSpace(label), 64); err == nil && !(value >= lowest) {
			lowest = value
		}
	}
	return lowest
}

func TestSensorGraphComponent_YAxisStartsAtMinTemp(t *testing.T) {
	if lowest := lowestYAxisLabel(drawSensorGraph(t, 45000)); lowest != sensorGraphMinTemp {
		t.Errorf("expected the lowest y-axis label at %d °C, got %v", sensorGraphMinTemp, lowest)
	}
}

// Regression: a value below sensorGraphMinTemp was hidden, without its bar and its value label.
func TestSensorGraphComponent_ShowsValueBelowMinTemp(t *testing.T) {
	lines := drawSensorGraph(t, 18000)
	if lowest := lowestYAxisLabel(lines); lowest != 15 {
		t.Errorf("expected the y axis to start at 15 °C, got %v", lowest)
	}
	if !strings.Contains(strings.Join(lines, "\n"), "18.00") {
		t.Errorf("expected the value label 18.00:\n%s", strings.Join(lines, "\n"))
	}
}

func TestSensorGraphYMin(t *testing.T) {
	nan := math.NaN()
	tests := []struct {
		name    string
		values  []float64
		current *float64
		want    float64
	}{
		{"no values", nil, nil, sensorGraphMinTemp},
		{"warm values", []float64{nan, 35, 48}, floatPtr(40000), sensorGraphMinTemp},
		{"just above the minimum", []float64{20.1}, nil, sensorGraphMinTemp},
		// the whole history counts, not only the visible part: the axis doesn't move when the cold value scrolls away
		{"cold history", []float64{nan, 18.4, 30}, floatPtr(30000), 15},
		{"small changes keep the axis", []float64{16.2, 19.9}, nil, 15},
		{"cold current value", []float64{30}, floatPtr(15500), 15},
		// the bottom must be below the coldest value, or the graph would leave it out
		{"at the minimum", []float64{20}, nil, 15},
		{"at a step", []float64{15}, nil, 10},
		{"below zero", []float64{-3}, nil, -5},
		{"NaN current value", []float64{30}, floatPtr(nan), sensorGraphMinTemp},
	}
	for _, tt := range tests {
		if got := sensorGraphYMin(tt.values, tt.current); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

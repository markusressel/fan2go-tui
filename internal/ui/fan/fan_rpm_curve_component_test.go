package fan

import (
	"fan2go-tui/internal/demo"
	"fan2go-tui/internal/state"
	"fan2go-tui/internal/ui/graph"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func screenContent(screen tcell.SimulationScreen) string {
	cells, width, height := screen.GetContents()
	var content strings.Builder
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			if runes := cells[y*width+x].Runes; len(runes) > 0 {
				content.WriteRune(runes[0])
			} else {
				content.WriteRune(' ')
			}
		}
		content.WriteRune('\n')
	}
	return content.String()
}

// Regression test: the y-axis was drawn with and without its labels in turns on every update at some widths,
// because the points of the curve were only shown if a column of the plot matched them exactly, which changed
// the scale of the y-axis, the width of its labels and so the columns of the plot.
func TestFanRpmCurveComponent_LayoutIsStableAtAllWidths(t *testing.T) {
	fan := &state.FanState{Fan: demo.NewSimulator().GetFans()["gpu-fan"]}

	for width := 40; width <= 220; width++ {
		screen := tcell.NewSimulationScreen("UTF-8")
		if err := screen.Init(); err != nil {
			t.Fatal(err)
		}
		app := tview.NewApplication()
		app.SetScreen(screen)
		screen.SetSize(width, 22)
		component := NewFanRpmCurveComponent(app, fan)
		app.SetRoot(component.GetLayout(), true)

		// several draws per update, like the application does
		component.SetFan(fan)
		app.ForceDraw()
		first := screenContent(screen)
		for i := 0; i < 3; i++ {
			component.SetFan(fan)
			app.ForceDraw()
			app.ForceDraw()
			if content := screenContent(screen); content != first {
				t.Fatalf("width %d: the graph changed without a change of the data:\n%s\n%s", width, first, content)
			}
		}
		// the scale of the y-axis goes up to the highest point of the curve (2600 rpm)
		if highest := highestYAxisLabel(first); highest < 2000 {
			t.Fatalf("width %d: expected the y-axis to go up to the curve, got %d:\n%s", width, highest, first)
		}
		screen.Fini()
	}
}

// highestYAxisLabel returns the highest value labeled on the y-axis.
func highestYAxisLabel(content string) int {
	highest := -1
	for _, line := range strings.Split(content, "\n") {
		label, _, found := strings.Cut(line, "┤")
		if !found {
			continue
		}
		if value, err := strconv.Atoi(strings.TrimSpace(label)); err == nil {
			highest = max(highest, value)
		}
	}
	return highest
}

// The trail comes from the samples in the store (filled by the history of the daemon right after connecting), not
// from the refreshes of the component: the (PWM, RPM) means of the last 200 buckets of 500ms, without gaps. The PWM
// values are those on the axis of the RPM curve (target values, see client.Fan.CurvePwm).
func TestFanRpmCurveComponent_TrailFromSamples(t *testing.T) {
	start := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	var pwm, rpm state.Samples
	// 150s of control cycles of 250ms, with a pause of a minute in the middle
	for i := range 600 {
		if i >= 200 && i < 440 {
			continue
		}
		at := start.Add(time.Duration(i) * 250 * time.Millisecond)
		pwm.Times = append(pwm.Times, at)
		pwm.Values = append(pwm.Values, float64(i))
		rpm.Times = append(rpm.Times, at)
		rpm.Values = append(rpm.Values, float64(10*i))
	}
	fanState := &state.FanState{Fan: demo.NewSimulator().GetFans()["gpu-fan"], CurvePwm: pwm, Rpm: rpm}

	component := NewFanRpmCurveComponent(tview.NewApplication(), fanState)
	points := component.getHistory()
	// the last 100s: 40s of cycles before the pause ends (80 buckets), the pause itself is left out
	if len(points) != 80 {
		t.Fatalf("expected 80 points, got %d: %v", len(points), points)
	}
	first, last := points[0], points[len(points)-1]
	if fmt.Sprint(first) != fmt.Sprint(graph.XY{X: 440.5, Y: 4405}) || fmt.Sprint(last) != fmt.Sprint(graph.XY{X: 598.5, Y: 5985}) {
		t.Errorf("unexpected trail from %v to %v", first, last)
	}

	// refreshes without new samples don't change the trail
	component.SetFan(fanState)
	component.SetFan(fanState)
	if again := component.getHistory(); len(again) != len(points) {
		t.Errorf("expected the same trail after refreshing, got %d points", len(again))
	}
}

// The graph of a simulated curve says so in its top left corner, a measured one doesn't.
func TestFanRpmCurveComponent_SimulatedLabel(t *testing.T) {
	fans := demo.NewSimulator().GetFans()
	tests := map[string]bool{"case-intake": true, "gpu-fan": false}
	for id, expected := range tests {
		t.Run(id, func(t *testing.T) {
			screen := tcell.NewSimulationScreen("UTF-8")
			if err := screen.Init(); err != nil {
				t.Fatal(err)
			}
			defer screen.Fini()
			app := tview.NewApplication()
			app.SetScreen(screen)
			screen.SetSize(100, 22)
			component := NewFanRpmCurveComponent(app, &state.FanState{Fan: fans[id]})
			app.SetRoot(component.GetLayout(), true)
			component.SetFan(&state.FanState{Fan: fans[id]})
			app.ForceDraw()

			content := screenContent(screen)
			if strings.Contains(content, "Simulated") != expected {
				t.Errorf("expected the label %v:\n%s", expected, content)
			}
		})
	}
}

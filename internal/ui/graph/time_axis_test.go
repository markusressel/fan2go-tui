package graph

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/navidys/tvxwidgets"
)

func TestFormatTimeOffset(t *testing.T) {
	tests := []struct {
		offset time.Duration
		want   string
	}{
		{0, "now"},
		{500 * time.Millisecond, "-500ms"},
		{time.Second, "-1s"},
		{10 * time.Second, "-10s"},
		{time.Minute, "-1m"},
		{90 * time.Second, "-1m30s"},
		{5 * time.Minute, "-5m"},
		{time.Hour, "-1h"},
		{80 * time.Minute, "-1h20m"},
		{-10 * time.Second, "-10s"},
		{1500 * time.Millisecond, "-2s"},
	}
	for _, test := range tests {
		if got := FormatTimeOffset(test.offset); got != test.want {
			t.Errorf("FormatTimeOffset(%v) = %q, want %q", test.offset, got, test.want)
		}
	}
}

func TestTimeAxisOffset(t *testing.T) {
	tests := []struct {
		i    int
		zoom time.Duration
		want time.Duration
	}{
		{0, 500 * time.Millisecond, 0},
		{1, 500 * time.Millisecond, 500 * time.Millisecond},
		{10, 500 * time.Millisecond, 5 * time.Second},
		{12, 5 * time.Second, time.Minute},
		{30, 30 * time.Second, 15 * time.Minute},
	}
	for _, test := range tests {
		if got := TimeAxisOffset(test.i, test.zoom); got != test.want {
			t.Errorf("TimeAxisOffset(%d, %v) = %v, want %v", test.i, test.zoom, got, test.want)
		}
	}
}

func TestTimeAxisLabelStep(t *testing.T) {
	want := map[time.Duration]int{
		200 * time.Millisecond: 10, // 2s
		500 * time.Millisecond: 10, // 5s
		time.Second:            10, // 10s
		2 * time.Second:        10, // 20s
		5 * time.Second:        12, // 1m
		10 * time.Second:       12, // 2m
		30 * time.Second:       10, // 5m
	}
	for _, zoom := range ZoomLevels {
		step := TimeAxisLabelStep(zoom)
		if step != want[zoom] {
			t.Errorf("TimeAxisLabelStep(%v) = %d, want %d", zoom, step, want[zoom])
		}
		// every label must fit into its step with the gap of tvxwidgets around it
		for i := 0; i <= 200; i += step {
			label, _ := TimeAxisLabel(i, zoom)
			if len(label)+2 > step {
				t.Errorf("label %q of zoom %v doesn't fit into %d columns", label, zoom, step)
			}
		}
	}
	if step := TimeAxisLabelStep(2 * time.Hour); step != timeAxisMinLabelSpacing {
		t.Errorf("expected a zoom coarser than the steps to label every %d columns, got %d", timeAxisMinLabelSpacing, step)
	}
}

func TestTimeAxisLabel(t *testing.T) {
	tests := []struct {
		i      int
		zoom   time.Duration
		want   string
		wantOk bool
	}{
		{0, 500 * time.Millisecond, "now", true},
		{5, 500 * time.Millisecond, "", false},
		{10, 500 * time.Millisecond, "-5s", true},
		{120, 500 * time.Millisecond, "-1m", true},
		{130, 500 * time.Millisecond, "-1m5s", true},
		{30, 2 * time.Second, "-1m", true},
		{45, 2 * time.Second, "", false},
		{40, 30 * time.Second, "-20m", true},
		{-1, 500 * time.Millisecond, "", false},
	}
	for _, test := range tests {
		got, ok := TimeAxisLabel(test.i, test.zoom)
		if got != test.want || ok != test.wantOk {
			t.Errorf("TimeAxisLabel(%d, %v) = %q, %v, want %q, %v", test.i, test.zoom, got, ok, test.want, test.wantOk)
		}
	}
}

// TestTimeAxisPlotLabelDrawn checks that tvxwidgets draws exactly the time labels, at their columns, and follows
// zoom changes: the blank labels of the columns between them must be skipped.
func TestTimeAxisPlotLabelDrawn(t *testing.T) {
	t.Cleanup(func() { SetZoomLevel(DefaultZoomLevel) })

	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatalf("init simulation screen: %v", err)
	}
	defer screen.Fini()
	screen.SetSize(80, 10)

	plot := tvxwidgets.NewPlot()
	plot.SetRect(0, 0, 80, 10)
	plot.SetXAxisLabelFunc(TimeAxisPlotLabel)

	labelRow := func() (string, int) {
		_, _, width, _ := plot.GetPlotRect()
		data := make([]float64, width)
		for i := range data {
			data[i] = math.NaN()
		}
		data[0] = 1
		plot.SetData([][]float64{data})
		screen.Clear()
		plot.Draw(screen)

		plotX, _, _, _ := plot.GetPlotRect()
		_, innerY, innerWidth, innerHeight := plot.GetInnerRect()
		var b strings.Builder
		for x := plotX; x < innerWidth; x++ {
			str, _, _ := screen.Get(x, innerY+innerHeight-1)
			b.WriteString(str)
		}
		return b.String(), plotX
	}

	for _, level := range []int{DefaultZoomLevel, len(ZoomLevels) - 1} {
		SetZoomLevel(level)
		row, _ := labelRow()
		step := TimeAxisLabelStep(Zoom())
		fields := strings.Fields(row)
		if len(fields) < 3 {
			t.Fatalf("zoom %v: expected several labels, got %q", Zoom(), row)
		}
		for n, field := range fields {
			want, _ := TimeAxisLabel(n*step, Zoom())
			if field != want {
				t.Errorf("zoom %v: label %d is %q, want %q (row %q)", Zoom(), n, field, want, row)
			}
			// the label is centered below its column (the first starts at it)
			start := strings.Index(row, " "+field+" ")
			if n == 0 {
				start = strings.Index(row, field) - 1
			}
			if center := start + 1 + len(field)/2; n > 0 && (center < n*step-1 || center > n*step+1) {
				t.Errorf("zoom %v: label %q is at column %d, want about %d", Zoom(), field, center, n*step)
			}
		}
	}
}

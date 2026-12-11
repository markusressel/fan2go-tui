package graph

import (
	"fmt"
	"strings"
	"time"
)

// timeAxisMinLabelSpacing is the least number of columns between two labels of a time axis. The widest labels
// ("-1m30s", "-1h10m") have 6 characters, tvxwidgets puts a gap of 2 around them; the rest keeps the axis readable.
const timeAxisMinLabelSpacing = 10

// timeAxisLabelSteps are the time spans between two labels of a time axis, from the finest to the coarsest. Each is
// a multiple of the zoom levels finer than it, so the labels fall on whole columns.
var timeAxisLabelSteps = []time.Duration{
	time.Second,
	2 * time.Second,
	5 * time.Second,
	10 * time.Second,
	15 * time.Second,
	20 * time.Second,
	30 * time.Second,
	time.Minute,
	2 * time.Minute,
	5 * time.Minute,
	10 * time.Minute,
	15 * time.Minute,
	30 * time.Minute,
	time.Hour,
}

// timeAxisSkipPadding is the label of the columns without a time label, see TimeAxisPlotLabel.
var timeAxisSkipPadding = strings.Repeat(" ", 4096)

// TimeAxisOffset returns how long before the newest bucket column i of a time series graph starts. The graphs are
// drawn newest first (reversed, see GraphComponentConfig.Reversed): column 0 is the newest bucket of
// state.Samples.Buckets, column i the bucket i * zoom before it.
func TimeAxisOffset(i int, zoom time.Duration) time.Duration {
	return time.Duration(i) * zoom
}

// TimeAxisLabelStep returns the number of columns between two labels of a time axis with the given zoom: the
// finest step of timeAxisLabelSteps that is a whole number of columns and at least timeAxisMinLabelSpacing of them.
func TimeAxisLabelStep(zoom time.Duration) int {
	if zoom <= 0 {
		return 0
	}
	for _, step := range timeAxisLabelSteps {
		if step%zoom == 0 && int(step/zoom) >= timeAxisMinLabelSpacing {
			return int(step / zoom)
		}
	}
	// a zoom coarser than the steps: label every timeAxisMinLabelSpacing columns
	return timeAxisMinLabelSpacing
}

// TimeAxisLabel returns the label of column i of a time axis with the given zoom, ok is false for the columns between
// two labels.
func TimeAxisLabel(i int, zoom time.Duration) (label string, ok bool) {
	step := TimeAxisLabelStep(zoom)
	if i < 0 || step <= 0 || i%step != 0 {
		return "", false
	}
	return FormatTimeOffset(TimeAxisOffset(i, zoom)), true
}

// TimeAxisPlotLabel is the x axis label function (tvxwidgets.Plot.SetXAxisLabelFunc) of the time series graphs: it
// labels the columns of TimeAxisLabel with the current Zoom, so the labels follow zoom changes on the next draw.
//
// tvxwidgets asks for a label for every column and skips each label that overlaps the one drawn before it, starting
// with column 0. An empty label would still be drawn (as its gap, with a tick on the axis), so the columns between
// two labels get a blank label wider than twice their index instead: centered below its column, it starts left of
// the first label and overlaps the label drawn before, so it is always skipped.
func TimeAxisPlotLabel(i int) string {
	if label, ok := TimeAxisLabel(i, Zoom()); ok {
		return label
	}
	width := 2*i + 2
	if width <= len(timeAxisSkipPadding) {
		return timeAxisSkipPadding[:width]
	}
	return strings.Repeat(" ", width)
}

// FormatTimeOffset formats a time span before now short and without zero units, e.g. "now", "-10s", "-1m30s",
// "-5m", "-1h20m". Spans below a second are shown in milliseconds, longer ones are rounded to seconds.
func FormatTimeOffset(offset time.Duration) string {
	if offset < 0 {
		offset = -offset
	}
	if offset == 0 {
		return "now"
	}
	if offset < time.Second {
		return fmt.Sprintf("-%dms", offset.Milliseconds())
	}
	offset = offset.Round(time.Second)
	hours := int(offset / time.Hour)
	minutes := int(offset % time.Hour / time.Minute)
	seconds := int(offset % time.Minute / time.Second)

	var b strings.Builder
	b.WriteString("-")
	if hours > 0 {
		fmt.Fprintf(&b, "%dh", hours)
	}
	if minutes > 0 {
		fmt.Fprintf(&b, "%dm", minutes)
	}
	if seconds > 0 {
		fmt.Fprintf(&b, "%ds", seconds)
	}
	return b.String()
}

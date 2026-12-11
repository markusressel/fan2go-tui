package graph

import (
	"fmt"
	"time"
)

// ZoomLevels are the time spans of one column of the time series graphs, from the finest to the coarsest. The finest
// is the default control cycle of fan2go (200ms): one sample per column. The coarsest shows the whole history the
// store keeps (state.Retention, 15 minutes) in 30 columns, so even a narrow graph shows all of it.
var ZoomLevels = []time.Duration{
	200 * time.Millisecond,
	500 * time.Millisecond,
	time.Second,
	2 * time.Second,
	5 * time.Second,
	10 * time.Second,
	30 * time.Second,
}

// DefaultZoomLevel is the index in ZoomLevels used on startup: 500ms per column, the time per column of the graphs
// with the former default update interval.
const DefaultZoomLevel = 1

// zoomLevel is the index of the current zoom in ZoomLevels. It is read and changed on the UI thread only.
var zoomLevel = DefaultZoomLevel

// Zoom returns the time span of one column of the time series graphs.
func Zoom() time.Duration {
	return ZoomLevels[zoomLevel]
}

// SetZoomLevel sets the index of the zoom in ZoomLevels, limited to the valid ones, and returns it.
func SetZoomLevel(level int) int {
	zoomLevel = min(max(level, 0), len(ZoomLevels)-1)
	return zoomLevel
}

// ZoomLevel returns the index of the current zoom in ZoomLevels.
func ZoomLevel() int {
	return zoomLevel
}

// ZoomIn shows less time in more detail (shorter columns). It returns false if the zoom is already the finest.
func ZoomIn() bool {
	previous := zoomLevel
	return SetZoomLevel(zoomLevel-1) != previous
}

// ZoomOut shows more time in less detail (longer columns). It returns false if the zoom is already the coarsest.
func ZoomOut() bool {
	previous := zoomLevel
	return SetZoomLevel(zoomLevel+1) != previous
}

// FormatZoom formats a time span of a column short, e.g. "200ms", "2s", "1m".
func FormatZoom(zoom time.Duration) string {
	switch {
	case zoom < time.Second:
		return fmt.Sprintf("%dms", zoom.Milliseconds())
	case zoom < time.Minute:
		return fmt.Sprintf("%gs", zoom.Seconds())
	default:
		return fmt.Sprintf("%gm", zoom.Minutes())
	}
}

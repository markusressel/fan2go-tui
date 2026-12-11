package graph

import (
	"testing"
	"time"
)

func TestZoom(t *testing.T) {
	t.Cleanup(func() { SetZoomLevel(DefaultZoomLevel) })

	if Zoom() != 500*time.Millisecond {
		t.Errorf("expected the default zoom of 500ms, got %v", Zoom())
	}
	for i := 1; i < len(ZoomLevels); i++ {
		if ZoomLevels[i] <= ZoomLevels[i-1] {
			t.Errorf("expected the zoom levels to grow, got %v", ZoomLevels)
		}
	}
	// the coarsest level shows the 15 minutes of history the store keeps in 30 columns
	if coarsest := ZoomLevels[len(ZoomLevels)-1]; 30*coarsest != 15*time.Minute {
		t.Errorf("unexpected coarsest zoom %v", coarsest)
	}

	if !ZoomIn() || Zoom() != 200*time.Millisecond {
		t.Errorf("expected to zoom in to 200ms, got %v", Zoom())
	}
	if ZoomIn() || Zoom() != 200*time.Millisecond {
		t.Errorf("expected no finer zoom than 200ms, got %v", Zoom())
	}
	for ZoomOut() {
	}
	if Zoom() != 30*time.Second || ZoomLevel() != len(ZoomLevels)-1 {
		t.Errorf("expected zooming out to stop at 30s, got %v", Zoom())
	}
	if SetZoomLevel(-5) != 0 || SetZoomLevel(100) != len(ZoomLevels)-1 {
		t.Errorf("expected SetZoomLevel to limit the level")
	}
}

func TestFormatZoom(t *testing.T) {
	for zoom, expected := range map[time.Duration]string{
		200 * time.Millisecond:  "200ms",
		time.Second:             "1s",
		1500 * time.Millisecond: "1.5s",
		30 * time.Second:        "30s",
		time.Minute:             "1m",
	} {
		if actual := FormatZoom(zoom); actual != expected {
			t.Errorf("FormatZoom(%v) = %q, expected %q", zoom, actual, expected)
		}
	}
}

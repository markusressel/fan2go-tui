package util

import "testing"

func TestCurvePercent(t *testing.T) {
	for value, want := range map[float64]float64{0: 0, 76.5: 30, 127.5: 50, 255: 100} {
		if got := CurvePercent(value); got != want {
			t.Errorf("%v: expected %v %%, got %v", value, want, got)
		}
	}
}

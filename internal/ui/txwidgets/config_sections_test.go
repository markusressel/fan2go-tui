package txwidgets

import (
	"fan2go-tui/internal/client"
	"testing"
)

// The steps of a linear curve show the value in percent of the range of the fans, and as in the config.
func TestCurveConfigSections_LinearStepsInPercent(t *testing.T) {
	fields, _ := curveType(client.CurveConfig{Linear: &client.LinearCurveConfig{
		Sensor: "cpu",
		Steps:  map[int]float64{80: 76.5, 50: 0, 88: 255},
	}})

	want := map[string]string{"Step 50": "0 % (0)", "Step 80": "30 % (76.5)", "Step 88": "100 % (255)"}
	found := 0
	for _, field := range fields {
		if expected, ok := want[field.Label]; ok {
			found++
			if field.Value != expected {
				t.Errorf("%s: expected %q, got %q", field.Label, expected, field.Value)
			}
		}
	}
	if found != len(want) {
		t.Errorf("expected %d steps, got %d: %+v", len(want), found, fields)
	}
}

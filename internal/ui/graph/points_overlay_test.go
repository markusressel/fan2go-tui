package graph

import (
	"slices"
	"testing"
)

// A label goes top left of its dot, else left of it, else right of it, within the plot, covering no dot and one
// column away from the labels before it; else it is left out.
func TestPlaceLabels(t *testing.T) {
	none := labelPos{x: noLabel}
	tests := []struct {
		name      string
		cells     []labelCell
		positions []labelPos
	}{
		{
			name:      "top left of the dot",
			cells:     []labelCell{{x: 10, y: 5, label: 5}},
			positions: []labelPos{{x: 5, y: 4}},
		},
		{
			name:      "left of the dot in the top row",
			cells:     []labelCell{{x: 10, y: 0, label: 5}},
			positions: []labelPos{{x: 4, y: 0}},
		},
		{
			name:      "right of the dot at the left edge",
			cells:     []labelCell{{x: 2, y: 0, label: 5}},
			positions: []labelPos{{x: 4, y: 0}},
		},
		{
			name:      "left out if it fits nowhere",
			cells:     []labelCell{{x: 10, y: 0, label: 18}},
			positions: []labelPos{none},
		},
		{
			name:      "not over another dot",
			cells:     []labelCell{{x: 10, y: 5, label: 5}, {x: 7, y: 4, label: 2}},
			positions: []labelPos{{x: 4, y: 5}, {x: 5, y: 3}},
		},
		{
			name:      "one column away from a label before",
			cells:     []labelCell{{x: 10, y: 5, label: 5}, {x: 15, y: 5, label: 5}},
			positions: []labelPos{{x: 5, y: 4}, none},
		},
		{
			name:      "rising steps each get a label",
			cells:     []labelCell{{x: 4, y: 6, label: 4}, {x: 10, y: 3, label: 4}, {x: 18, y: 0, label: 5}},
			positions: []labelPos{{x: 0, y: 5}, {x: 6, y: 2}, {x: 12, y: 0}},
		},
		{
			name:      "no label",
			cells:     []labelCell{{x: 10, y: 5, label: 0}},
			positions: []labelPos{none},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if positions := placeLabels(test.cells, 0, 20, 0); !slices.Equal(positions, test.positions) {
				t.Errorf("expected %v, got %v", test.positions, positions)
			}
		})
	}
}

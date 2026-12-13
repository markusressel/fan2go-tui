package curve

import (
	"fan2go-tui/internal/client"
	"fan2go-tui/internal/ui/graph"
	"fan2go-tui/internal/ui/theme"
	uiutil "fan2go-tui/internal/ui/util"
	"math"
	"strconv"
)

func newCurrentCurveYAxisLabelOverlay(getCurve func() *client.Curve) *graph.YAxisLabelOverlay {
	if getCurve == nil {
		getCurve = func() *client.Curve { return nil }
	}

	return graph.NewYAxisValueLabelOverlay(
		func() float64 {
			curve := getCurve()
			if curve == nil || curve.Value == nil {
				return math.NaN()
			}
			return uiutil.CurvePercent(*curve.Value)
		},
		func(v float64) string {
			return strconv.Itoa(int(math.Round(v)))
		},
	).
		WithTextColor(theme.Colors.Graph.YAxisValueLabelText).
		WithBackgroundColor(theme.Colors.Graph.YAxisValueLabelBackground)
}

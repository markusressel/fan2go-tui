package fan

import (
	"fan2go-tui/internal/client"
	"fan2go-tui/internal/ui/graph"
	"fan2go-tui/internal/ui/theme"
	"math"
	"strconv"
)

func newCurrentRpmYAxisLabelOverlay(getFan func() *client.Fan) *graph.YAxisLabelOverlay {
	if getFan == nil {
		getFan = func() *client.Fan { return nil }
	}

	return graph.NewYAxisValueLabelOverlay(
		func() float64 {
			fan := getFan()
			if fan == nil {
				return math.NaN()
			}
			return intOrNaN(fan.EstimatedRpm())
		},
		func(v float64) string {
			return strconv.Itoa(int(v))
		},
	).WithTextColor(theme.Colors.Graph.YAxisValueLabelText).
		WithBackgroundColor(theme.Colors.Graph.YAxisValueLabelBackground)
}

// intOrNaN returns the value, NaN (not drawn) if the fan doesn't have it.
func intOrNaN(value *int) float64 {
	if value == nil {
		return math.NaN()
	}
	return float64(*value)
}

// newCurrentPwmXAxisLabelOverlay labels the PWM value of the fan on the axis of its RPM curve (client.Fan.CurvePwm).
func newCurrentPwmXAxisLabelOverlay(getFan func() *client.Fan) *graph.XAxisLabelOverlay {
	if getFan == nil {
		getFan = func() *client.Fan { return nil }
	}

	return graph.XLabel(
		func() float64 {
			fan := getFan()
			if fan == nil {
				return math.NaN()
			}
			return intOrNaN(fan.CurvePwm())
		},
		func(_ graph.OverlayRenderContext) string {
			fan := getFan()
			if fan == nil || fan.CurvePwm() == nil {
				return ""
			}
			return strconv.Itoa(*fan.CurvePwm())
		},
	).WithTextColor(theme.Colors.Graph.XAxisValueLabelText).
		WithBackgroundColor(theme.Colors.Graph.XAxisValueLabelBackground)
}

package fan

import (
	"fan2go-tui/internal/client"
	"fan2go-tui/internal/state"
	"fan2go-tui/internal/ui/graph"
	"fan2go-tui/internal/ui/theme"
	"math"
	"time"

	"github.com/navidys/tvxwidgets"
	"github.com/rivo/tview"
)

const (
	fanRpmCurveMinX = 0.0
	fanRpmCurveMaxX = 255.0
	// fanRpmCurveTrailHistorySize is the number of points of the trail of recent (PWM, RPM) pairs, each the mean of
	// fanRpmCurveTrailStep of samples: the trail shows the last 100 seconds, like it did when it collected one point
	// per update at the former default update interval of 500ms.
	fanRpmCurveTrailHistorySize = 200
	fanRpmCurveTrailStep        = 500 * time.Millisecond
)

type FanRpmCurveComponent struct {
	application *tview.Application

	Fan *client.Fan
	// FanState holds the samples the trail is computed from; nil without them.
	FanState *state.FanState

	layout              *tview.Flex
	graphComponent      *graph.GraphComponent
	seriesValueProvider *graph.DiscreteIntSeriesValueProvider
}

func NewFanRpmCurveComponent(application *tview.Application, fanState *state.FanState) *FanRpmCurveComponent {
	var fan *client.Fan
	if fanState != nil {
		fan = fanState.Fan
	}

	seriesValueProvider := graph.NewDiscreteIntSeriesValueProvider(nil)
	rpmGraphLine := graph.NewGraphLineFromSeriesValueProvider("RPM", seriesValueProvider)

	c := &FanRpmCurveComponent{
		application:         application,
		Fan:                 fan,
		FanState:            fanState,
		seriesValueProvider: seriesValueProvider,
	}
	c.syncCurveData()

	graphConfig := graph.NewGraphComponentConfig().
		WithPlotColors(theme.Colors.Graph.Rpm, theme.Colors.Graph.Pwm).
		WithYAxisAutoScaleMin(false).
		WithYAxisAutoScaleMax(true).
		WithDrawXAxisLabel(true).
		WithLegendCorner(graph.LegendCornerBottomRight).
		WithYAxisLabelDataType(tvxwidgets.PlotYAxisLabelDataInt).
		WithOverlays(
			newCurrentRpmYAxisLabelOverlay(c.getFan),
			newCurrentPwmXAxisLabelOverlay(c.getFan),
			graph.VLine(
				func() float64 {
					fan := c.Fan
					if fan == nil {
						return math.NaN()
					}
					return intOrNaN(fan.CurvePwm())
				},
			).WithColor(theme.Colors.Graph.CurrentPwmLine),
			graph.Marker(
				func() graph.XY {
					fan := c.Fan
					if fan == nil {
						return graph.XY{X: math.NaN(), Y: math.NaN()}
					}
					return graph.XY{X: intOrNaN(fan.CurvePwm()), Y: intOrNaN(fan.EstimatedRpm())}
				},
			).WithColor(theme.Colors.Graph.CurrentRpmMarker),
			graph.Trail(c.getHistory).
				WithColor(theme.Colors.Graph.CurrentPwmLine).
				WithMaxPoints(fanRpmCurveTrailHistorySize),
			graph.Text(func() string {
				if fan := c.Fan; fan != nil {
					if _, simulated := fan.RpmCurve(); simulated {
						return "Simulated"
					}
				}
				return ""
			}),
		)

	graphComponent := graph.NewGraphComponent(
		application,
		graphConfig,
	)

	graphComponent.AddSeries(rpmGraphLine, graph.WithLegend(graph.NewGraphSeriesLegend("RPM / PWM")))
	graphComponent.SetXRange(fanRpmCurveMinX, fanRpmCurveMaxX)
	graphComponent.ZoomToRangeX(fanRpmCurveMinX, fanRpmCurveMaxX)
	c.graphComponent = graphComponent

	c.layout = c.createLayout()
	c.layout.AddItem(graphComponent.GetLayout(), 0, 1, false)

	return c
}

func (c *FanRpmCurveComponent) createLayout() *tview.Flex {
	layout := tview.NewFlex().SetDirection(tview.FlexRow)
	layout.SetBorder(false)
	return layout
}

func (c *FanRpmCurveComponent) getFan() *client.Fan {
	if c == nil {
		return nil
	}
	return c.Fan
}

// getHistory returns the trail, oldest first: the (PWM, RPM) pairs of the last fanRpmCurveTrailHistorySize buckets
// of fanRpmCurveTrailStep, from the samples in the store. So the trail doesn't depend on how often the UI refreshes,
// and it is complete right after connecting to a daemon that sends its history.
func (c *FanRpmCurveComponent) getHistory() []graph.XY {
	if c == nil || c.FanState == nil {
		return nil
	}
	return trailPoints(c.FanState.CurvePwm, c.FanState.Rpm, fanRpmCurveTrailStep, fanRpmCurveTrailHistorySize)
}

// trailPoints returns the (PWM, RPM) pairs of the last n buckets of step, oldest first, without gaps. PWM and RPM of a
// fan have the same times, so their buckets line up.
func trailPoints(pwm, rpm state.Samples, step time.Duration, n int) []graph.XY {
	pwmBuckets := pwm.Buckets(step, n)
	rpmBuckets := rpm.Buckets(step, n)
	points := make([]graph.XY, 0, n)
	for i := range pwmBuckets {
		if math.IsNaN(pwmBuckets[i]) || math.IsNaN(rpmBuckets[i]) {
			continue
		}
		points = append(points, graph.XY{X: pwmBuckets[i], Y: rpmBuckets[i]})
	}
	return points
}

func (c *FanRpmCurveComponent) refresh() {
	c.syncCurveData()

	fan := c.Fan
	if fan == nil {
		return
	}
	if c.graphComponent == nil {
		return
	}

	c.graphComponent.Refresh()
}

func (c *FanRpmCurveComponent) syncCurveData() {
	if c == nil || c.seriesValueProvider == nil {
		return
	}

	var curveData map[int]float64
	if c.Fan != nil {
		curveData, _ = c.Fan.RpmCurve()
	}
	c.seriesValueProvider.SetValues(curveData)
}

func (c *FanRpmCurveComponent) GetLayout() *tview.Flex {
	return c.layout
}

func (c *FanRpmCurveComponent) SetFan(fanState *state.FanState) {
	if c == nil {
		return
	}
	c.FanState = fanState
	c.Fan = nil
	if fanState != nil {
		c.Fan = fanState.Fan
	}
	c.refresh()
}

func (c *FanRpmCurveComponent) SetTitle(label string) {
	c.graphComponent.SetTitle(label)
}

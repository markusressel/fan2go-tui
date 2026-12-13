package curve

import (
	"fan2go-tui/internal/client"
	"fan2go-tui/internal/state"
	"fan2go-tui/internal/ui/graph"
	"fan2go-tui/internal/ui/theme"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"

	"github.com/navidys/tvxwidgets"
	"github.com/rivo/tview"
)

// curvePercent returns a curve value (0..255) in percent. fan2go maps 255 to the maxPwm of each fan that uses the curve
// (and values from 1 to minPwm), so a curve value isn't a PWM value. A percentage of the range of the fans is right for
// every fan, whatever its minPwm, maxPwm and pwmMap.
func curvePercent(value float64) float64 {
	return value / 255 * 100
}

// curveShapeMinMargin is the smallest margin in °C left and right of the steps, so the graph shows that the value
// stays at the first and last step outside them.
const curveShapeMinMargin = 5

// CurveShapeComponent shows the value of a linear curve over the temperature of its sensor, with a marker at the
// current temperature and value.
type CurveShapeComponent struct {
	application *tview.Application

	CurveState  *state.CurveState
	SensorState *state.SensorState

	layout *tview.Flex
	// currentText shows the current temperature and value above the graph, not in its legend, which would cover the
	// steps at the bottom or top of a narrow graph.
	currentText         *tview.TextView
	graphComponent      *graph.GraphComponent
	seriesValueProvider *graph.DiscreteIntSeriesValueProvider
	// minX and maxX are the range of temperatures of the graph, see linearCurvePoints.
	minX, maxX float64
}

func NewCurveShapeComponent(application *tview.Application, curveState *state.CurveState, sensorState *state.SensorState) *CurveShapeComponent {
	c := &CurveShapeComponent{
		application:         application,
		CurveState:          curveState,
		SensorState:         sensorState,
		seriesValueProvider: graph.NewDiscreteIntSeriesValueProvider(nil),
	}

	graphConfig := graph.NewGraphComponentConfig().
		WithPlotColors(theme.Colors.Graph.Curve).
		WithYAxisAutoScaleMin(false).
		WithYAxisAutoScaleMax(false).
		WithDrawXAxisLabel(true).
		WithLegendCorner(graph.LegendCornerBottomRight).
		WithYAxisLabelDataType(tvxwidgets.PlotYAxisLabelDataInt).
		WithOverlays(
			// The steps come first, so the current value is drawn on top of them.
			graph.Points(c.stepPoints).WithColor(theme.Colors.Graph.CurveStep),
			graph.NewYAxisValueLabelOverlay(c.currentPercent, func(v float64) string {
				return strconv.Itoa(int(math.Round(v)))
			}).
				WithTextColor(theme.Colors.Graph.YAxisValueLabelText).
				WithBackgroundColor(theme.Colors.Graph.YAxisValueLabelBackground),
			graph.Marker(c.currentPoint).WithColor(theme.Colors.Graph.CurrentCurveMarker),
		)

	graphComponent := graph.NewGraphComponent(
		application,
		graphConfig,
	)

	line := graph.NewGraphLineFromSeriesValueProvider("Curve", c.seriesValueProvider)
	graphComponent.AddSeries(line, graph.WithLegend(graph.NewGraphSeriesLegend("Value").WithUnit("%")))
	graphComponent.SetYRange(0, 100)
	c.graphComponent = graphComponent

	c.currentText = tview.NewTextView().SetTextColor(theme.Colors.Graph.CurrentCurveMarker)
	c.layout = c.createLayout()
	c.layout.AddItem(c.currentText, 1, 0, false)
	c.layout.AddItem(graphComponent.GetLayout(), 0, 1, false)

	c.refresh()

	return c
}

func (c *CurveShapeComponent) createLayout() *tview.Flex {
	layout := tview.NewFlex().SetDirection(tview.FlexRow)
	layout.SetBorder(false)
	return layout
}

func (c *CurveShapeComponent) getCurve() *client.Curve {
	return c.CurveState.Curve
}

// current returns the temperature of the sensor in °C and the value of the curve, NaN if not known.
func (c *CurveShapeComponent) current() (temperature float64, value float64) {
	temperature, value = math.NaN(), math.NaN()
	if c.SensorState != nil && c.SensorState.Sensor.Value != nil {
		temperature = *c.SensorState.Sensor.Value / 1000
	}
	if curveValue := c.CurveState.Curve.Value; curveValue != nil {
		value = *curveValue
	}
	return temperature, value
}

func (c *CurveShapeComponent) currentPoint() graph.XY {
	temperature, value := c.current()
	// currentPoint keeps the marker inside the graph: outside the range the value stays at the first or last step,
	// so the clamped point is still on the line.
	return graph.XY{X: math.Min(math.Max(temperature, c.minX), c.maxX), Y: curvePercent(value)}
}

// currentPercent returns the current value of the curve in percent, NaN if not known.
func (c *CurveShapeComponent) currentPercent() float64 {
	_, value := c.current()
	return curvePercent(value)
}

// getCurrentText returns the current temperature and the value in percent, see curvePercent.
func (c *CurveShapeComponent) getCurrentText() string {
	temperature, value := c.current()
	if math.IsNaN(temperature) || math.IsNaN(value) {
		return ""
	}
	return fmt.Sprintf("%.1f °C → %.0f %%", temperature, curvePercent(value))
}

// linearCurveSteps returns the steps of a linear curve, or without steps the min and max temperature at 0 and 255 like
// fan2go does.
func linearCurveSteps(config *client.LinearCurveConfig) map[int]float64 {
	if len(config.Steps) > 0 {
		return config.Steps
	}
	return map[int]float64{config.Min: 0, config.Max: 255}
}

// stepPoints returns the steps of the curve in percent, labeled "temperature°/percent%", sorted by temperature so the
// labels are placed the same way on every draw.
func (c *CurveShapeComponent) stepPoints() []graph.LabeledXY {
	steps := linearCurveSteps(c.CurveState.Curve.Config.Linear)
	temperatures := slices.Sorted(maps.Keys(steps))
	points := make([]graph.LabeledXY, 0, len(temperatures))
	for _, temperature := range temperatures {
		percent := curvePercent(steps[temperature])
		points = append(points, graph.LabeledXY{
			XY:    graph.XY{X: float64(temperature), Y: percent},
			Label: fmt.Sprintf("%d°/%.0f%%", temperature, percent),
		})
	}
	return points
}

// linearCurvePoints returns the points of the graph of a linear curve and its range of temperatures: its steps (see
// linearCurveSteps), extended by a margin at the first and last value, which fan2go uses outside them.
func linearCurvePoints(config *client.LinearCurveConfig) (points map[int]float64, minX float64, maxX float64) {
	points = maps.Clone(linearCurveSteps(config))

	first, last := math.MaxInt, math.MinInt
	for temperature := range points {
		first = min(first, temperature)
		last = max(last, temperature)
	}
	margin := max(curveShapeMinMargin, (last-first)/10)
	points[first-margin] = points[first]
	points[last+margin] = points[last]

	return points, float64(first - margin), float64(last + margin)
}

func (c *CurveShapeComponent) refresh() {
	points, minX, maxX := linearCurvePoints(c.CurveState.Curve.Config.Linear)
	c.minX, c.maxX = minX, maxX
	percents := make(map[int]float64, len(points))
	for temperature, value := range points {
		percents[temperature] = curvePercent(value)
	}
	c.seriesValueProvider.SetValues(percents)
	c.graphComponent.SetXRange(minX, maxX)
	c.graphComponent.ZoomToRangeX(minX, maxX)
	c.graphComponent.Refresh()
	c.currentText.SetText(c.getCurrentText())
}

func (c *CurveShapeComponent) GetLayout() *tview.Flex {
	return c.layout
}

// SetCurve sets the curve, which must have a linear config, and the state of its sensor, nil if not known.
func (c *CurveShapeComponent) SetCurve(curveState *state.CurveState, sensorState *state.SensorState) {
	c.CurveState = curveState
	c.SensorState = sensorState
	c.refresh()
}

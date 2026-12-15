package curve

import (
	"fan2go-tui/internal/client"
	"fan2go-tui/internal/state"
	"fan2go-tui/internal/ui/graph"
	"fan2go-tui/internal/ui/theme"
	"fan2go-tui/internal/ui/txwidgets"
	uiutil "fan2go-tui/internal/ui/util"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/gdamore/tcell/v2"
	"github.com/navidys/tvxwidgets"
	"github.com/rivo/tview"
)

// functionInput is an input curve of a function curve.
type functionInput struct {
	// curveState is nil if the store has no curve with the ID.
	curveState *state.CurveState
	// sensorState is the state of the sensor of a linear input, nil otherwise or if not known.
	sensorState *state.SensorState
	// shape is the line of a linear input on the shapes graph, empty otherwise.
	shape *graph.DiscreteIntSeriesValueProvider
	// marker marks the current temperature and value of a linear input on the shapes graph.
	marker *graph.MarkerOverlay
	// value is the value of the input, NaN if not known.
	value float64
	// color is the color of the input: gray while it is linear and at its lowest step, so it asks for no more than the
	// minimum.
	color tcell.Color
}

// functionBars are what the info pane of a function curve shows of its value and its inputs, see
// FunctionCurveComponent.Bars.
type functionBars struct {
	// result is the value of the function curve, as text with color tags shown after the function.
	result string
	// inputs are the bars of the inputs by ID.
	inputs map[string]functionInputBar
}

// functionInputBar shows an input in the info pane of a function curve: its ID as a bar in the color of its line on
// the graph, nil if its value is not known, and after it its value as text with color tags.
type functionInputBar struct {
	bar   *txwidgets.ConfigInfoBar
	value string
}

// FunctionCurveComponent shows the shapes of the linear inputs of a function curve over the temperature of their
// sensors, each with a marker at its current temperature and value, and makes the bars of the inputs (see Bars): the
// current value of each, the one that decides the value of a maximum or minimum curve marked. The inputs are fixed,
// see InputIDs.
type FunctionCurveComponent struct {
	application *tview.Application

	CurveState *state.CurveState
	// store holds the states of the inputs and their sensors.
	store *state.Store

	// InputIDs are the IDs of the inputs the component was made for; the overlays of the graph are made for them.
	InputIDs []string
	inputs   []functionInput

	bars functionBars

	layout *tview.Flex
	// currentText shows the input that decides the value above the graph, like the current text of
	// CurveShapeComponent.
	currentText    *tview.TextView
	graphComponent *graph.GraphComponent
	// minX and maxX are the range of temperatures of the graph: that of all linear inputs.
	minX, maxX float64
}

func NewFunctionCurveComponent(application *tview.Application, curveState *state.CurveState, store *state.Store) *FunctionCurveComponent {
	inputIDs := slices.Clone(curveState.Curve.Config.Function.Curves)
	c := &FunctionCurveComponent{
		application: application,
		CurveState:  curveState,
		store:       store,
		InputIDs:    inputIDs,
		inputs:      make([]functionInput, len(inputIDs)),
	}

	markers := make([]graph.GraphComponentOverlay, len(inputIDs))
	for i := range inputIDs {
		c.inputs[i].marker = graph.Marker(func() graph.XY { return c.inputPoint(i) })
		markers[i] = c.inputs[i].marker
	}
	graphConfig := graph.NewGraphComponentConfig().
		WithYAxisAutoScaleMin(false).
		WithYAxisAutoScaleMax(false).
		WithDrawXAxisLabel(true).
		WithYAxisLabelDataType(tvxwidgets.PlotYAxisLabelDataInt).
		WithOverlays(markers...)
	c.graphComponent = graph.NewGraphComponent(application, graphConfig)
	for i, id := range inputIDs {
		c.inputs[i].shape = graph.NewDiscreteIntSeriesValueProvider(nil)
		c.graphComponent.AddSeries(graph.NewGraphLineFromSeriesValueProvider(id, c.inputs[i].shape))
	}
	c.graphComponent.SetYRange(0, 100)

	c.currentText = tview.NewTextView().SetDynamicColors(true).SetWrap(false)
	c.layout = tview.NewFlex().SetDirection(tview.FlexRow)
	c.layout.AddItem(c.currentText, 1, 0, false)
	c.layout.AddItem(c.graphComponent.GetLayout(), 0, 1, false)

	c.refresh()

	return c
}

// functionInputColor returns the color of input i, see functionInput.color.
func functionInputColor(i int, atMin bool) tcell.Color {
	if atMin {
		return theme.Colors.Graph.CurveInputAtMin
	}
	colors := theme.Colors.Graph.CurveInputs
	return colors[i%len(colors)]
}

// linearCurveAtMin returns whether value is at or below the lowest step of the linear curve.
func linearCurveAtMin(config *client.LinearCurveConfig, value float64) bool {
	return value <= slices.Min(slices.Collect(maps.Values(linearCurveSteps(config))))
}

// curveValue returns the value of the curve, NaN if not known.
func curveValue(curveState *state.CurveState) float64 {
	if curveState == nil || curveState.Curve.Value == nil {
		return math.NaN()
	}
	return *curveState.Curve.Value
}

// inputPoint returns the current temperature and value in percent of the linear input i, NaN if it has none.
func (c *FunctionCurveComponent) inputPoint(i int) graph.XY {
	input := c.inputs[i]
	if input.curveState == nil || input.curveState.Curve.Config.Linear == nil {
		return graph.XY{X: math.NaN(), Y: math.NaN()}
	}
	// Outside its steps the value of a curve stays at the first or last one, so the clamped point is on its line.
	temperature := math.Min(math.Max(sensorTemperature(input.sensorState), c.minX), c.maxX)
	return graph.XY{X: temperature, Y: uiutil.CurvePercent(input.value)}
}

// functionWinner returns the index of the input that decides the value of a maximum or minimum function, -1 for
// other functions or if no value is known.
func functionWinner(function string, values []float64) int {
	winner := -1
	for i, value := range values {
		if math.IsNaN(value) {
			continue
		}
		switch function {
		case client.FunctionMaximum:
			if winner < 0 || value > values[winner] {
				winner = i
			}
		case client.FunctionMinimum:
			if winner < 0 || value < values[winner] {
				winner = i
			}
		}
	}
	return winner
}

func (c *FunctionCurveComponent) refreshBars() {
	values := make([]float64, len(c.inputs))
	for i, input := range c.inputs {
		values[i] = input.value
	}
	function := c.CurveState.Curve.Config.Function.Type
	winner := functionWinner(function, values)
	percent := uiutil.CurvePercent(curveValue(c.CurveState))
	c.currentText.SetText(c.getCurrentText(function, winner, percent))

	result := txwidgets.MissingValue
	if !math.IsNaN(percent) {
		result = fmt.Sprintf("%.0f %%", percent)
	}
	c.bars = functionBars{
		result: txwidgets.Span(theme.Colors.Graph.CurrentCurveMarker, " → %s", result),
		inputs: make(map[string]functionInputBar, len(values)),
	}
	for i, value := range values {
		color := c.inputs[i].color
		if math.IsNaN(value) {
			c.bars.inputs[c.InputIDs[i]] = functionInputBar{value: txwidgets.Span(color, " %s", txwidgets.MissingValue)}
			continue
		}
		percent := uiutil.CurvePercent(value)
		input := functionInputBar{
			bar:   &txwidgets.ConfigInfoBar{Percent: percent, Color: color},
			value: txwidgets.Span(color, " %3.0f %%", percent),
		}
		if i == winner {
			input.value += txwidgets.Span(theme.Colors.Graph.CurrentCurveMarker, " ◀")
		}
		c.bars.inputs[c.InputIDs[i]] = input
	}
}

// getCurrentText returns the input that decides the value with the temperature of its sensor if it is linear, and the
// value of the curve in percent; without such an input (see functionWinner) the function and the value.
func (c *FunctionCurveComponent) getCurrentText(function string, winner int, percent float64) string {
	if math.IsNaN(percent) {
		return ""
	}
	if winner < 0 {
		return txwidgets.Span(theme.Colors.Graph.CurrentCurveMarker, "%s → %.0f %%", function, percent)
	}
	// The winner has a value, so its curve state is known; sensorState is nil unless it is linear.
	temperature := sensorTemperature(c.inputs[winner].sensorState)
	color := c.inputs[winner].color
	if math.IsNaN(temperature) {
		return txwidgets.Span(color, "%s → %.0f %%", c.InputIDs[winner], percent)
	}
	return txwidgets.Span(color, "%s %.1f °C → %.0f %%", c.InputIDs[winner], temperature, percent)
}

// refreshShapes reads the linear inputs and draws them over the range of temperatures of all of them, each extended
// at its first and last value (see linearCurvePoints).
func (c *FunctionCurveComponent) refreshShapes() {
	minX, maxX := math.Inf(1), math.Inf(-1)
	shapes := make([]map[int]float64, len(c.inputs))
	for i, input := range c.inputs {
		if input.curveState == nil || input.curveState.Curve.Config.Linear == nil {
			continue
		}
		points, first, last := linearCurvePoints(input.curveState.Curve.Config.Linear)
		shapes[i] = points
		minX, maxX = min(minX, first), max(maxX, last)
	}
	if math.IsInf(minX, 0) {
		// no linear input: an empty graph
		minX, maxX = 0, 100
	}
	c.minX, c.maxX = minX, maxX

	for i, points := range shapes {
		percents := make(map[int]float64, len(points)+2)
		if len(points) > 0 {
			temperatures := slices.Sorted(maps.Keys(points))
			percents[int(minX)] = uiutil.CurvePercent(points[temperatures[0]])
			percents[int(maxX)] = uiutil.CurvePercent(points[temperatures[len(temperatures)-1]])
			for temperature, value := range points {
				percents[temperature] = uiutil.CurvePercent(value)
			}
		}
		c.inputs[i].shape.SetValues(percents)
	}
	c.graphComponent.SetXRange(minX, maxX)
	c.graphComponent.ZoomToRangeX(minX, maxX)
	c.graphComponent.Refresh()
}

func (c *FunctionCurveComponent) refresh() {
	colors := make([]tcell.Color, len(c.inputs))
	for i, id := range c.InputIDs {
		input := &c.inputs[i]
		input.curveState = c.store.GetCurveState(id)
		input.value = curveValue(input.curveState)
		input.sensorState = nil
		atMin := false
		if input.curveState != nil && input.curveState.Curve.Config.Linear != nil {
			input.sensorState = c.store.GetSensorState(input.curveState.Curve.Config.Linear.Sensor)
			atMin = !math.IsNaN(input.value) && linearCurveAtMin(input.curveState.Curve.Config.Linear, input.value)
		}
		input.color = functionInputColor(i, atMin)
		input.marker.WithColor(input.color)
		colors[i] = input.color
	}
	c.graphComponent.SetPlotColors(colors)
	c.refreshBars()
	c.refreshShapes()
}

// Bars returns the bars of the inputs of the last refresh.
func (c *FunctionCurveComponent) Bars() functionBars {
	return c.bars
}

func (c *FunctionCurveComponent) GetLayout() *tview.Flex {
	return c.layout
}

// SetCurve sets the curve, which must have a function config with the inputs InputIDs.
func (c *FunctionCurveComponent) SetCurve(curveState *state.CurveState) {
	c.CurveState = curveState
	c.refresh()
}

package sensor

import (
	"fan2go-tui/internal/client"
	"fan2go-tui/internal/state"
	"fan2go-tui/internal/ui/graph"
	"fan2go-tui/internal/ui/theme"
	"math"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// sensorGraphMinTemp is the lowest temperature of the sensor graphs, in °C. Hardware sensors are rarely below room
// temperature, so a range from 0 °C wastes the lower rows of the graph. See sensorGraphYMin for colder values.
const sensorGraphMinTemp = 20

// sensorGraphYStep is the step of the bottom of the y axis below sensorGraphMinTemp, in °C, so that small changes of
// the coldest value don't move the axis.
const sensorGraphYStep = 5

type SensorGraphComponent struct {
	application *tview.Application

	SensorState *state.SensorState

	layout         *tview.Flex
	graphComponent *graph.GraphComponent
	graphBar       *graph.GraphBar
	values         *[]float64
}

func NewSensorGraphComponent(application *tview.Application, sensorState *state.SensorState) *SensorGraphComponent {
	values := &[]float64{}
	c := &SensorGraphComponent{
		application: application,
		SensorState: sensorState,
		values:      values,
	}

	graphConfig := graph.NewGraphComponentConfig().
		WithReversedOrder().
		WithTimeXAxis().
		WithPlotColors(
			theme.Colors.Graph.Sensor,
			theme.Colors.Graph.SensorMin,
			theme.Colors.Graph.SensorMax,
		).
		WithYAxisAutoScaleMin(false).
		WithYAxisAutoScaleMax(false).
		WithOverlays(
			newCurrentSensorYAxisLabelOverlay(c.getSensor),
		)

	graphComponent := graph.NewGraphComponent(
		application,
		graphConfig,
	)

	seriesValueProvider := graph.NewRoundedSliceSeriesValueProvider(values)
	bar := graph.NewGraphBarFromSeriesValueProvider("Sensor", seriesValueProvider)
	bar.SetColor(theme.Colors.Graph.Sensor)
	bar.WithGradient(func(yMin, yMax float64) []graph.GraphBarGradientStop {
		rangeY := yMax - yMin
		if rangeY <= 0 {
			rangeY = 1
		}

		return []graph.GraphBarGradientStop{
			{YValue: yMin, Color: tcell.NewRGBColor(0, 120, 255)},
			{YValue: yMin + rangeY*(1.0/3.0), Color: tcell.NewRGBColor(0, 200, 80)},
			{YValue: yMin + rangeY*(2.0/3.0), Color: tcell.NewRGBColor(240, 220, 0)},
			{YValue: yMax, Color: tcell.NewRGBColor(220, 40, 30)},
		}
	})
	graphComponent.AddSeries(bar, graph.WithLegend(graph.NewGraphSeriesLegend("Temperature").WithUnit("°C")))

	graphComponent.SetYRange(sensorGraphMinTemp, 100)

	c.graphComponent = graphComponent
	c.graphBar = bar

	c.layout = c.createLayout()
	c.layout.AddItem(graphComponent.GetLayout(), 0, 1, false)

	return c
}

func (c *SensorGraphComponent) createLayout() *tview.Flex {
	layout := tview.NewFlex().SetDirection(tview.FlexRow)
	return layout
}

func (c *SensorGraphComponent) getSensor() *client.Sensor {
	if c == nil || c.SensorState == nil {
		return nil
	}
	return c.SensorState.Sensor
}

func (c *SensorGraphComponent) refresh() {
	if c.SensorState == nil || c.SensorState.Sensor == nil {
		return
	}
	component := c.graphComponent
	bufferSize := component.GetValueBufferSize()

	if bufferSize > 0 {
		// one column per bucket of graph.Zoom
		*c.values = c.SensorState.History.Buckets(graph.Zoom(), bufferSize)
	}
	component.SetYRange(sensorGraphYMin(c.SensorState.History.Values, c.SensorState.Sensor.Value), 100)

	component.Refresh()
}

// sensorGraphYMin returns the bottom of the y axis: sensorGraphMinTemp, or the multiple of sensorGraphYStep below the
// coldest known value. That is the whole history (in °C), not only the visible part, and the current value (in m°C), so
// the axis doesn't change when the graph scrolls or zooms. The graph leaves out values at or below the bottom, so the
// bottom is always below the coldest value.
func sensorGraphYMin(history []float64, current *float64) float64 {
	coldest := math.Inf(1)
	for _, v := range history {
		if !math.IsNaN(v) {
			coldest = math.Min(coldest, v)
		}
	}
	if current != nil && !math.IsNaN(*current) {
		coldest = math.Min(coldest, *current/1000)
	}
	if coldest > sensorGraphMinTemp {
		return sensorGraphMinTemp
	}
	return (math.Ceil(coldest/sensorGraphYStep) - 1) * sensorGraphYStep
}

func (c *SensorGraphComponent) GetLayout() *tview.Flex {
	return c.layout
}

func (c *SensorGraphComponent) SetSensor(sensorState *state.SensorState) {
	c.SensorState = sensorState
	c.refresh()
}

func (c *SensorGraphComponent) SetTitle(label string) {
	c.graphComponent.SetTitle(label)
}

package curve

import (
	"fan2go-tui/internal/state"
	"fan2go-tui/internal/ui/txwidgets"
	uiutil "fan2go-tui/internal/ui/util"
	"slices"

	"github.com/rivo/tview"
)

type CurveListItemComponent struct {
	application *tview.Application

	CurveState *state.CurveState
	// store holds the state of the sensor of a linear curve and of the inputs of a function curve.
	store *state.Store

	layout *tview.Flex
	// window is the bordered box of the curve, its title shows whether the curve has warnings
	window          *tview.Flex
	graphHostLayout *tview.Flex

	curveInfoComponent  *CurveInfoComponent
	curveGraphComponent *CurveGraphComponent
	// curveShapeComponent is nil for a curve without a linear config.
	curveShapeComponent *CurveShapeComponent
	// functionComponent is nil for a curve without a function config.
	functionComponent *FunctionCurveComponent
	curveShapeSpacer  *tview.Box
}

func NewCurveListItemComponent(application *tview.Application, curveState *state.CurveState, store *state.Store, onOpenSensor func(sensorID string), onOpenCurve func(curveID string), onOpenFan func(fanID string)) *CurveListItemComponent {
	c := &CurveListItemComponent{
		application: application,
		CurveState:  curveState,
		store:       store,
	}

	c.layout = c.createLayout(onOpenSensor, onOpenCurve, onOpenFan)

	return c
}

func (c *CurveListItemComponent) createLayout(onOpenSensor func(sensorID string), onOpenCurve func(curveID string), onOpenFan func(fanID string)) *tview.Flex {
	rootLayout := tview.NewFlex().SetDirection(tview.FlexRow)

	curveColumnLayout := tview.NewFlex().SetDirection(tview.FlexColumn)
	uiutil.SetupWindow(curveColumnLayout, c.CurveState.Curve.Config.ID)
	c.window = curveColumnLayout
	c.refreshWindowTitle()
	curveColumnLayout.SetTitleAlign(tview.AlignLeft)
	curveColumnLayout.SetBorder(true)
	rootLayout.AddItem(curveColumnLayout, 0, 1, true)

	f := c.CurveState.Curve
	curveInfoComponent := NewCurveInfoComponent(c.application, f, onOpenSensor, onOpenCurve, onOpenFan)
	c.curveInfoComponent = curveInfoComponent
	curveInfoComponent.SetWarnings(c.CurveState.Warnings)
	curveInfoComponent.SetCurve(f)
	layout := curveInfoComponent.GetLayout()
	curveColumnLayout.AddItem(layout, 0, 1, true)
	curveColumnLayout.AddItem(tview.NewBox(), 1, 0, false)

	curveGraphComponent := NewCurveGraphComponent(c.application, c.CurveState)
	c.curveGraphComponent = curveGraphComponent
	curveGraphComponent.SetCurve(c.CurveState)
	c.graphHostLayout = tview.NewFlex().SetDirection(tview.FlexColumn)
	c.graphHostLayout.AddItem(curveGraphComponent.GetLayout(), 0, 1, true)
	curveColumnLayout.AddItem(c.graphHostLayout, 0, 3, true)

	c.ensureShapeComponent()

	return rootLayout
}

// ensureShapeComponent shows the shape of the curve next to its graph if the curve has a linear config, or its inputs
// if it has a function config, as the config can change when the daemon reloads it.
func (c *CurveListItemComponent) ensureShapeComponent() {
	config := c.CurveState.Curve.Config
	if c.curveShapeComponent != nil && config.Linear == nil {
		c.removeSideComponent(c.curveShapeComponent.GetLayout())
		c.curveShapeComponent = nil
	}
	// The overlays of a function component are made for its inputs, so other inputs need a new one.
	if c.functionComponent != nil && (config.Function == nil || !slices.Equal(c.functionComponent.InputIDs, config.Function.Curves)) {
		c.removeSideComponent(c.functionComponent.GetLayout())
		c.functionComponent = nil
	}

	switch {
	case config.Linear != nil:
		sensorState := c.store.GetSensorState(config.Linear.Sensor)
		if c.curveShapeComponent != nil {
			c.curveShapeComponent.SetCurve(c.CurveState, sensorState)
			return
		}
		c.curveShapeComponent = NewCurveShapeComponent(c.application, c.CurveState, sensorState)
		c.addSideComponent(c.curveShapeComponent.GetLayout())
	case config.Function != nil:
		if c.functionComponent != nil {
			c.functionComponent.SetCurve(c.CurveState)
			return
		}
		c.functionComponent = NewFunctionCurveComponent(c.application, c.CurveState, c.store)
		c.addSideComponent(c.functionComponent.GetLayout())
	}
}

// addSideComponent shows layout right of the graph of the curve.
func (c *CurveListItemComponent) addSideComponent(layout tview.Primitive) {
	if c.curveShapeSpacer == nil {
		c.curveShapeSpacer = tview.NewBox()
	}
	c.graphHostLayout.AddItem(c.curveShapeSpacer, 1, 0, false)
	c.graphHostLayout.AddItem(layout, 0, 1, false)
}

func (c *CurveListItemComponent) removeSideComponent(layout tview.Primitive) {
	c.graphHostLayout.RemoveItem(c.curveShapeSpacer)
	c.graphHostLayout.RemoveItem(layout)
}

func (c *CurveListItemComponent) GetLayout() *tview.Flex {
	return c.layout
}

// SetCurve sets the curve and the fans and curves that use it (see txwidgets.CurveUsers).
func (c *CurveListItemComponent) SetCurve(curveState *state.CurveState, usedBy []txwidgets.ConfigInfoField) {
	c.CurveState = curveState
	c.curveInfoComponent.SetUsedBy(usedBy)
	c.refresh()
}

func (c *CurveListItemComponent) refresh() {
	c.refreshWindowTitle()
	c.curveInfoComponent.SetWarnings(c.CurveState.Warnings)
	c.curveGraphComponent.SetCurve(c.CurveState)
	// The function component makes the bars the info pane shows, so it is refreshed first.
	c.ensureShapeComponent()
	var bars functionBars
	if c.functionComponent != nil {
		bars = c.functionComponent.Bars()
	}
	c.curveInfoComponent.SetFunctionBars(bars)
	c.curveInfoComponent.SetCurve(c.CurveState.Curve)
}

func (c *CurveListItemComponent) ScrollHorizontal(delta int) {
	if c.curveInfoComponent != nil {
		c.curveInfoComponent.ScrollHorizontal(delta)
	}
}

// refreshWindowTitle marks the title of the window if the curve has warnings.
func (c *CurveListItemComponent) refreshWindowTitle() {
	if c.window == nil || c.CurveState == nil || c.CurveState.Curve == nil {
		return
	}
	txwidgets.SetWindowWarnings(c.window.Box, c.CurveState.Curve.Config.ID, c.CurveState.Warnings)
}

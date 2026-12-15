package curve

import (
	"fan2go-tui/internal/state"
	"fan2go-tui/internal/ui/txwidgets"
	uiutil "fan2go-tui/internal/ui/util"

	"github.com/rivo/tview"
)

type CurveListItemComponent struct {
	application *tview.Application

	CurveState *state.CurveState
	// store holds the state of the sensor of a linear curve.
	store *state.Store

	layout *tview.Flex
	// window is the bordered box of the curve, its title shows whether the curve has warnings
	window          *tview.Flex
	graphHostLayout *tview.Flex

	curveInfoComponent  *CurveInfoComponent
	curveGraphComponent *CurveGraphComponent
	// curveShapeComponent is nil for a curve without a linear config.
	curveShapeComponent *CurveShapeComponent
	curveShapeSpacer    *tview.Box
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

// ensureShapeComponent shows the shape of the curve next to its graph if the curve has a linear config, as the config
// can change when the daemon reloads it.
func (c *CurveListItemComponent) ensureShapeComponent() {
	linear := c.CurveState.Curve.Config.Linear
	if linear == nil {
		if c.curveShapeComponent != nil {
			c.graphHostLayout.RemoveItem(c.curveShapeSpacer)
			c.graphHostLayout.RemoveItem(c.curveShapeComponent.GetLayout())
			c.curveShapeComponent = nil
		}
		return
	}

	sensorState := c.store.GetSensorState(linear.Sensor)
	if c.curveShapeComponent != nil {
		c.curveShapeComponent.SetCurve(c.CurveState, sensorState)
		return
	}
	c.curveShapeComponent = NewCurveShapeComponent(c.application, c.CurveState, sensorState)
	c.curveShapeSpacer = tview.NewBox()
	c.graphHostLayout.AddItem(c.curveShapeSpacer, 1, 0, false)
	c.graphHostLayout.AddItem(c.curveShapeComponent.GetLayout(), 0, 1, false)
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
	c.curveInfoComponent.SetCurve(c.CurveState.Curve)
	c.curveGraphComponent.SetCurve(c.CurveState)
	c.ensureShapeComponent()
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

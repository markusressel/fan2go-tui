package fan

import (
	"fan2go-tui/internal/client"
	"fan2go-tui/internal/state"
	"fan2go-tui/internal/ui/txwidgets"
	uiutil "fan2go-tui/internal/ui/util"

	"github.com/rivo/tview"
)

type FanListItemComponent struct {
	application *tview.Application

	FanState *state.FanState

	layout *tview.Flex
	// window is the bordered box of the fan, its title shows whether the fan has warnings
	window          *tview.Flex
	graphHostLayout *tview.Flex

	activeGraphVariant fanGraphVariant

	fanInfoComponent     *FanInfoComponent
	fanGraphComponent    *FanGraphComponent
	fanRpmCurveComponent *FanRpmCurveComponent
}

type fanGraphVariant int

const (
	fanGraphVariantNone fanGraphVariant = iota
	fanGraphVariantHistory
	fanGraphVariantCurve
)

func hasFanCurveData(fan *client.Fan) bool {
	return fan != nil && len(fan.FanCurveData) > 0
}

func NewFanListItemComponent(application *tview.Application, fanState *state.FanState, onOpenCurve func(curveID string)) *FanListItemComponent {
	c := &FanListItemComponent{
		application: application,
		FanState:    fanState,
	}

	c.layout = c.createLayout(onOpenCurve)

	return c
}

func (c *FanListItemComponent) createLayout(onOpenCurve func(curveID string)) *tview.Flex {
	rootLayout := tview.NewFlex().SetDirection(tview.FlexRow)

	fanColumnLayout := tview.NewFlex().SetDirection(tview.FlexColumn)
	uiutil.SetupWindow(fanColumnLayout, c.FanState.Fan.Config.ID)
	c.window = fanColumnLayout
	c.refreshWindowTitle()
	fanColumnLayout.SetTitleAlign(tview.AlignLeft)
	fanColumnLayout.SetBorder(true)
	rootLayout.AddItem(fanColumnLayout, 0, 1, true)

	f := c.FanState.Fan
	fanInfoComponent := NewFanInfoComponent(c.application, f, onOpenCurve)
	c.fanInfoComponent = fanInfoComponent
	fanInfoComponent.SetFan(f)
	layout := fanInfoComponent.GetLayout()
	fanColumnLayout.AddItem(layout, 0, 1, true)
	fanColumnLayout.AddItem(tview.NewBox(), 1, 0, false)

	c.graphHostLayout = tview.NewFlex().SetDirection(tview.FlexRow)
	fanColumnLayout.AddItem(c.graphHostLayout, 0, 3, true)

	c.ensureGraphVariant()
	c.refresh()

	return rootLayout
}

func (c *FanListItemComponent) desiredGraphVariant() fanGraphVariant {
	if fan := c.FanState.Fan; hasFanCurveData(fan) || (fan != nil && fan.SimulatesRpm()) {
		return fanGraphVariantCurve
	}
	return fanGraphVariantHistory
}

func (c *FanListItemComponent) ensureGraphVariant() {
	if c == nil || c.graphHostLayout == nil {
		return
	}

	desiredVariant := c.desiredGraphVariant()
	if desiredVariant == c.activeGraphVariant {
		return
	}

	if c.fanGraphComponent != nil {
		c.graphHostLayout.RemoveItem(c.fanGraphComponent.GetLayout())
		c.fanGraphComponent = nil
	}
	if c.fanRpmCurveComponent != nil {
		c.graphHostLayout.RemoveItem(c.fanRpmCurveComponent.GetLayout())
		c.fanRpmCurveComponent = nil
	}

	if desiredVariant == fanGraphVariantCurve {
		c.fanRpmCurveComponent = NewFanRpmCurveComponent(c.application, c.FanState)
		c.graphHostLayout.AddItem(c.fanRpmCurveComponent.GetLayout(), 0, 1, true)
	} else {
		c.fanGraphComponent = NewFanGraphComponent(c.application, c.FanState)
		c.graphHostLayout.AddItem(c.fanGraphComponent.GetLayout(), 0, 1, true)
	}

	c.activeGraphVariant = desiredVariant
}

func (c *FanListItemComponent) GetLayout() *tview.Flex {
	return c.layout
}

func (c *FanListItemComponent) SetFan(fanState *state.FanState) {
	c.FanState = fanState
	c.ensureGraphVariant()
	c.refresh()
}

func (c *FanListItemComponent) refresh() {
	c.refreshWindowTitle()
	if c.fanInfoComponent != nil {
		c.fanInfoComponent.SetStatus(c.FanState.Controller, c.FanState.Warnings)
		c.fanInfoComponent.SetFan(c.FanState.Fan)
	}
	if c.fanGraphComponent != nil {
		c.fanGraphComponent.SetFan(c.FanState)
	}
	if c.fanRpmCurveComponent != nil {
		c.fanRpmCurveComponent.SetFan(c.FanState)
	}
}

func (c *FanListItemComponent) ScrollHorizontal(delta int) {
	if c.fanInfoComponent != nil {
		c.fanInfoComponent.ScrollHorizontal(delta)
	}
}

// refreshWindowTitle marks the title of the window if the fan has warnings.
func (c *FanListItemComponent) refreshWindowTitle() {
	if c.window == nil || c.FanState == nil || c.FanState.Fan == nil {
		return
	}
	txwidgets.SetWindowWarnings(c.window.Box, c.FanState.Fan.Config.ID, c.FanState.Warnings)
}

package fan

import (
	"fan2go-tui/internal/client"
	"fan2go-tui/internal/ui/txwidgets"
	"strings"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
	"github.com/rivo/tview"
)

type FanInfoComponent struct {
	application *tview.Application

	Fan *client.Fan
	// Controller is shown in the Status section, Warnings above the config, see SetStatus
	Controller *apiv1.ControllerState
	Warnings   []apiv1.WarningEntry

	layout *tview.Flex

	warningsComponent *txwidgets.WarningsComponent
	configComponent   *txwidgets.ConfigInfoComponent
	onOpenCurve       func(curveID string)
}

func NewFanInfoComponent(application *tview.Application, fan *client.Fan, onOpenCurve func(curveID string)) *FanInfoComponent {
	c := &FanInfoComponent{
		application: application,
		Fan:         fan,
		onOpenCurve: onOpenCurve,
	}

	c.layout = c.createLayout()

	return c
}

func (c *FanInfoComponent) createLayout() *tview.Flex {
	layout := tview.NewFlex().SetDirection(tview.FlexRow)

	// hidden until there are warnings, see showWarnings
	c.warningsComponent = txwidgets.NewWarningsComponent()
	layout.AddItem(c.warningsComponent.GetPrimitive(), 0, 0, false)

	configComponent := txwidgets.NewConfigInfoComponent()
	configComponent.SetFieldClickablePredicate(func(sectionTitle, label, value string) bool {
		return strings.EqualFold(sectionTitle, "General") && strings.EqualFold(label, "Curve") && value != ""
	})
	configComponent.SetFieldClickHandler(func(sectionTitle, label, value string) {
		if c.onOpenCurve != nil && strings.EqualFold(sectionTitle, "General") && strings.EqualFold(label, "Curve") {
			c.onOpenCurve(value)
		}
	})
	layout.AddItem(configComponent.GetPrimitive(), 0, 1, false)
	c.configComponent = configComponent

	return layout
}

func (c *FanInfoComponent) GetLayout() *tview.Flex {
	return c.layout
}

func (c *FanInfoComponent) SetFan(fan *client.Fan) {
	c.Fan = fan
	c.refresh()
}

// SetStatus sets the state of the controller of the fan and the warnings about it, shown from the next SetFan on.
func (c *FanInfoComponent) SetStatus(controller *apiv1.ControllerState, warnings []apiv1.WarningEntry) {
	c.Controller = controller
	c.Warnings = warnings
}

func (c *FanInfoComponent) refresh() {
	if c.Fan == nil {
		c.showWarnings(nil)
		c.configComponent.SetSections(nil)
		return
	}

	c.showWarnings(c.Warnings)

	config := c.Fan.Config
	c.configComponent.SetSections(append(txwidgets.StatusSections(c.Controller, txwidgets.FanValueFields(c.Fan)...), txwidgets.FanConfigSections(config)...))
}

func (c *FanInfoComponent) ScrollHorizontal(delta int) {
	if c.configComponent != nil {
		c.configComponent.ScrollHorizontal(delta)
	}
}

// showWarnings shows the warnings of the fan above its configuration, and hides them if there are none.
func (c *FanInfoComponent) showWarnings(warnings []apiv1.WarningEntry) {
	c.warningsComponent.SetWarnings(warnings)
	proportion := 0
	if c.warningsComponent.HasWarnings() {
		proportion = 1
	}
	c.layout.ResizeItem(c.warningsComponent.GetPrimitive(), 0, proportion)
}

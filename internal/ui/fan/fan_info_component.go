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
	// Controller and Warnings are shown above the config, see SetStatus
	Controller *apiv1.ControllerState
	Warnings   []apiv1.WarningEntry

	layout *tview.Flex

	configComponent *txwidgets.ConfigInfoComponent
	onOpenCurve     func(curveID string)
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
		c.configComponent.SetSections(nil)
		return
	}

	config := c.Fan.Config
	c.configComponent.SetSections(append(txwidgets.StatusSections(c.Controller, c.Warnings), txwidgets.FanConfigSections(config)...))
}

func (c *FanInfoComponent) ScrollHorizontal(delta int) {
	if c.configComponent != nil {
		c.configComponent.ScrollHorizontal(delta)
	}
}

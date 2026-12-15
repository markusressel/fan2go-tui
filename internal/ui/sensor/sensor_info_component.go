package sensor

import (
	"fan2go-tui/internal/client"
	"fan2go-tui/internal/ui/txwidgets"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
	"github.com/rivo/tview"
)

type SensorInfoComponent struct {
	application *tview.Application

	Sensor *client.Sensor
	// Warnings are shown above the config, see SetWarnings
	Warnings []apiv1.WarningEntry
	// UsedBy are the curves that read the sensor, shown below the config, see SetUsedBy
	UsedBy []txwidgets.ConfigInfoField

	layout *tview.Flex

	warningsComponent *txwidgets.WarningsComponent
	configComponent   *txwidgets.ConfigInfoComponent
	onOpenCurve       func(curveID string)
}

func NewSensorInfoComponent(application *tview.Application, sensor *client.Sensor, onOpenCurve func(curveID string)) *SensorInfoComponent {
	c := &SensorInfoComponent{
		application: application,
		Sensor:      sensor,
		onOpenCurve: onOpenCurve,
	}

	c.layout = c.createLayout()

	return c
}

func (c *SensorInfoComponent) createLayout() *tview.Flex {
	layout := tview.NewFlex().SetDirection(tview.FlexRow)

	// hidden until there are warnings, see showWarnings
	c.warningsComponent = txwidgets.NewWarningsComponent()
	layout.AddItem(c.warningsComponent.GetPrimitive(), 0, 0, false)

	configComponent := txwidgets.NewConfigInfoComponent()
	configComponent.SetFieldClickablePredicate(func(sectionTitle, label, value string) bool {
		return sectionTitle == txwidgets.UsedBySectionTitle
	})
	configComponent.SetFieldClickHandler(func(sectionTitle, label, value string) {
		if c.onOpenCurve != nil {
			c.onOpenCurve(label)
		}
	})
	layout.AddItem(configComponent.GetPrimitive(), 0, 1, false)
	c.configComponent = configComponent

	return layout
}

func (c *SensorInfoComponent) GetLayout() *tview.Flex {
	return c.layout
}

func (c *SensorInfoComponent) SetSensor(sensor *client.Sensor) {
	c.Sensor = sensor
	c.refresh()
}

// SetWarnings sets the warnings about the sensor, shown from the next SetSensor on.
func (c *SensorInfoComponent) SetWarnings(warnings []apiv1.WarningEntry) {
	c.Warnings = warnings
}

// SetUsedBy sets the curves that read the sensor (see txwidgets.SensorUsers), shown from the next SetSensor on.
func (c *SensorInfoComponent) SetUsedBy(usedBy []txwidgets.ConfigInfoField) {
	c.UsedBy = usedBy
}

func (c *SensorInfoComponent) refresh() {
	if c.Sensor == nil {
		c.showWarnings(nil)
		c.configComponent.SetSections(nil)
		return
	}

	c.showWarnings(c.Warnings)

	config := c.Sensor.Config
	c.configComponent.SetSections(append(txwidgets.SensorConfigSections(config), txwidgets.UsedBySections(c.UsedBy)...))
}

func (c *SensorInfoComponent) ScrollHorizontal(delta int) {
	if c.configComponent != nil {
		c.configComponent.ScrollHorizontal(delta)
	}
}

// showWarnings shows the warnings of the sensor above its configuration, and hides them if there are none.
func (c *SensorInfoComponent) showWarnings(warnings []apiv1.WarningEntry) {
	c.warningsComponent.SetWarnings(warnings)
	proportion := 0
	if c.warningsComponent.HasWarnings() {
		proportion = 1
	}
	c.layout.ResizeItem(c.warningsComponent.GetPrimitive(), 0, proportion)
}

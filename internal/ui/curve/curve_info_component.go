package curve

import (
	"fan2go-tui/internal/client"
	"fan2go-tui/internal/ui/txwidgets"
	"strings"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
	"github.com/rivo/tview"
)

type CurveInfoComponent struct {
	application *tview.Application

	Curve *client.Curve
	// Warnings are shown above the config, see SetWarnings
	Warnings []apiv1.WarningEntry
	// UsedBy are the fans that follow the curve and the function curves that take it as input, shown below the config, see SetUsedBy
	UsedBy []txwidgets.ConfigInfoField

	layout *tview.Flex

	warningsComponent *txwidgets.WarningsComponent
	configComponent   *txwidgets.ConfigInfoComponent
	onOpenSensor      func(sensorID string)
	onOpenCurve       func(curveID string)
	onOpenFan         func(fanID string)
}

func NewCurveInfoComponent(application *tview.Application, curve *client.Curve, onOpenSensor func(sensorID string), onOpenCurve func(curveID string), onOpenFan func(fanID string)) *CurveInfoComponent {
	c := &CurveInfoComponent{
		application:  application,
		Curve:        curve,
		onOpenSensor: onOpenSensor,
		onOpenCurve:  onOpenCurve,
		onOpenFan:    onOpenFan,
	}

	c.layout = c.createLayout()

	return c
}

func (c *CurveInfoComponent) createLayout() *tview.Flex {
	layout := tview.NewFlex().SetDirection(tview.FlexRow)

	// hidden until there are warnings, see showWarnings
	c.warningsComponent = txwidgets.NewWarningsComponent()
	layout.AddItem(c.warningsComponent.GetPrimitive(), 0, 0, false)

	configComponent := txwidgets.NewConfigInfoComponent()
	configComponent.SetFieldClickablePredicate(func(sectionTitle, label, value string) bool {
		isSensor := strings.EqualFold(sectionTitle, "Curve") && strings.EqualFold(label, "Sensor") && value != ""
		isCurveRef := strings.EqualFold(sectionTitle, "Curve") && (strings.EqualFold(label, "Curves") || label == "") && strings.HasPrefix(value, "- ")
		return isSensor || isCurveRef || sectionTitle == txwidgets.UsedBySectionTitle
	})
	configComponent.SetFieldClickHandler(func(sectionTitle, label, value string) {
		if sectionTitle == txwidgets.UsedBySectionTitle {
			c.openUser(label, value)
			return
		}
		if !strings.EqualFold(sectionTitle, "Curve") {
			return
		}
		if strings.EqualFold(label, "Sensor") {
			if c.onOpenSensor != nil {
				c.onOpenSensor(value)
			}
			return
		}
		if (strings.EqualFold(label, "Curves") || label == "") && strings.HasPrefix(value, "- ") {
			curveID := strings.TrimSpace(strings.TrimPrefix(value, "- "))
			if curveID != "" && c.onOpenCurve != nil {
				c.onOpenCurve(curveID)
			}
		}
	})
	layout.AddItem(configComponent.GetPrimitive(), 0, 1, false)
	c.configComponent = configComponent

	return layout
}

func (c *CurveInfoComponent) GetLayout() *tview.Flex {
	return c.layout
}

func (c *CurveInfoComponent) SetCurve(curve *client.Curve) {
	c.Curve = curve
	c.refresh()
}

// SetWarnings sets the warnings about the curve, shown from the next SetCurve on.
func (c *CurveInfoComponent) SetWarnings(warnings []apiv1.WarningEntry) {
	c.Warnings = warnings
}

// SetUsedBy sets the fans and curves that use the curve (see txwidgets.CurveUsers), shown from the next SetCurve on.
func (c *CurveInfoComponent) SetUsedBy(usedBy []txwidgets.ConfigInfoField) {
	c.UsedBy = usedBy
}

// openUser opens the fan or the curve of the Used by field with label and value (see txwidgets.CurveUsers).
func (c *CurveInfoComponent) openUser(label, value string) {
	for _, field := range c.UsedBy {
		if field.Label != label || field.Value != value {
			continue
		}
		if field.Ref != "" {
			if c.onOpenCurve != nil {
				c.onOpenCurve(field.Ref)
			}
		} else if c.onOpenFan != nil {
			c.onOpenFan(txwidgets.UsedByID(field))
		}
		return
	}
}

func (c *CurveInfoComponent) refresh() {
	if c.Curve == nil {
		c.showWarnings(nil)
		c.configComponent.SetSections(nil)
		return
	}

	c.showWarnings(c.Warnings)

	config := c.Curve.Config
	c.configComponent.SetSections(append(txwidgets.CurveConfigSections(config), txwidgets.UsedBySections(c.UsedBy)...))
}

func (c *CurveInfoComponent) ScrollHorizontal(delta int) {
	if c.configComponent != nil {
		c.configComponent.ScrollHorizontal(delta)
	}
}

// showWarnings shows the warnings of the curve above its configuration, and hides them if there are none.
func (c *CurveInfoComponent) showWarnings(warnings []apiv1.WarningEntry) {
	c.warningsComponent.SetWarnings(warnings)
	proportion := 0
	if c.warningsComponent.HasWarnings() {
		proportion = 1
	}
	c.layout.ResizeItem(c.warningsComponent.GetPrimitive(), 0, proportion)
}

package curve

import (
	"fan2go-tui/internal/client"
	"fan2go-tui/internal/ui/txwidgets"
	"strings"
	"testing"

	"github.com/rivo/tview"
)

// A fan or a curve in the Used by section opens the fan or the curve, the sensor of the curve still opens the sensor.
func TestCurveInfoComponentOpensUsers(t *testing.T) {
	var openedSensor, openedFan, openedCurve string
	c := NewCurveInfoComponent(tview.NewApplication(), nil,
		func(sensorID string) { openedSensor = sensorID },
		func(curveID string) { openedCurve = curveID },
		func(fanID string) { openedFan = fanID })
	c.SetUsedBy([]txwidgets.ConfigInfoField{
		{Label: "max", Value: "50 % (128)", Ref: "max"},
		{Label: "└ cpu-fan", Value: "PWM 128, RPM 1450"},
	})
	c.SetCurve(&client.Curve{Config: client.CurveConfig{ID: "cpu-curve", Linear: &client.LinearCurveConfig{Sensor: "cpu"}}})

	textView := c.configComponent.GetPrimitive().(*tview.TextView)
	if text := textView.GetText(true); !strings.Contains(text, "[Used by]") || !strings.Contains(text, "cpu-fan") {
		t.Fatalf("expected the Used by section, got %q", text)
	}
	// The regions are numbered in the order shown: the sensor in the Curve section, then the users.
	textView.Highlight("field-0")
	textView.Highlight("field-1")
	textView.Highlight("field-2")
	if openedSensor != "cpu" || openedCurve != "max" || openedFan != "cpu-fan" {
		t.Errorf("expected sensor cpu, curve max and fan cpu-fan to be opened, got %q, %q and %q", openedSensor, openedCurve, openedFan)
	}
}

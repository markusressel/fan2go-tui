package sensor

import (
	"fan2go-tui/internal/client"
	"fan2go-tui/internal/ui/txwidgets"
	"strings"
	"testing"

	"github.com/rivo/tview"
)

// A curve in the Used by section opens the curve.
func TestSensorInfoComponentOpensUsingCurve(t *testing.T) {
	var opened string
	c := NewSensorInfoComponent(tview.NewApplication(), nil, func(curveID string) { opened = curveID })
	c.SetUsedBy([]txwidgets.ConfigInfoField{{Label: "cpu-curve", Value: "50 % (128)"}})
	c.SetSensor(&client.Sensor{Config: client.SensorConfig{ID: "cpu"}})

	textView := c.configComponent.GetPrimitive().(*tview.TextView)
	if text := textView.GetText(true); !strings.Contains(text, "[Used by]") || !strings.Contains(text, "cpu-curve") {
		t.Fatalf("expected the Used by section, got %q", text)
	}
	textView.Highlight("field-0")
	if opened != "cpu-curve" {
		t.Errorf("expected cpu-curve to be opened, got %q", opened)
	}
}

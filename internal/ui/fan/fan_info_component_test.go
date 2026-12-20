package fan

import (
	"fan2go-tui/internal/client"
	"strings"
	"testing"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
	"github.com/rivo/tview"
)

// The Status section estimates the RPM from simulatedMaxRpm of the fan only when the daemon sends no RPM.
func TestFanInfoComponentShowsSimulatedRpm(t *testing.T) {
	tests := map[string]struct {
		rpm      *int
		expected string
	}{
		"simulated without RPM": {expected: "753 S"},
		"measured RPM wins":     {rpm: intPtr(900), expected: "900"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			c := NewFanInfoComponent(tview.NewApplication(), nil, nil)
			c.SetFan(&client.Fan{
				Config:    client.FanConfig{ID: "sys_fan2", SimulatedMaxRpm: 1500},
				FanValues: apiv1.FanValues{Rpm: test.rpm, Pwm: intPtr(128)},
			})
			text := c.configComponent.GetPrimitive().(*tview.TextView).GetText(true)
			for _, line := range strings.Split(text, "\n") {
				if fields := strings.Fields(line); len(fields) > 1 && fields[0] == "RPM" {
					if value := strings.Join(fields[1:], " "); value != test.expected {
						t.Errorf("expected RPM %q, got %q", test.expected, value)
					}
					return
				}
			}
			t.Errorf("expected an RPM field, got:\n%s", text)
		})
	}
}

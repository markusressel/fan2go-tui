package txwidgets

import (
	"fan2go-tui/internal/client"
	"strings"
	"testing"
	"time"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
)

func TestStatusSections(t *testing.T) {
	if sections := StatusSections(nil); len(sections) != 0 {
		t.Errorf("expected no section without a status, got %v", sections)
	}

	since := time.Now()
	sections := StatusSections(&apiv1.ControllerState{State: "stopped", Since: &since, Error: "boom"})
	if len(sections) != 1 {
		t.Fatalf("expected one section, got %v", sections)
	}
	var lines []string
	for _, field := range sections[0].Fields {
		lines = append(lines, field.Label+"="+field.Value)
	}
	text := strings.Join(lines, ",")
	for _, expected := range []string{"Controller=stopped", "Error=boom", "Since="} {
		if !strings.Contains(text, expected) {
			t.Errorf("expected %q in %q", expected, text)
		}
	}
}

// Values a fan doesn't have (null in the API) are shown as MissingValue, not as 0.
func TestStatusSectionsWithFanValues(t *testing.T) {
	rpm, pwm := 0, 128
	fan := &client.Fan{FanValues: apiv1.FanValues{Rpm: &rpm, Pwm: &pwm}}
	sections := StatusSections(nil, FanValueFields(fan)...)
	if len(sections) != 1 {
		t.Fatalf("expected one section, got %v", sections)
	}
	var lines []string
	for _, field := range sections[0].Fields {
		lines = append(lines, field.Label+"="+field.Value)
	}
	if text := strings.Join(lines, ","); text != "RPM=0,PWM=128,Target PWM="+MissingValue {
		t.Errorf("unexpected fields %q", text)
	}
	if fields := FanValueFields(nil); fields != nil {
		t.Errorf("expected no fields without a fan, got %v", fields)
	}
}

func TestStatusSectionIsShownAfterGeneral(t *testing.T) {
	component := NewConfigInfoComponent()
	sections := append(FanConfigSections(client.FanConfig{ID: "fan", HwMon: &client.HwMonFanConfig{Platform: "nct6798"}}), StatusSections(&apiv1.ControllerState{State: "running"})...)
	component.SetSections(sections)
	text := component.layout.GetText(true)
	general, status, source := strings.Index(text, "[General]"), strings.Index(text, "[Status]"), strings.Index(text, "nct6798")
	if general < 0 || status < 0 || source < 0 || !(general < status && status < source) {
		t.Errorf("expected General, then Status, then the source, got:\n%s", text)
	}
}

// Without a measured RPM, the RPM is estimated from the PWM value and simulatedMaxRpm, marked with " S".
func TestFanValueFieldsSimulatedRpm(t *testing.T) {
	measured, pwm := 900, 128
	tests := map[string]struct {
		rpm, pwm        *int
		simulatedMaxRpm int
		expected        string
	}{
		"measured RPM wins":       {rpm: &measured, pwm: &pwm, simulatedMaxRpm: 1500, expected: "900"},
		"simulated without RPM":   {pwm: &pwm, simulatedMaxRpm: 1500, expected: "753 S"},
		"missing without setting": {pwm: &pwm, expected: MissingValue},
		"missing without PWM":     {simulatedMaxRpm: 1500, expected: MissingValue},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			fan := &client.Fan{
				Config:    client.FanConfig{SimulatedMaxRpm: test.simulatedMaxRpm},
				FanValues: apiv1.FanValues{Rpm: test.rpm, Pwm: test.pwm},
			}
			fields := FanValueFields(fan)
			if fields[0].Label != "RPM" || fields[0].Value != test.expected {
				t.Errorf("expected RPM=%s, got %s=%s", test.expected, fields[0].Label, fields[0].Value)
			}
		})
	}
}

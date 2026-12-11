package txwidgets

import (
	"fan2go-tui/internal/client"
	"slices"
	"strconv"
	"time"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
)

// StatusSectionTitle is the title of the section made by StatusSections.
const StatusSectionTitle = "Status"

// MissingValue is shown for a value an item doesn't have (null in the API), e.g. the RPM of a fan without RPM sensor.
const MissingValue = "—"

// FanValueFields returns the current values of a fan, MissingValue for those it doesn't have.
func FanValueFields(fan *client.Fan) []ConfigInfoField {
	if fan == nil {
		return nil
	}
	return []ConfigInfoField{
		{Label: "RPM", Value: intOrMissing(fan.Rpm)},
		{Label: "PWM", Value: intOrMissing(fan.Pwm)},
		{Label: "Target PWM", Value: intOrMissing(fan.TargetPwm)},
	}
}

func intOrMissing(value *int) string {
	if value == nil {
		return MissingValue
	}
	return strconv.Itoa(*value)
}

// StatusSections returns a section with the given values of an item (see FanValueFields) and the state of the
// controller of a fan, or none if both are unknown (controller is nil e.g. when the data is polled from a daemon
// without GET /controller/). The warnings about an item are shown above its configuration instead, see
// WarningsComponent.
func StatusSections(controller *apiv1.ControllerState, values ...ConfigInfoField) []ConfigInfoSection {
	fields := slices.Clone(values)
	if controller != nil {
		fields = append(fields, ConfigInfoField{Label: "Controller", Value: controller.State})
		if controller.Since != nil && !controller.Since.IsZero() {
			fields = append(fields, ConfigInfoField{Label: "Since", Value: controller.Since.Local().Format(time.DateTime)})
		}
		if controller.Error != "" {
			fields = append(fields, ConfigInfoField{Label: "Error", Value: controller.Error})
		}
	}
	if len(fields) == 0 {
		return nil
	}
	return []ConfigInfoSection{{Title: StatusSectionTitle, Accent: ConfigInfoAccentDefault, Fields: fields}}
}

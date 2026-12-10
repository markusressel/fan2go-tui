package txwidgets

import (
	"time"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
)

// StatusSectionTitle is the title of the section made by StatusSections.
const StatusSectionTitle = "Status"

// StatusSections returns a section with the state of the controller of an item (nil for none) and the warnings about
// it, or none if there is nothing to show (e.g. when the data is polled from a daemon without the push API).
func StatusSections(controller *apiv1.ControllerState, warnings []apiv1.WarningEntry) []ConfigInfoSection {
	var fields []ConfigInfoField
	if controller != nil {
		fields = append(fields, ConfigInfoField{Label: "Controller", Value: controller.State})
		if !controller.Since.IsZero() {
			fields = append(fields, ConfigInfoField{Label: "Since", Value: controller.Since.Local().Format(time.DateTime)})
		}
		if controller.Error != "" {
			fields = append(fields, ConfigInfoField{Label: "Error", Value: controller.Error})
		}
	}
	for _, warning := range warnings {
		message := warning.Message
		if message == "" {
			message = warning.Code
		}
		fields = append(fields, ConfigInfoField{Label: "Warning", Value: message})
	}
	if len(fields) == 0 {
		return nil
	}
	return []ConfigInfoSection{{Title: StatusSectionTitle, Accent: ConfigInfoAccentDefault, Fields: fields}}
}

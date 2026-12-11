package txwidgets

import (
	"time"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
)

// StatusSectionTitle is the title of the section made by StatusSections.
const StatusSectionTitle = "Status"

// StatusSections returns a section with the state of the controller of a fan, or none if it is unknown (nil, e.g.
// when the data is polled from a daemon without GET /controller/). The warnings about an item are shown above its
// configuration instead, see WarningsComponent.
func StatusSections(controller *apiv1.ControllerState) []ConfigInfoSection {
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
	if len(fields) == 0 {
		return nil
	}
	return []ConfigInfoSection{{Title: StatusSectionTitle, Accent: ConfigInfoAccentDefault, Fields: fields}}
}

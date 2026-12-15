package txwidgets

import (
	"fan2go-tui/internal/client"
	uiutil "fan2go-tui/internal/ui/util"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// UsedBySectionTitle is the title of the section made by UsedBySections. Its labels are the IDs of the users.
const UsedBySectionTitle = "Used by"

// SensorUsers returns the curves that read the sensor, each with its current value in percent and as in the config
// (like the steps of a linear curve), sorted by ID.
func SensorUsers(sensorID string, curves map[string]*client.Curve) []ConfigInfoField {
	var fields []ConfigInfoField
	for _, curve := range curves {
		config := curve.Config
		readsSensor := (config.Linear != nil && config.Linear.Sensor == sensorID) ||
			(config.PID != nil && config.PID.Sensor == sensorID)
		if !readsSensor {
			continue
		}
		fields = append(fields, ConfigInfoField{Label: config.ID, Value: curveValue(curve)})
	}
	sortByLabel(fields)
	return fields
}

// CurveUsers returns the users of the curve as a tree, sorted by ID: the fans that follow it, each with its current PWM
// and RPM, then the function curves that take it as input, each with its value like SensorUsers and its own users
// below it. The labels of the users below a function curve start with tree lines. Ref is set for the curves and is
// empty for the fans; UsedByID returns the ID of a user.
func CurveUsers(curveID string, fans map[string]*client.Fan, curves map[string]*client.Curve) []ConfigInfoField {
	return curveUsers(curveID, fans, curves, true, "", map[string]bool{curveID: true})
}

// curveUsers returns the users of the curve, without tree lines if root, else with the labels starting with indent and
// a branch. path holds the curves above them, so a config with a cycle of function curves ends.
func curveUsers(curveID string, fans map[string]*client.Fan, curves map[string]*client.Curve, root bool, indent string, path map[string]bool) []ConfigInfoField {
	var fanFields []ConfigInfoField
	for _, fan := range fans {
		if fan.Config.Curve == curveID {
			fanFields = append(fanFields, ConfigInfoField{
				Label: fan.Config.ID,
				Value: fmt.Sprintf("PWM %s, RPM %s", intOrMissing(fan.Pwm), intOrMissing(fan.Rpm)),
			})
		}
	}
	sortByLabel(fanFields)
	var users []*client.Curve
	for _, curve := range curves {
		if function := curve.Config.Function; function != nil && slices.Contains(function.Curves, curveID) && !path[curve.Config.ID] {
			users = append(users, curve)
		}
	}
	slices.SortFunc(users, func(a, b *client.Curve) int {
		return strings.Compare(strings.ToLower(a.Config.ID), strings.ToLower(b.Config.ID))
	})

	var fields []ConfigInfoField
	count := len(fanFields) + len(users)
	// branch returns the tree line of the i-th user and the indent of the users below it.
	branch := func(i int) (string, string) {
		if root {
			return "", ""
		}
		if i == count-1 {
			return indent + treeLast, indent + treeSpace
		}
		return indent + treeBranch, indent + treeLine
	}
	for i, field := range fanFields {
		line, _ := branch(i)
		field.Label = line + field.Label
		fields = append(fields, field)
	}
	for i, curve := range users {
		line, childIndent := branch(len(fanFields) + i)
		fields = append(fields, ConfigInfoField{Label: line + curve.Config.ID, Value: curveValue(curve), Ref: curve.Config.ID})
		path[curve.Config.ID] = true
		fields = append(fields, curveUsers(curve.Config.ID, fans, curves, false, childIndent, path)...)
		delete(path, curve.Config.ID)
	}
	return fields
}

// The tree lines of CurveUsers.
const (
	treeBranch = "├ "
	treeLast   = "└ "
	treeLine   = "│ "
	treeSpace  = "  "
)

// UsedByID returns the ID of a user returned by CurveUsers: of the curve for a field with a Ref, else of the fan.
func UsedByID(field ConfigInfoField) string {
	if field.Ref != "" {
		return field.Ref
	}
	return strings.TrimLeft(field.Label, treeBranch+treeLast+treeLine+treeSpace)
}

// curveValue returns the current value of the curve in percent and as in the config (like the steps of a linear
// curve).
func curveValue(curve *client.Curve) string {
	if curve.Value == nil {
		return MissingValue
	}
	return fmt.Sprintf("%.0f %% (%s)", uiutil.CurvePercent(*curve.Value), strconv.FormatFloat(*curve.Value, 'f', 0, 64))
}

// UsedBySections returns a section with the users of an item (see SensorUsers and CurveUsers), or none if it has none.
func UsedBySections(users []ConfigInfoField) []ConfigInfoSection {
	if len(users) == 0 {
		return nil
	}
	// PreserveTypeRow keeps a user with the ID "type".
	return []ConfigInfoSection{{Title: UsedBySectionTitle, Accent: ConfigInfoAccentDefault, Fields: users, PreserveTypeRow: true}}
}

func sortByLabel(fields []ConfigInfoField) {
	slices.SortFunc(fields, func(a, b ConfigInfoField) int {
		return strings.Compare(strings.ToLower(a.Label), strings.ToLower(b.Label))
	})
}

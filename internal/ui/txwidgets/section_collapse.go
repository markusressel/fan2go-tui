package txwidgets

import "fan2go-tui/internal/uistate"

// toggleCollapseSections is the key of the setting in uistate.Current.
const toggleCollapseSections = "ui.collapseSections"

// sectionsCollapsed is whether the collapsible sections (see ConfigInfoSection.Collapsible) show only their header.
// It is read and changed on the UI thread only.
var sectionsCollapsed bool

// InitSectionCollapse loads the setting from uistate.Current. Called when the UI is created.
func InitSectionCollapse() {
	sectionsCollapsed = uistate.Current.Toggle(toggleCollapseSections, false)
}

// ToggleSectionCollapse collapses or expands the collapsible sections from their next SetSections on, and remembers
// the setting. Must be called on the UI thread.
func ToggleSectionCollapse() {
	sectionsCollapsed = !sectionsCollapsed
	uistate.Current.SetToggle(toggleCollapseSections, sectionsCollapsed)
}

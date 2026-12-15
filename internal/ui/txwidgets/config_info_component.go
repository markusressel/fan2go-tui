package txwidgets

import (
	"fan2go-tui/internal/ui/theme"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type ConfigInfoAccent string

const (
	ConfigInfoAccentDefault     ConfigInfoAccent = "default"
	ConfigInfoAccentGeneral     ConfigInfoAccent = "general"
	ConfigInfoAccentSource      ConfigInfoAccent = "source"
	ConfigInfoAccentCurve       ConfigInfoAccent = "curve"
	ConfigInfoAccentMap         ConfigInfoAccent = "map"
	ConfigInfoAccentControlLoop ConfigInfoAccent = "controlLoop"
)

type ConfigInfoField struct {
	Label string
	Value string
	// Ref is the ID of the item the value refers to, e.g. an input curve of a function curve, empty if none.
	Ref string
	// Suffix is shown after the value, outside its link, as text with color tags (see Span). The values of a section
	// with suffixes are padded to the same width, so the suffixes line up.
	Suffix string
	// Bar shows the value as a bar, nil to show it as text.
	Bar *ConfigInfoBar
}

// ConfigInfoBar shows a value as a bar over the width of the values of its section: filled with Color to Percent, the
// text inverted where it overlaps the filled part.
type ConfigInfoBar struct {
	Percent float64
	Color   tcell.Color
}

type ConfigInfoSection struct {
	Title           string
	Fields          []ConfigInfoField
	Accent          ConfigInfoAccent
	PreserveTypeRow bool
	// Collapsible sections show only their header while collapsed, see ToggleSectionCollapse.
	Collapsible bool
}

type ConfigInfoComponent struct {
	layout *tview.TextView

	isFieldClickable func(sectionTitle, label, value string) bool
	onFieldClick     func(sectionTitle, label, value string)
	fieldClickByID   map[string]clickableConfigField
}

type clickableConfigField struct {
	sectionTitle string
	field        ConfigInfoField
}

func NewConfigInfoComponent() *ConfigInfoComponent {
	textView := tview.NewTextView().
		SetDynamicColors(true).
		SetWrap(false).
		SetScrollable(true).
		SetRegions(true)
	textView.SetBorderPadding(0, 0, 0, 0)

	c := &ConfigInfoComponent{
		layout: textView,
		isFieldClickable: func(sectionTitle, label, value string) bool {
			return false
		},
		onFieldClick:   func(sectionTitle, label, value string) {},
		fieldClickByID: map[string]clickableConfigField{},
	}
	textView.SetHighlightedFunc(func(added, _, _ []string) {
		if len(added) == 0 {
			return
		}
		clickableField, ok := c.fieldClickByID[added[0]]
		if !ok {
			return
		}
		c.onFieldClick(clickableField.sectionTitle, clickableField.field.Label, clickableField.field.Value)
		c.layout.Highlight()
	})
	textView.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyRight:
			c.ScrollHorizontal(4)
			return nil
		case tcell.KeyLeft:
			c.ScrollHorizontal(-4)
			return nil
		}
		switch event.Rune() {
		case 'l':
			c.ScrollHorizontal(4)
			return nil
		case 'h':
			c.ScrollHorizontal(-4)
			return nil
		}
		return event
	})

	return c
}

func (w *ConfigInfoComponent) GetPrimitive() tview.Primitive {
	return w.layout
}

func (w *ConfigInfoComponent) SetSections(sections []ConfigInfoSection) {
	w.fieldClickByID = map[string]clickableConfigField{}

	type renderSection struct {
		headerTitle     string
		typeValue       string
		accent          ConfigInfoAccent
		sectionTitle    string
		preserveTypeRow bool
		collapsed       bool
		maxKeyLen       int
		// maxValueLen is the width of the values, 0 if no field has a suffix.
		maxValueLen int
		fields      []ConfigInfoField
	}

	renderSections := make([]renderSection, 0, len(sections))
	for _, section := range sections {
		headerTitle, typeValue := sectionHeadline(section)
		fields := make([]ConfigInfoField, 0, len(section.Fields))
		sectionMaxKeyLen := 0
		hasSuffix := false
		for _, field := range section.Fields {
			if strings.EqualFold(field.Label, "Type") && !section.PreserveTypeRow {
				continue
			}
			fields = append(fields, field)
			// The labels of a tree (see CurveUsers) have characters wider than a byte.
			sectionMaxKeyLen = max(sectionMaxKeyLen, valueWidth(field.Label))
			hasSuffix = hasSuffix || field.Suffix != "" || field.Bar != nil
		}
		sectionMaxValueLen := 0
		if hasSuffix {
			for _, field := range fields {
				sectionMaxValueLen = max(sectionMaxValueLen, valueWidth(field.Value))
			}
		}
		renderSections = append(renderSections, renderSection{
			headerTitle:     headerTitle,
			typeValue:       typeValue,
			accent:          section.Accent,
			sectionTitle:    section.Title,
			preserveTypeRow: section.PreserveTypeRow,
			collapsed:       section.Collapsible && sectionsCollapsed,
			maxKeyLen:       sectionMaxKeyLen,
			maxValueLen:     sectionMaxValueLen,
			fields:          fields,
		})
	}

	priority := func(section renderSection) int {
		if strings.EqualFold(section.headerTitle, "General") || strings.EqualFold(section.sectionTitle, "General") {
			return 0
		}
		if section.sectionTitle == StatusSectionTitle {
			return 1
		}
		if strings.EqualFold(section.sectionTitle, "Source") || strings.EqualFold(section.sectionTitle, "Curve") {
			return 2
		}
		return 3
	}

	sort.SliceStable(renderSections, func(i, j int) bool {
		left := renderSections[i]
		right := renderSections[j]

		leftPriority := priority(left)
		rightPriority := priority(right)
		return leftPriority < rightPriority
	})

	keyColorTag := ColorTag(theme.Colors.ConfigInfoComponent.FieldKey)
	var out strings.Builder
	for i, section := range renderSections {
		if i > 0 {
			out.WriteString("\n")
		}
		accentTag := ColorTag(resolveAccentColor(section.accent))
		headerText := tview.Escape(fmt.Sprintf("[%s]", section.headerTitle))
		if section.collapsed {
			out.WriteString(fmt.Sprintf("%s%s …[-]\n", accentTag, headerText))
			continue
		}
		out.WriteString(fmt.Sprintf("%s%s[-]\n", accentTag, headerText))
		for _, field := range section.fields {
			valueColor := resolveValueColor(field.Label, field.Value, section.typeValue)
			valueColorTag := ColorTag(valueColor)
			padding := ""
			if section.maxValueLen > 0 {
				padding = strings.Repeat(" ", section.maxValueLen-valueWidth(field.Value))
			}
			valueText := tview.Escape(field.Value)
			if field.Bar != nil {
				valueText = barText(field.Value+padding, *field.Bar)
				padding = ""
			}
			if w.isFieldClickable(section.sectionTitle, field.Label, field.Value) {
				regionID := fmt.Sprintf("field-%d", len(w.fieldClickByID))
				w.fieldClickByID[regionID] = clickableConfigField{
					sectionTitle: section.sectionTitle,
					field:        field,
				}
				valueText = fmt.Sprintf("[\"%s\"]%s[\"\"]", regionID, valueText)
			}
			out.WriteString(fmt.Sprintf("%s%-*s[-] %s%s[-]%s%s\n",
				keyColorTag,
				section.maxKeyLen,
				tview.Escape(field.Label),
				valueColorTag,
				valueText,
				padding,
				field.Suffix,
			))
		}
	}

	w.layout.SetText(out.String())
}

// valueWidth returns the width of value on the screen.
func valueWidth(value string) int {
	return tview.TaggedStringWidth(tview.Escape(value))
}

// barText returns text as a bar, see ConfigInfoBar.
func barText(text string, bar ConfigInfoBar) string {
	cells := []rune(text)
	filled := int(math.Round(min(max(bar.Percent, 0), 100) / 100 * float64(len(cells))))
	return fmt.Sprintf("[%s:%s]%s[%s:-]%s[-:-]",
		hexColor(theme.Colors.ConfigInfoComponent.BarText), hexColor(bar.Color), tview.Escape(string(cells[:filled])),
		hexColor(bar.Color), tview.Escape(string(cells[filled:])))
}

func sectionHeadline(section ConfigInfoSection) (string, string) {
	if section.PreserveTypeRow {
		return section.Title, ""
	}
	for _, field := range section.Fields {
		if strings.EqualFold(field.Label, "Type") {
			if field.Value == "" || strings.EqualFold(field.Value, "N/A") {
				return section.Title, field.Value
			}
			return field.Value, field.Value
		}
	}
	return section.Title, ""
}

func (w *ConfigInfoComponent) ScrollHorizontal(delta int) {
	rowOffset, colOffset := w.layout.GetScrollOffset()
	nextCol := colOffset + delta
	if nextCol < 0 {
		nextCol = 0
	}
	w.layout.ScrollTo(rowOffset, nextCol)
}

func (w *ConfigInfoComponent) SetFieldClickablePredicate(predicate func(sectionTitle, label, value string) bool) {
	if predicate == nil {
		w.isFieldClickable = func(sectionTitle, label, value string) bool {
			return false
		}
		return
	}
	w.isFieldClickable = predicate
}

func (w *ConfigInfoComponent) SetFieldClickHandler(handler func(sectionTitle, label, value string)) {
	if handler == nil {
		w.onFieldClick = func(sectionTitle, label, value string) {}
		return
	}
	w.onFieldClick = handler
}

func resolveValueColor(label, value, typeValue string) tcell.Color {
	if value == "" || strings.EqualFold(value, "N/A") {
		return theme.Colors.ConfigInfoComponent.ValueSpecial
	}
	if typeValue != "" && strings.EqualFold(value, typeValue) {
		return theme.Colors.ConfigInfoComponent.SectionDefault
	}
	if strings.HasPrefix(value, "/") || strings.Contains(strings.ToLower(label), "path") {
		return theme.Colors.ConfigInfoComponent.ValuePath
	}
	if _, err := strconv.ParseFloat(value, 64); err == nil {
		return theme.Colors.ConfigInfoComponent.ValueNumber
	}
	if strings.EqualFold(value, "true") || strings.EqualFold(value, "false") {
		return theme.Colors.ConfigInfoComponent.ValueBool
	}
	return theme.Colors.ConfigInfoComponent.ValueText
}

func resolveAccentColor(accent ConfigInfoAccent) tcell.Color {
	switch accent {
	case ConfigInfoAccentGeneral:
		return theme.Colors.ConfigInfoComponent.SectionGeneral
	case ConfigInfoAccentSource:
		return theme.Colors.ConfigInfoComponent.SectionSource
	case ConfigInfoAccentCurve:
		return theme.Colors.ConfigInfoComponent.SectionCurve
	case ConfigInfoAccentMap:
		return theme.Colors.ConfigInfoComponent.SectionMap
	case ConfigInfoAccentControlLoop:
		return theme.Colors.ConfigInfoComponent.SectionControlLoop
	default:
		if theme.Colors.ConfigInfoComponent.SectionDefault != tcell.ColorDefault {
			return theme.Colors.ConfigInfoComponent.SectionDefault
		}
		return theme.Colors.Layout.Title
	}
}

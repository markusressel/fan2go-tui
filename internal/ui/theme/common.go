package theme

import (
	"fmt"

	"github.com/gdamore/tcell/v2"
)

type HeaderColors struct {
	Name           tcell.Color
	NameBackground tcell.Color

	PageIndicator           tcell.Color
	PageIndicatorBackground tcell.Color

	UpdateInterval           tcell.Color
	UpdateIntervalBackground tcell.Color

	Version           tcell.Color
	VersionBackground tcell.Color

	DisconnectedBadge           tcell.Color
	DisconnectedBadgeBackground tcell.Color

	WarningBadge           tcell.Color
	WarningBadgeBackground tcell.Color
}

type DialogColors struct {
	Border tcell.Color
}

type StyleStruct struct {
	Layout LayoutStyle
}

type LayoutStyle struct {
	TitleAlign       int
	DialogTitleAlign int
}

type Color struct {
	Header              HeaderColors
	Dialog              DialogColors
	Layout              LayoutColors
	Graph               GraphsColors
	List                ListsColors
	ConfigInfoComponent ConfigInfoComponentColors
	ShortcutMap         ShortcutMapColors
	Warning             WarningColors
}

// WarningColors are the colors of the warnings the daemon reports about fans, sensors and curves.
type WarningColors struct {
	// Title is the color of the title of a fan, sensor or curve with warnings.
	Title tcell.Color
	// Text is the color of the warning messages.
	Text tcell.Color
}

type ShortcutMapColors struct {
	KeyCombo           tcell.Color
	ViewKeyCombo       tcell.Color
	NavigationKeyCombo tcell.Color
	GlobalKeyCombo     tcell.Color
	Name               tcell.Color
	Separator          tcell.Color
}

type ConfigInfoComponentColors struct {
	SectionDefault     tcell.Color
	SectionGeneral     tcell.Color
	SectionSource      tcell.Color
	SectionCurve       tcell.Color
	SectionMap         tcell.Color
	SectionControlLoop tcell.Color
	FieldKey           tcell.Color
	ValueText          tcell.Color
	ValueNumber        tcell.Color
	ValueBool          tcell.Color
	ValuePath          tcell.Color
	ValueSpecial       tcell.Color
	// BarText is the color of the text on the filled part of a value shown as a bar, see txwidgets.ConfigInfoBar.
	BarText tcell.Color
}

type GraphsColors struct {
	Default tcell.Color

	XAxisValueLabelText       tcell.Color
	XAxisValueLabelBackground tcell.Color

	YAxisValueLabelText       tcell.Color
	YAxisValueLabelBackground tcell.Color

	// Fan
	Rpm              tcell.Color
	Pwm              tcell.Color
	CurrentPwmLine   tcell.Color
	CurrentRpmMarker tcell.Color
	HeatmapBase      tcell.Color

	// Curve
	Curve    tcell.Color
	CurveMin tcell.Color
	CurveMax tcell.Color
	// CurrentCurveMarker is the color of the marker of the current temperature and value on the shape of a curve.
	CurrentCurveMarker tcell.Color
	// CurveStep is the color of the steps of a linear curve and their labels on its shape.
	CurveStep tcell.Color
	// CurveInputs are the colors of the input curves of a function curve, used in turn.
	CurveInputs []tcell.Color
	// CurveInputAtMin is the color of an input curve of a function curve while it is at its lowest step.
	CurveInputAtMin tcell.Color

	// Sensor
	Sensor    tcell.Color
	SensorMin tcell.Color
	SensorMax tcell.Color
}

type LayoutColors struct {
	Border tcell.Color
	Title  tcell.Color
}

type ListsColors struct {
	Scrollbar ScrollbarColors
}

type ScrollbarColors struct {
	Bar               tcell.Color
	IndicatorInactive tcell.Color
	IndicatorActive   tcell.Color
	Background        tcell.Color
}

func CreateTitleText(text string) string {
	if len(text) <= 0 {
		return ""
	}
	titleText := fmt.Sprintf(" %s ", text)
	return titleText
}

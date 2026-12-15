package theme

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

var (
	PrimaryColor        = tcell.ColorDodgerBlue
	PrimaryVariantColor = tcell.ColorSteelBlue
	SecondaryColor      = tcell.ColorGreenYellow

	OnPrimaryColor = tcell.ColorWhite
	OnSecondary    = tcell.ColorBlack
)

var (
	Colors = Color{
		Header: HeaderColors{
			Name:           OnPrimaryColor,
			NameBackground: PrimaryColor,

			PageIndicator:           OnPrimaryColor,
			PageIndicatorBackground: tcell.ColorBlue,

			UpdateInterval:           OnPrimaryColor,
			UpdateIntervalBackground: PrimaryVariantColor,

			Version:           OnSecondary,
			VersionBackground: SecondaryColor,

			DisconnectedBadge:           OnPrimaryColor,
			DisconnectedBadgeBackground: tcell.ColorDarkRed,

			WarningBadge:           tcell.ColorBlack,
			WarningBadgeBackground: tcell.ColorYellow,
		},
		Dialog: DialogColors{
			Border: PrimaryVariantColor,
		},
		Layout: LayoutColors{
			Border: PrimaryVariantColor,
			Title:  tcell.ColorBlue,
		},
		Graph: GraphsColors{
			Default: tcell.ColorBlue,

			XAxisValueLabelText:       SecondaryColor,
			XAxisValueLabelBackground: OnSecondary,

			YAxisValueLabelText:       SecondaryColor,
			YAxisValueLabelBackground: OnSecondary,

			Rpm:              tcell.ColorBlue,
			Pwm:              PrimaryVariantColor,
			CurrentPwmLine:   PrimaryVariantColor,
			CurrentRpmMarker: SecondaryColor,
			HeatmapBase:      tcell.ColorGold,

			Curve:              tcell.ColorBlue,
			CurveMin:           tcell.ColorGray,
			CurveMax:           tcell.ColorGray,
			CurrentCurveMarker: SecondaryColor,
			CurveStep:          tcell.ColorSilver,
			CurveInputs: []tcell.Color{
				tcell.ColorDodgerBlue, tcell.ColorOrange, tcell.ColorMediumSeaGreen, tcell.ColorOrchid,
				tcell.ColorGold, tcell.ColorTomato, tcell.ColorTurquoise, tcell.ColorSilver,
			},
			CurveInputAtMin: tcell.ColorGray,

			Sensor:    tcell.ColorBlue,
			SensorMin: tcell.ColorGray,
			SensorMax: tcell.ColorRed,
		},
		List: ListsColors{
			Scrollbar: ScrollbarColors{
				Bar:               tcell.ColorBlue,
				IndicatorActive:   tcell.ColorBlue,
				IndicatorInactive: tcell.ColorGray,
				Background:        tcell.ColorBlack,
			},
		},
		ConfigInfoComponent: ConfigInfoComponentColors{
			SectionDefault:     tcell.ColorSteelBlue,
			SectionGeneral:     tcell.ColorSkyblue,
			SectionSource:      tcell.ColorMediumTurquoise,
			SectionCurve:       tcell.ColorMediumPurple,
			SectionMap:         tcell.ColorKhaki,
			SectionControlLoop: tcell.ColorLightSeaGreen,
			FieldKey:           tcell.ColorSilver,
			ValueText:          tcell.ColorWhite,
			ValueNumber:        tcell.ColorLightSkyBlue,
			ValueBool:          tcell.ColorMediumPurple,
			ValuePath:          tcell.ColorTan,
			ValueSpecial:       tcell.ColorDarkGray,
			BarText:            tcell.ColorBlack,
		},
		ShortcutMap: ShortcutMapColors{
			KeyCombo:           PrimaryColor,
			ViewKeyCombo:       tcell.ColorIsRGB | tcell.ColorValid | 0x6CB6E8,
			NavigationKeyCombo: tcell.ColorIsRGB | tcell.ColorValid | 0x8CC98C,
			GlobalKeyCombo:     tcell.ColorIsRGB | tcell.ColorValid | 0x9AA5B1,
			Name:               tcell.ColorLightGray,
			Separator:          PrimaryVariantColor,
		},
		// the same color as warning status messages in the header
		Warning: WarningColors{
			Title: tcell.ColorYellow,
			Text:  tcell.ColorYellow,
		},
	}

	Style = StyleStruct{
		Layout: LayoutStyle{
			TitleAlign:       tview.AlignCenter,
			DialogTitleAlign: tview.AlignCenter,
		},
	}
)

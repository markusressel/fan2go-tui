package graph

import "github.com/gdamore/tcell/v2"

type GraphSeriesLegend struct {
	text            string
	textFunc        func() string
	unit            string
	textColor       *tcell.Color
	backgroundColor *tcell.Color
	glyph           *rune
}

func NewGraphSeriesLegend(text string) *GraphSeriesLegend {
	return &GraphSeriesLegend{
		text: text,
	}
}

// WithTextFunc sets a function for the text of the legend, for a legend that shows current values. The graph calls it
// on each refresh. An empty result shows the text given to NewGraphSeriesLegend.
func (l *GraphSeriesLegend) WithTextFunc(text func() string) *GraphSeriesLegend {
	l.textFunc = text
	return l
}

func (l *GraphSeriesLegend) WithUnit(unit string) *GraphSeriesLegend {
	l.unit = unit
	return l
}

func (l *GraphSeriesLegend) WithTextColor(color tcell.Color) *GraphSeriesLegend {
	l.textColor = &color
	return l
}

func (l *GraphSeriesLegend) WithBackgroundColor(color tcell.Color) *GraphSeriesLegend {
	l.backgroundColor = &color
	return l
}

func (l *GraphSeriesLegend) WithGlyph(glyph rune) *GraphSeriesLegend {
	l.glyph = &glyph
	return l
}

func (l *GraphSeriesLegend) displayText() string {
	if l == nil {
		return ""
	}
	text := l.text
	if l.textFunc != nil {
		if current := l.textFunc(); current != "" {
			text = current
		}
	}
	if l.unit == "" {
		return text
	}
	return text + " (" + l.unit + ")"
}

package graph

import (
	"github.com/gdamore/tcell/v2"
)

// TextOverlay draws a text at the top left of the plot, nothing if the text is empty.
type TextOverlay struct {
	text func() string
}

func Text(text func() string) *TextOverlay {
	if text == nil {
		panic("text overlay requires a text function")
	}
	return &TextOverlay{text: text}
}

func (o *TextOverlay) draw(screen tcell.Screen, ctx OverlayRenderContext) {
	if ctx.Plot == nil {
		return
	}
	plotX, plotY, plotWidth, plotHeight := ctx.Plot.GetPlotRect()
	if plotHeight <= 0 {
		return
	}
	drawOverlayText(screen, o.text(), plotX, plotY, plotX, plotX+plotWidth, pickReadableTextColor(ctx.Background), ctx.Background)
}

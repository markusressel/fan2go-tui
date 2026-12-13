package graph

import (
	"github.com/gdamore/tcell/v2"
)

// noLabel is the start of a label that placeLabels leaves out.
const noLabel = -1

// LabeledXY is a point with a label drawn next to it.
type LabeledXY struct {
	XY
	Label string
}

// PointsOverlay draws a dot at each point and its label near it. Labels that do not fit are left
// out, see placeLabels; the dots are always drawn.
type PointsOverlay struct {
	points func() []LabeledXY
	color  tcell.Color
	rune   rune
}

func NewPointsOverlay(points func() []LabeledXY) *PointsOverlay {
	if points == nil {
		panic("points overlay requires a points function")
	}

	return &PointsOverlay{
		points: points,
		color:  tcell.ColorYellow,
		rune:   '●',
	}
}

// Points is a concise alias for NewPointsOverlay.
func Points(points func() []LabeledXY) *PointsOverlay {
	return NewPointsOverlay(points)
}

func (o *PointsOverlay) WithColor(color tcell.Color) *PointsOverlay {
	o.color = color
	return o
}

func (o *PointsOverlay) WithRune(r rune) *PointsOverlay {
	o.rune = r
	return o
}

// labelCell is the cell of a point, and the length of its label.
type labelCell struct {
	x, y  int
	label int
}

func (o *PointsOverlay) draw(screen tcell.Screen, ctx OverlayRenderContext) {
	if !hasValidXYOverlayContext(ctx) {
		return
	}

	plotX, plotY, width, height := ctx.Plot.GetPlotRect()
	if width <= 0 || height <= 0 {
		return
	}

	var labels []string
	var cells []labelCell
	for _, point := range o.points() {
		if !isFiniteXY(point.XY) {
			continue
		}
		xIndex := ctx.XValueToIndex(point.X)
		pointHeight := int(((point.Y - ctx.YMin) / (ctx.YMax - ctx.YMin)) * float64(height-1))
		if xIndex < 0 || xIndex >= width || pointHeight < 0 || pointHeight >= height {
			continue
		}
		cells = append(cells, labelCell{x: plotX + xIndex, y: plotY + height - 1 - pointHeight, label: len([]rune(point.Label))})
		labels = append(labels, point.Label)
	}

	style := tcell.StyleDefault.Background(ctx.Background).Foreground(o.color)
	for _, cell := range cells {
		_, combc, _, _ := screen.GetContent(cell.x, cell.y)
		screen.SetContent(cell.x, cell.y, o.rune, combc, style)
	}
	for i, pos := range placeLabels(cells, plotX, plotX+width, plotY) {
		if pos.x != noLabel {
			drawOverlayText(screen, labels[i], pos.x, pos.y, plotX, plotX+width, o.color, ctx.Background)
		}
	}
}

// labelPos is the start of a label: its first column and its row. x is noLabel for a label that is left out.
type labelPos struct {
	x, y int
}

// placeLabels returns the position of the label of each cell. A label goes top left of its dot, ending one column
// before it in the row above, so it does not touch the dot or the line through it. Else it goes left of the dot in
// its row, else right of it, both with one free column to the dot. It must lie within [minX, maxXExclusive) and at or
// below minY, cover no dot, and keep one free column to the labels placed before it. The labels are placed in the
// order of the cells, so the same cells give the same labels on every draw.
func placeLabels(cells []labelCell, minX int, maxXExclusive int, minY int) []labelPos {
	occupied := map[[2]int]bool{}
	for _, cell := range cells {
		occupied[[2]int{cell.x, cell.y}] = true
	}
	fits := func(pos labelPos, length int) bool {
		if pos.x < minX || pos.x+length > maxXExclusive || pos.y < minY {
			return false
		}
		for x := pos.x; x < pos.x+length; x++ {
			if occupied[[2]int{x, pos.y}] {
				return false
			}
		}
		return true
	}

	positions := make([]labelPos, len(cells))
	for i, cell := range cells {
		positions[i] = labelPos{x: noLabel}
		if cell.label == 0 {
			continue
		}
		for _, pos := range []labelPos{
			{x: cell.x - cell.label, y: cell.y - 1},
			{x: cell.x - cell.label - 1, y: cell.y},
			{x: cell.x + 2, y: cell.y},
		} {
			if !fits(pos, cell.label) {
				continue
			}
			positions[i] = pos
			for x := pos.x - 1; x <= pos.x+cell.label; x++ {
				occupied[[2]int{x, pos.y}] = true
			}
			break
		}
	}
	return positions
}

package graph

import (
	"image/color"
	"math"
	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"
)

const (
	plotInset  = 2
	tickLength = 5
	labelGap   = 4
)

type GraphStruct struct {
	xAxis, yAxis     *canvas.Line
	zeroGuide        *canvas.Line
	xTicks, yTicks   []*canvas.Line
	xLabels, yLabels []*canvas.Text
	captureGuides    []*canvas.Line
	captureLabels    []*canvas.Text
	lines            []*canvas.Line
	isolatedPoints   []*canvas.Circle
}

type plotBounds struct {
	left, top, right, bottom float32
}

type axisRange struct {
	yScale
	xLabelWidth      float32
	captureRowHeight float32
	bounds           plotBounds
}

func (a *axisRange) yPosition(value float64) float32 {
	fraction := (a.realizedMax - value) / (a.realizedMax - a.realizedMin)
	return a.bounds.top + float32(fraction*float64(a.bounds.bottom-a.bounds.top))
}

func (a *axisRange) xPosition(index, first, count int) float32 {
	if count <= 1 {
		return (a.bounds.left + a.bounds.right) / 2
	}
	fraction := float64(index-first) / float64(count-1)
	return a.bounds.left + float32(fraction*float64(a.bounds.right-a.bounds.left))
}

func (g *GraphStruct) Show(graphContainer *fyne.Container) {
	g.UpdateOverview(graphContainer, Overview{})
}

func (g *GraphStruct) Update(graphContainer *fyne.Container, data []float32) {
	var series Series
	for _, value := range data {
		series.Append(value)
	}
	g.UpdateOverview(graphContainer, series.Overview(int(graphContainer.Size().Width)))
}

func (g *GraphStruct) UpdateOverview(graphContainer *fyne.Container, data Overview) {
	g.UpdateComparison(graphContainer, data, Overview{})
}

// UpdateComparison draws up to two traces. Both overviews end at the same frame.
func (g *GraphStruct) UpdateComparison(graphContainer *fyne.Container, data, comparison Overview) {
	size := graphContainer.Size()
	if size.Width <= 0 || size.Height <= 0 {
		graphContainer.RemoveAll()
		return
	}
	axis := g.createAxisRange(size, data, comparison)
	if axis.bounds.left >= axis.bounds.right || axis.bounds.top >= axis.bounds.bottom {
		graphContainer.RemoveAll()
		return
	}
	foreground := theme.Color(theme.ColorNameForeground)
	primary := theme.Color(theme.ColorNamePrimary)
	secondary := theme.Color(theme.ColorNameSuccess)
	if color.RGBAModel.Convert(primary) == color.RGBAModel.Convert(secondary) {
		secondary = theme.Color(theme.ColorNameWarning)
	}
	labelColors := [2]color.Color{foreground, secondary}
	if len(comparison.points) > 0 {
		labelColors[0] = primary
	}
	g.addAxes(&axis, foreground)
	g.addXTicks(size, &axis, data.first, data.count, foreground)
	g.addYTicks(&axis, foreground)
	g.addCaptureMarks(size, &axis, data, comparison, labelColors)
	g.lines = nil
	g.isolatedPoints = nil
	g.addLines(&axis, data, data, primary)
	g.addLines(&axis, data, comparison, secondary)
	g.addGraphObjects(graphContainer)
}

func (g *GraphStruct) createAxisRange(size fyne.Size, data, comparison Overview) axisRange {
	yMin, yMax := math.Inf(1), math.Inf(-1)
	rows := 0
	for _, trace := range []Overview{data, comparison} {
		if len(trace.captures) > 0 {
			rows++
		}
		for _, point := range trace.points {
			yMin = min(yMin, float64(point.value))
			yMax = max(yMax, float64(point.value))
		}
	}
	if len(data.points)+len(comparison.points) == 0 {
		yMin, yMax = -10, 10
	}
	textSize := theme.TextSize()
	xLabel := fyne.MeasureText(strconv.Itoa(max(0, data.first+data.count-1)), textSize, fyne.TextStyle{})
	plotHeight := size.Height - 2*plotInset - 1.5*xLabel.Height - tickLength - labelGap
	rowHeight := xLabel.Height + labelGap
	if plotHeight < float32(rows+1)*rowHeight {
		rowHeight = 0
	}
	headerHeight := float32(rows) * rowHeight
	plotHeight -= headerHeight
	intervals := max(2, min(8, int(plotHeight/(xLabel.Height+labelGap))-1))
	axis := axisRange{
		yScale: newYScale(yMin, yMax, intervals), xLabelWidth: xLabel.Width, captureRowHeight: rowHeight,
	}
	var yLabelWidth, yLabelHeight float32
	for _, tick := range axis.yTicks {
		labelSize := fyne.MeasureText(tick.label, textSize, fyne.TextStyle{})
		yLabelWidth = max(yLabelWidth, labelSize.Width)
		yLabelHeight = max(yLabelHeight, labelSize.Height)
	}
	axis.bounds = plotBounds{
		left:   plotInset + max(yLabelWidth+tickLength+labelGap, xLabel.Width/2),
		top:    plotInset + headerHeight + yLabelHeight/2,
		right:  size.Width - plotInset - xLabel.Width/2,
		bottom: size.Height - plotInset - max(tickLength+labelGap+xLabel.Height, yLabelHeight/2),
	}
	return axis
}

func (g *GraphStruct) addAxes(axis *axisRange, foreground color.Color) {
	bounds := axis.bounds
	g.xAxis = &canvas.Line{
		StrokeWidth: 2, StrokeColor: foreground,
		Position1: fyne.NewPos(bounds.left, bounds.bottom),
		Position2: fyne.NewPos(bounds.right, bounds.bottom),
	}
	g.yAxis = &canvas.Line{
		StrokeWidth: 2, StrokeColor: foreground,
		Position1: fyne.NewPos(bounds.left, bounds.top),
		Position2: fyne.NewPos(bounds.left, bounds.bottom),
	}
	g.zeroGuide = nil
	if axis.realizedMin <= 0 && axis.realizedMax >= 0 {
		y := axis.yPosition(0)
		g.zeroGuide = &canvas.Line{
			StrokeWidth: 2, StrokeColor: foreground,
			Position1: fyne.NewPos(bounds.left, y),
			Position2: fyne.NewPos(bounds.right, y),
		}
	}
}

func (g *GraphStruct) addXTicks(size fyne.Size, axis *axisRange, first, count int, foreground color.Color) {
	g.xTicks = []*canvas.Line{}
	g.xLabels = []*canvas.Text{}
	bounds := axis.bounds
	spacing := max(50, axis.xLabelWidth+2*labelGap)
	labelSlots := min(count, 1+int((bounds.right-bounds.left)/spacing))
	previousLabelRight := float32(0)
	for slot := 0; slot < labelSlots; slot++ {
		index := first + int(math.Round(float64(slot)*float64(count-1)/float64(max(1, labelSlots-1))))
		x := axis.xPosition(index, first, count)
		label := canvas.NewText(strconv.Itoa(index), foreground)
		labelSize := label.MinSize()
		left := max(plotInset, min(x-labelSize.Width/2, size.Width-plotInset-labelSize.Width))
		if left+labelSize.Width > size.Width-plotInset || left < previousLabelRight {
			continue
		}
		label.Resize(labelSize)
		label.Move(fyne.NewPos(left, bounds.bottom+tickLength+labelGap))
		previousLabelRight = left + labelSize.Width + labelGap
		g.xLabels = append(g.xLabels, label)
		g.xTicks = append(g.xTicks, &canvas.Line{
			StrokeWidth: 2, StrokeColor: foreground,
			Position1: fyne.NewPos(x, bounds.bottom),
			Position2: fyne.NewPos(x, bounds.bottom+tickLength),
		})
	}
}

func (g *GraphStruct) addYTicks(axis *axisRange, foreground color.Color) {
	g.yLabels = []*canvas.Text{}
	g.yTicks = []*canvas.Line{}
	previousTop := float32(math.Inf(1))
	for _, tick := range axis.yTicks {
		yLabel := canvas.NewText(tick.label, foreground)
		labelSize := yLabel.MinSize()
		tickHeight := axis.yPosition(tick.value)
		top := tickHeight - labelSize.Height/2
		if top+labelSize.Height+labelGap > previousTop {
			continue
		}
		previousTop = top
		yLabel.Resize(labelSize)
		yLabel.Move(fyne.NewPos(axis.bounds.left-tickLength-labelGap-labelSize.Width, top))
		g.yTicks = append(g.yTicks, &canvas.Line{
			StrokeWidth: 2, StrokeColor: foreground,
			Position1: fyne.NewPos(axis.bounds.left-tickLength, tickHeight),
			Position2: fyne.NewPos(axis.bounds.left, tickHeight),
		})
		g.yLabels = append(g.yLabels, yLabel)
	}
}

func (g *GraphStruct) addCaptureMarks(size fyne.Size, axis *axisRange, data, comparison Overview, labelColors [2]color.Color) {
	g.captureGuides = nil
	g.captureLabels = nil
	guideColor := theme.Color(theme.ColorNameSeparator)
	guides := make(map[int]bool)
	y := float32(plotInset)
	for i, trace := range []Overview{data, comparison} {
		if len(trace.captures) == 0 {
			continue
		}
		offset := data.first + data.count - trace.first - trace.count
		previousLabelRight := axis.bounds.left
		for _, capture := range trace.captures {
			index := capture.index + offset
			x := axis.xPosition(max(index, data.first), data.first, data.count)
			if index > data.first && !guides[index] {
				previousX := axis.xPosition(index-1, data.first, data.count)
				divider := (previousX + x) / 2
				g.captureGuides = append(g.captureGuides, &canvas.Line{
					StrokeWidth: 1, StrokeColor: guideColor,
					Position1: fyne.NewPos(divider, axis.bounds.top),
					Position2: fyne.NewPos(divider, axis.bounds.bottom),
				})
				guides[index] = true
			}
			if axis.captureRowHeight == 0 {
				continue
			}
			label := canvas.NewText(capture.label, labelColors[i])
			labelSize := label.MinSize()
			left := min(x, size.Width-plotInset-labelSize.Width)
			if left < previousLabelRight {
				continue
			}
			label.Resize(labelSize)
			label.Move(fyne.NewPos(left, y))
			g.captureLabels = append(g.captureLabels, label)
			previousLabelRight = left + labelSize.Width + labelGap
		}
		y += axis.captureRowHeight
	}
}

func (g *GraphStruct) addLines(axis *axisRange, data, trace Overview, stroke color.Color) {
	offset := data.first + data.count - trace.first - trace.count
	start := 0
	for _, end := range trace.breaks {
		g.addTrace(axis, data, trace.points[start:end], offset, stroke)
		start = end
	}
	g.addTrace(axis, data, trace.points[start:], offset, stroke)
}

func (g *GraphStruct) addTrace(axis *axisRange, data Overview, points []plotPoint, offset int, stroke color.Color) {
	if len(points) == 1 {
		point := points[0]
		radius := min(2.5, (axis.bounds.right-axis.bounds.left)/2, (axis.bounds.bottom-axis.bounds.top)/2)
		marker := canvas.NewCircle(stroke)
		marker.Resize(fyne.NewSize(2*radius, 2*radius))
		marker.Move(fyne.NewPos(axis.xPosition(point.index+offset, data.first, data.count)-radius, axis.yPosition(float64(point.value))-radius))
		g.isolatedPoints = append(g.isolatedPoints, marker)
		return
	}
	for i := 1; i < len(points); i++ {
		previous, current := points[i-1], points[i]
		line := &canvas.Line{}
		line.Position1 = fyne.NewPos(axis.xPosition(previous.index+offset, data.first, data.count), axis.yPosition(float64(previous.value)))
		line.Position2 = fyne.NewPos(axis.xPosition(current.index+offset, data.first, data.count), axis.yPosition(float64(current.value)))
		line.StrokeColor = stroke
		line.StrokeWidth = 1
		g.lines = append(g.lines, line)
	}
}

func (g *GraphStruct) addGraphObjects(graphContainer *fyne.Container) {
	graphContainer.RemoveAll()
	// Draw the axes and zero guide first so the trace stays visible over them.
	graphContainer.Objects = append(graphContainer.Objects, g.xAxis, g.yAxis)
	if g.zeroGuide != nil {
		graphContainer.Objects = append(graphContainer.Objects, g.zeroGuide)
	}
	for _, xTick := range g.xTicks {
		graphContainer.Objects = append(graphContainer.Objects, xTick)
	}
	for _, xLabel := range g.xLabels {
		graphContainer.Objects = append(graphContainer.Objects, xLabel)
	}
	for _, yTick := range g.yTicks {
		graphContainer.Objects = append(graphContainer.Objects, yTick)
	}
	for _, yLabel := range g.yLabels {
		graphContainer.Objects = append(graphContainer.Objects, yLabel)
	}
	for _, guide := range g.captureGuides {
		graphContainer.Objects = append(graphContainer.Objects, guide)
	}
	for _, label := range g.captureLabels {
		graphContainer.Objects = append(graphContainer.Objects, label)
	}
	for _, line := range g.lines {
		graphContainer.Objects = append(graphContainer.Objects, line)
	}
	for _, point := range g.isolatedPoints {
		graphContainer.Objects = append(graphContainer.Objects, point)
	}
}

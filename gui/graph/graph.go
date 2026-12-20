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
	lines            []*canvas.Line
	singlePoint      *canvas.Circle
}

type plotBounds struct {
	left, top, right, bottom float32
}

type axisRange struct {
	realizedMin float64
	realizedMax float64
	numTicks    int
	tickMin     float64
	tickMax     float64
	xLabelWidth float32
	bounds      plotBounds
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

func (a *axisRange) yTick(index int) (float64, string) {
	if a.numTicks == 1 {
		return a.tickMin, strconv.FormatFloat(a.tickMin, 'g', -1, 32)
	}
	fraction := float64(index) / float64(a.numTicks-1)
	value := a.tickMin + fraction*(a.tickMax-a.tickMin)
	return value, strconv.FormatFloat(math.Round(value), 'f', 0, 64)
}

func (g *GraphStruct) Show(graphContainer *fyne.Container) {
	g.UpdateOverview(graphContainer, Overview{})
}

func (g *GraphStruct) Update(graphContainer *fyne.Container, data []float32) {
	series := Series{samples: data}
	g.UpdateOverview(graphContainer, series.Overview(int(graphContainer.Size().Width)))
}

func (g *GraphStruct) UpdateOverview(graphContainer *fyne.Container, data Overview) {
	size := graphContainer.Size()
	if size.Width <= 0 || size.Height <= 0 {
		graphContainer.RemoveAll()
		return
	}
	axis := g.createAxisRange(size, data)
	if axis.bounds.left >= axis.bounds.right || axis.bounds.top >= axis.bounds.bottom {
		graphContainer.RemoveAll()
		return
	}
	foreground := theme.Color(theme.ColorNameForeground)
	primary := theme.Color(theme.ColorNamePrimary)
	g.addAxes(&axis, foreground)
	g.addXTicks(size, &axis, data.first, data.count, foreground)
	g.addYTicks(&axis, foreground)
	g.addLines(&axis, data, primary)
	g.addGraphObjects(graphContainer)
}

func (g *GraphStruct) createAxisRange(size fyne.Size, data Overview) axisRange {
	yMin, yMax := -10.0, 10.0
	if len(data.points) != 0 {
		yMin, yMax = float64(data.points[0].value), float64(data.points[0].value)
		for _, point := range data.points[1:] {
			yMin = min(yMin, float64(point.value))
			yMax = max(yMax, float64(point.value))
		}
	}
	span := yMax - yMin
	tickSize := 1.0
	for span/tickSize > 10 {
		tickSize *= 10
	}
	padding := tickSize / 2
	if span == 0 {
		// Scale the padding with large constants so the bounds stay distinct.
		padding = max(padding, math.Abs(yMin)*0.01)
	}

	axis := axisRange{
		realizedMin: yMin - padding,
		realizedMax: yMax + padding,
		numTicks:    int(math.Round(span/tickSize)) + 1,
		tickMin:     math.Round(yMin/tickSize) * tickSize,
		tickMax:     math.Round(yMax/tickSize) * tickSize,
	}
	if axis.numTicks == 1 {
		axis.tickMin = yMin + span/2
		axis.tickMax = axis.tickMin
	}
	textSize := theme.TextSize()
	var yLabelWidth, yLabelHeight float32
	for i := 0; i < axis.numTicks; i++ {
		_, label := axis.yTick(i)
		labelSize := fyne.MeasureText(label, textSize, fyne.TextStyle{})
		yLabelWidth = max(yLabelWidth, labelSize.Width)
		yLabelHeight = max(yLabelHeight, labelSize.Height)
	}
	xLabel := fyne.MeasureText(strconv.Itoa(max(0, data.first+data.count-1)), textSize, fyne.TextStyle{})
	axis.xLabelWidth = xLabel.Width
	axis.bounds = plotBounds{
		left:   plotInset + max(yLabelWidth+tickLength+labelGap, xLabel.Width/2),
		top:    plotInset + yLabelHeight/2,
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
	for index := 0; index < axis.numTicks; index++ {
		yTick := &canvas.Line{}
		yValue, label := axis.yTick(index)
		yLabel := canvas.NewText(label, foreground)
		labelSize := yLabel.MinSize()
		yLabel.Resize(labelSize)
		tickHeight := axis.yPosition(yValue)
		yLabel.Move(fyne.NewPos(axis.bounds.left-tickLength-labelGap-labelSize.Width, tickHeight-labelSize.Height/2))
		yTick.Position1 = fyne.NewPos(axis.bounds.left-tickLength, tickHeight)
		yTick.Position2 = fyne.NewPos(axis.bounds.left, tickHeight)
		yTick.StrokeColor = foreground
		yTick.StrokeWidth = 2
		g.yTicks = append(g.yTicks, yTick)
		g.yLabels = append(g.yLabels, yLabel)
	}
}

func (g *GraphStruct) addLines(axis *axisRange, data Overview, primary color.Color) {
	g.lines = []*canvas.Line{}
	g.singlePoint = nil
	if len(data.points) == 1 {
		point := data.points[0]
		radius := min(2.5, (axis.bounds.right-axis.bounds.left)/2, (axis.bounds.bottom-axis.bounds.top)/2)
		g.singlePoint = canvas.NewCircle(primary)
		g.singlePoint.Resize(fyne.NewSize(2*radius, 2*radius))
		g.singlePoint.Move(fyne.NewPos(axis.xPosition(point.index, data.first, data.count)-radius, axis.yPosition(float64(point.value))-radius))
		return
	}
	for i := 1; i < len(data.points); i++ {
		previous, current := data.points[i-1], data.points[i]
		line := &canvas.Line{}
		line.Position1 = fyne.NewPos(axis.xPosition(previous.index, data.first, data.count), axis.yPosition(float64(previous.value)))
		line.Position2 = fyne.NewPos(axis.xPosition(current.index, data.first, data.count), axis.yPosition(float64(current.value)))
		line.StrokeColor = primary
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
	for _, line := range g.lines {
		graphContainer.Objects = append(graphContainer.Objects, line)
	}
	if g.singlePoint != nil {
		graphContainer.Objects = append(graphContainer.Objects, g.singlePoint)
	}
}

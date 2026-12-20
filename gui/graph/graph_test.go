package graph

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
)

func TestUpdateDrawsConstantYAxis(t *testing.T) {
	test.NewTempApp(t)
	for _, tc := range []struct {
		name  string
		data  []float32
		label string
	}{
		{"first sample", []float32{8}, "8"},
		{"zero", []float32{0, 0}, "0"},
		{"negative fraction", []float32{-0.1, -0.1}, "-0.1"},
		{"large value", []float32{math.MaxFloat32, math.MaxFloat32}, "3.4028235e+38"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			size := fyne.NewSize(360, 240)
			plot := container.NewWithoutLayout()
			plot.Resize(size)
			g := &GraphStruct{}
			g.Update(plot, tc.data)

			if len(g.yTicks) != 1 || len(g.yLabels) != 1 {
				t.Fatalf("got %d ticks and %d labels, want one each", len(g.yTicks), len(g.yLabels))
			}
			label := g.yLabels[0]
			if label.Text != tc.label {
				t.Errorf("Y-axis label = %q, want %q", label.Text, tc.label)
			}
			center := (g.yAxis.Position1.Y + g.yAxis.Position2.Y) / 2
			checkCenter := func(name string, position float32) {
				t.Helper()
				if !(math.Abs(float64(position-center)) < 0.01) {
					t.Errorf("%s Y position = %v, want %v", name, position, center)
				}
			}
			checkCenter("tick", g.yTicks[0].Position1.Y)
			checkCenter("label", label.Position().Y+label.MinSize().Height/2)
			if len(g.lines) != len(tc.data)-1 {
				t.Fatalf("got %d data lines for %d samples", len(g.lines), len(tc.data))
			}
			guide := g.xAxis
			if tc.data[0] == 0 {
				if g.zeroGuide == nil {
					t.Fatal("expected a guide at zero")
				}
				guide = g.zeroGuide
				checkCenter("zero guide", guide.Position1.Y)
			}
			for _, line := range g.lines {
				checkCenter("line start", line.Position1.Y)
				checkCenter("line end", line.Position2.Y)
				axisIndex := slices.Index(plot.Objects, fyne.CanvasObject(guide))
				lineIndex := slices.Index(plot.Objects, fyne.CanvasObject(line))
				if axisIndex < 0 || lineIndex <= axisIndex {
					t.Error("expected the trace to be drawn over the axis and zero guide")
				}
			}
		})
	}
}

func TestUpdateKeepsLabelsAndTraceInsidePlot(t *testing.T) {
	test.NewTempApp(t)
	for _, tc := range []struct {
		name    string
		samples []float32
	}{
		{"positive", []float32{10, 12, 11, 13}},
		{"negative", []float32{-12, -9, -10, -8}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plot := container.NewWithoutLayout()
			g := &GraphStruct{}
			for _, size := range []fyne.Size{fyne.NewSize(360, 240), fyne.NewSize(120, 110)} {
				plot.Resize(size)
				g.Update(plot, tc.samples)
				if g.zeroGuide != nil {
					t.Fatal("zero guide should be absent when zero is outside the plot")
				}
				if len(g.xLabels) < 2 || g.xLabels[0].Text != "0" || g.xLabels[len(g.xLabels)-1].Text != "3" {
					t.Fatalf("expected first and last sample labels at %v", size)
				}
				bottom := g.xAxis.Position1.Y
				for _, label := range g.xLabels {
					pos, labelSize := label.Position(), label.MinSize()
					if pos.X < 0 || pos.X+labelSize.Width > size.Width || pos.Y <= bottom || pos.Y+labelSize.Height > size.Height {
						t.Errorf("sample label %q at %v with size %v is outside the label gutter at %v", label.Text, pos, labelSize, size)
					}
				}
				left, top, right := g.yAxis.Position1.X, g.yAxis.Position1.Y, g.xAxis.Position2.X
				if len(g.lines) != len(tc.samples)-1 {
					t.Fatalf("got %d segments for %d samples", len(g.lines), len(tc.samples))
				}
				if first, last := g.lines[0].Position1.X, g.lines[len(g.lines)-1].Position2.X; first != left || last != right || right >= size.Width {
					t.Errorf("trace runs from %v to %v, want inset edges %v and %v at width %v", first, last, left, right, size.Width)
				}
				for _, line := range g.lines {
					for _, point := range []fyne.Position{line.Position1, line.Position2} {
						if !(left <= point.X && point.X <= right && top <= point.Y && point.Y <= bottom) {
							t.Errorf("trace point %v is outside the plot at %v", point, size)
						}
					}
				}
			}
		})
	}
}

func TestUpdateDrawsDistinctFractionalYTicks(t *testing.T) {
	test.NewTempApp(t)
	for _, tc := range []struct {
		name string
		data []float32
	}{
		{"positive fractions", []float32{20.6, 21.2}},
		{"negative fractions", []float32{-3.10, -3.04}},
		{"across zero", []float32{-0.003, 0.004}},
		{"very small values", []float32{3.5e-8, 4.2e-8}},
		{"large varying values", []float32{9.9e8, 1.23e9}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plot := container.NewWithoutLayout()
			g := &GraphStruct{}
			for _, size := range []fyne.Size{fyne.NewSize(360, 240), fyne.NewSize(140, 110)} {
				plot.Resize(size)
				g.Update(plot, tc.data)
				if len(g.yTicks) != len(g.yLabels) || len(g.yLabels) < 2 {
					t.Fatalf("got %d ticks and %d labels at %v, want at least two labeled ticks", len(g.yTicks), len(g.yLabels), size)
				}
				previousValue := math.Inf(-1)
				previousTop := size.Height
				fractional := false
				for i, label := range g.yLabels {
					value, err := strconv.ParseFloat(label.Text, 64)
					if err != nil || !(value > previousValue) {
						t.Errorf("Y tick %q follows %g at %v, want strictly increasing labels", label.Text, previousValue, size)
					}
					previousValue = value
					fractional = fractional || strings.ContainsAny(label.Text, ".e")
					pos := label.Position()
					labelSize := label.MinSize()
					if pos.X < 0 || pos.X+labelSize.Width > size.Width || pos.Y < 0 || pos.Y+labelSize.Height > previousTop {
						t.Errorf("Y label %q overlaps or extends beyond the plot at %v", label.Text, size)
					}
					previousTop = pos.Y
					if i > 0 && g.yTicks[i-1].Position1.Y <= g.yTicks[i].Position1.Y {
						t.Errorf("Y tick %q overlaps the previous tick at %v", label.Text, size)
					}
				}
				if !fractional {
					t.Errorf("expected fractional precision at %v", size)
				}
			}
		})
	}
}

func TestCaptureBoundariesRemainVisibleWhenDownsampled(t *testing.T) {
	test.NewTempApp(t)
	const boundary, total = 3073, 8192
	var series Series
	series.BeginCapture("Temperature")
	for i := 0; i < boundary; i++ {
		series.Append(1)
	}
	series.BeginCapture("Ramp")
	for i := boundary; i < total; i++ {
		series.Append(10)
	}
	series.BeginCapture("No samples")
	plot := container.NewWithoutLayout()
	plot.Resize(fyne.NewSize(480, 240))
	g := &GraphStruct{}
	for _, columns := range []int{1, 17, 480} {
		view := series.Overview(columns)
		g.UpdateOverview(plot, view)
		if len(g.captureGuides) != 1 || len(g.captureLabels) != 2 || g.captureLabels[0].Text != "Temperature" || g.captureLabels[1].Text != "Ramp" {
			t.Fatalf("at %d columns, expected both signal names and one capture divider", columns)
		}
		if !slices.Contains(view.points, plotPoint{boundary - 1, 1}) || !slices.Contains(view.points, plotPoint{boundary, 10}) {
			t.Fatalf("at %d columns, missing points next to the boundary", columns)
		}
		x := g.captureGuides[0].Position1.X
		var left, right bool
		for _, line := range g.lines {
			if line.Position2.X < x {
				left = true
			} else if line.Position1.X > x {
				right = true
			} else {
				t.Errorf("at %d columns, trace crossed the divider at X=%v", columns, x)
			}
		}
		if !left || !right {
			t.Errorf("at %d columns, expected a trace on each side of the divider", columns)
		}
	}

	// A window beginning inside the second capture still shows its signal name.
	g.UpdateOverview(plot, series.LatestOverview(1, total-boundary-50))
	if len(g.captureGuides) != 0 || len(g.captureLabels) != 1 || g.captureLabels[0].Text != "Ramp" || len(g.lines) == 0 {
		t.Fatal("latest samples should show only the visible Ramp trace and its label")
	}
}

func TestSingleSampleCapturesDrawIsolatedPoints(t *testing.T) {
	test.NewTempApp(t)
	var series Series
	for _, value := range []float32{-1, 1} {
		series.BeginCapture("Ramp")
		series.Append(value)
	}
	plot := container.NewWithoutLayout()
	plot.Resize(fyne.NewSize(320, 160))
	g := &GraphStruct{}
	g.UpdateOverview(plot, series.Overview(1))
	if len(g.lines) != 0 || len(g.isolatedPoints) != 2 || len(g.captureGuides) != 1 {
		t.Fatal("expected two separate points and a divider for two one-sample captures of the same signal")
	}
}

func TestComparisonBreaksOnlyTheMissingTraceAtEachFrame(t *testing.T) {
	app := test.NewTempApp(t)
	app.Settings().SetTheme(theme.LightTheme())
	const warmup, count = 1500, 8192
	const primaryGap, secondGap = 2401, 5201
	var primary, secondary Series
	primary.BeginCapture("Warmup")
	for range warmup {
		primary.Append(4)
	}
	primary.BeginCapture("Ramp")
	secondary.BeginCapture("Noise")
	for i := range count {
		if i == primaryGap {
			primary.AppendGap()
		} else {
			primary.Append(4)
		}
		if i == secondGap {
			secondary.AppendGap()
		} else {
			secondary.Append(10)
		}
	}
	plot := container.NewWithoutLayout()
	plot.Resize(fyne.NewSize(480, 240))
	g := &GraphStruct{}
	for _, tc := range []struct{ columns, latest int }{{1, 0}, {40, 0}, {1, 6000}} {
		view := primary.LatestOverview(tc.columns, tc.latest)
		comparison := secondary.LatestOverview(tc.columns, tc.latest)
		g.UpdateComparison(plot, view, comparison)
		if len(g.lines) > 12*tc.columns+10 {
			t.Fatalf("at %+v, drew %d lines for the two traces", tc, len(g.lines))
		}
		if tc.latest == 0 && len(g.captureGuides) != 1 {
			t.Fatalf("at %+v, expected one shared divider for the comparison capture", tc)
		}
		axis := g.createAxisRange(plot.Size(), view, comparison)
		gaps := [2]float32{
			axis.xPosition(warmup+primaryGap, view.first, view.count),
			axis.xPosition(warmup+secondGap, view.first, view.count),
		}
		var crossedOther [2]bool
		for _, line := range g.lines {
			i := 0
			if line.StrokeColor == theme.Color(theme.ColorNameSuccess) {
				i = 1
			}
			if line.Position1.X <= gaps[i] && gaps[i] <= line.Position2.X {
				t.Errorf("at %+v, trace %d crossed its own gap", tc, i+1)
			}
			if line.Position1.X <= gaps[1-i] && gaps[1-i] <= line.Position2.X {
				crossedOther[i] = true
			}
		}
		if !crossedOther[0] || !crossedOther[1] {
			t.Errorf("at %+v, missing continuous readings opposite the gaps: %v", tc, crossedOther)
		}
	}
}

func TestUpdateExpandsYAxisAsSamplesVary(t *testing.T) {
	test.NewTempApp(t)
	plot := container.NewWithoutLayout()
	plot.Resize(fyne.NewSize(360, 240))
	g := &GraphStruct{}
	g.Update(plot, []float32{0, 0.25})
	if len(g.yLabels) < 2 || g.yLabels[len(g.yLabels)-1].Text != "0.25" {
		t.Fatal("expected distinct ticks across the narrow range")
	}
	g.Update(plot, []float32{0, 0.25, 2})
	last := len(g.yLabels) - 1
	if last < 1 || g.yLabels[0].Text != "0" || g.yLabels[last].Text != "2" {
		t.Fatal("expected ticks from 0 to 2 once the data range expands")
	}
	if !(g.yTicks[0].Position1.Y > g.yTicks[last].Position1.Y) {
		t.Error("expected higher values to appear above lower values")
	}
}

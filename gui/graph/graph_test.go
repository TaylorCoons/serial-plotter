package graph

import (
	"math"
	"slices"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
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

func TestUpdateExpandsYAxisAsSamplesVary(t *testing.T) {
	test.NewTempApp(t)
	plot := container.NewWithoutLayout()
	plot.Resize(fyne.NewSize(360, 240))
	g := &GraphStruct{}
	g.Update(plot, []float32{0, 0.25})
	if len(g.yLabels) != 1 || g.yLabels[0].Text != "0.125" {
		t.Fatal("expected a single tick at the center of the narrow range")
	}

	g.Update(plot, []float32{0, 0.25, 2})
	if len(g.yLabels) != 3 || g.yLabels[0].Text != "0" || g.yLabels[2].Text != "2" {
		t.Fatal("expected ticks from 0 to 2 once the data range expands")
	}
	if !(g.yTicks[0].Position1.Y > g.yTicks[2].Position1.Y) {
		t.Error("expected higher values to appear above lower values")
	}
}

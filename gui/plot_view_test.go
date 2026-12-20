package gui

import (
	"bytes"
	"math"
	"slices"
	"strconv"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestLatestSamplesRescalesAndKeepsFullExport(t *testing.T) {
	const total = 100_003
	state := appState{app: test.NewTempApp(t)}
	for i := 0; i < total; i++ {
		value := float32(0)
		switch i {
		case total - 1001:
			value = 10_000
		case total - 47:
			value = 5
		case total - 8:
			value = -4
		}
		state.data.Append(value)
		state.sampleElapsed = append(state.sampleElapsed, time.Duration(i)*time.Millisecond)
	}
	plot := container.NewWithoutLayout()
	plot.Resize(fyne.NewSize(480, 240))
	redraw := state.setupGraph(plot)
	controls := state.plotViewOptions(redraw)
	view := controls.Objects[0].(*widget.Select)
	count := controls.Objects[1].(*fyne.Container).Objects[0].(*widget.Entry)

	checkAxes := func(first, last string, highestSample float64) {
		t.Helper()
		var xLabels, yLabels []string
		bottom := plot.Objects[0].(*canvas.Line).Position1.Y
		for _, obj := range plot.Objects {
			if label, ok := obj.(*canvas.Text); ok {
				if label.Position().Y > bottom {
					xLabels = append(xLabels, label.Text)
				} else {
					yLabels = append(yLabels, label.Text)
				}
			}
		}
		if len(xLabels) == 0 || xLabels[0] != first || xLabels[len(xLabels)-1] != last {
			t.Errorf("X-axis labels %v, want endpoints %s and %s", xLabels, first, last)
		}
		highestTick := math.Inf(-1)
		for _, label := range yLabels {
			value, err := strconv.ParseFloat(label, 64)
			if err != nil {
				t.Fatal(err)
			}
			highestTick = max(highestTick, value)
		}
		if highestTick < highestSample || highestTick > 2*highestSample {
			t.Errorf("Y-axis labels %v, want range scaled to %g", yLabels, highestSample)
		}
	}
	checkAxes("0", "100002", 10_000)
	view.SetSelected("Latest samples")
	checkAxes("99003", "100002", 5)
	count.SetText("100")
	checkAxes("99903", "100002", 5)
	count.SetText("0")
	if err := count.Validate(); err == nil {
		t.Error("zero sample count passed validation")
	}
	checkAxes("99903", "100002", 5)

	var output bytes.Buffer
	if err := exportDataToCSV(state.csvSnapshot(true), &output); err != nil {
		t.Fatal(err)
	}
	if lines := bytes.Count(output.Bytes(), []byte{'\n'}); lines != total+1 || !bytes.Contains(output.Bytes(), []byte("99002,10000,99.002\n")) {
		t.Fatalf("CSV exported %d samples or dropped the early spike", lines-1)
	}

	state.data.Append(6)
	state.sampleElapsed = append(state.sampleElapsed, total*time.Millisecond)
	redraw()
	checkAxes("99904", "100003", 6)
	count.SetText("1")
	checkAxes("100003", "100003", 6)
	if !slices.ContainsFunc(plot.Objects, func(obj fyne.CanvasObject) bool {
		_, ok := obj.(*canvas.Circle)
		return ok
	}) {
		t.Error("expected a visible point for the one-sample window")
	}
	view.SetSelected("Full capture")
	checkAxes("0", "100003", 10_000)
}

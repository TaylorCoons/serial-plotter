package gui

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"strconv"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"github.com/taylorcoons/serial-plotter/gui/graph"
)

func TestLongCaptureFitsPlotAndExportsFullSnapshot(t *testing.T) {
	const count = 100_000
	const peak, dip = 37_503, count - 13
	state := appState{app: test.NewTempApp(t)}
	for i := 0; i < count; i++ {
		value := float32(0)
		if i == peak {
			value = 100
		} else if i == dip {
			value = -100
		}
		state.data.Append(value)
	}
	plot := container.NewWithoutLayout()
	pane := container.New(graphLayout{redraw: state.setupGraph(plot)}, plot)
	checkTrace := func(width float32) int {
		t.Helper()
		const height = 240
		pane.Resize(fyne.NewSize(width, height))
		segments := 0
		top, bottom := float32(height), float32(0)
		var plotTop, plotBottom float32
		for _, obj := range plot.Objects {
			line, ok := obj.(*canvas.Line)
			if !ok {
				continue
			}
			if line.StrokeWidth == 1 {
				segments++
				top = min(top, line.Position1.Y, line.Position2.Y)
				bottom = max(bottom, line.Position1.Y, line.Position2.Y)
			} else if line.Position1.X == line.Position2.X {
				// The Y axis is the longest vertical marking. Sample ticks are shorter.
				low, high := min(line.Position1.Y, line.Position2.Y), max(line.Position1.Y, line.Position2.Y)
				if high-low > plotBottom-plotTop {
					plotTop, plotBottom = low, high
				}
			}
		}
		if segments == 0 || segments > 2*int(width)+1 {
			t.Fatalf("got %d segments at a width of %v", segments, width)
		}
		plotHeight := plotBottom - plotTop
		if plotHeight <= 0 || top < plotTop || bottom > plotBottom || top >= plotTop+plotHeight/4 || bottom <= plotBottom-plotHeight/4 {
			t.Fatalf("trace Y range %.1f to %.1f did not show the peak and dip within plot bounds %.1f to %.1f", top, bottom, plotTop, plotBottom)
		}
		return segments
	}
	if narrow, wide := checkTrace(120), checkTrace(480); wide <= narrow {
		t.Fatalf("expected more detail as the idle plot widens, got %d then %d segments", narrow, wide)
	}

	// Save takes a read-only prefix. Later samples and Clear must not change it.
	snapshot := state.csvSnapshot(false)
	state.data.Append(99)
	state.data = graph.Series{}
	state.data.Append(12)
	var output bytes.Buffer
	if err := exportDataToCSV(snapshot, &output); err != nil {
		t.Fatal(err)
	}
	reader := csv.NewReader(&output)
	reader.ReuseRecord = true
	if header, err := reader.Read(); err != nil || header[0] != "index" || header[1] != "value" {
		t.Fatalf("unexpected CSV header %v, %v", header, err)
	}
	for i := 0; i < count; i++ {
		row, err := reader.Read()
		want := "0"
		if i == peak {
			want = "100"
		} else if i == dip {
			want = "-100"
		}
		if err != nil || row[0] != strconv.Itoa(i) || row[1] != want {
			t.Fatalf("CSV row %d = %v, %v; want value %s", i, row, err, want)
		}
	}
	if _, err := reader.Read(); !errors.Is(err, io.EOF) {
		t.Fatalf("expected EOF after %d samples, got %v", count, err)
	}
}

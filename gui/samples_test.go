package gui

import (
	"bytes"
	"context"
	"slices"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"github.com/taylorcoons/serial-plotter/transformers/sma"
)

func TestCollectionResetsMovingAverageAndPreservesElapsedTime(t *testing.T) {
	state := appState{app: test.NewTempApp(t), transform: sma.New(3)}
	samples := make(chan capturedSample)
	clearPlot := make(chan struct{})
	captureStarts := make(chan string)
	redraw := make(chan struct{}, 1)
	done := make(chan struct{})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer func() {
		cancel()
		<-done
	}()
	go func() {
		defer close(done)
		state.collectSamples(ctx, samples, clearPlot, captureStarts, func() {
			select {
			case redraw <- struct{}{}:
			default:
			}
		})
	}()

	arrival := time.Unix(100, 0)
	send := func(delay time.Duration, value float32) {
		t.Helper()
		arrival = arrival.Add(delay)
		select {
		case samples <- capturedSample{value: value, receivedAt: arrival}:
		case <-ctx.Done():
			t.Fatal("timed out sending a sample")
		}
	}
	start := func(label string) {
		t.Helper()
		select {
		case captureStarts <- label:
		case <-ctx.Done():
			t.Fatal("timed out starting a capture")
		}
	}
	checkPlot := func(want []float32) {
		t.Helper()
		for {
			state.dataMutex.RLock()
			got := state.data.Samples()
			state.dataMutex.RUnlock()
			if slices.Equal(got, want) {
				return
			}
			select {
			case <-redraw:
			case <-ctx.Done():
				t.Fatalf("plot has %v, want %v", got, want)
			}
		}
	}
	plot := container.NewWithoutLayout()
	plot.Resize(fyne.NewSize(480, 240))
	redrawPlot := state.setupGraph(plot)
	checkCaptureLabels := func(want ...string) {
		t.Helper()
		redrawPlot()
		axisTop := plot.Objects[1].(*canvas.Line).Position1.Y
		var labels []string
		for _, object := range plot.Objects {
			if label, ok := object.(*canvas.Text); ok && label.Position().Y+label.Size().Height < axisTop {
				labels = append(labels, label.Text)
			}
		}
		if !slices.Equal(labels, want) {
			t.Errorf("trace labels = %v, want %v", labels, want)
		}
	}

	start("Temperature")
	send(0, 9)
	send(125*time.Millisecond, 3)
	start("Empty capture")
	start("Ramp")
	send(2*time.Second, 30)
	send(375*time.Millisecond, 6)
	checkPlot([]float32{9, 6, 30, 18})
	checkCaptureLabels("Temperature", "Ramp")
	snapshot := state.csvSnapshot(true)
	send(time.Millisecond, 0)

	select {
	case clearPlot <- struct{}{}:
	case <-ctx.Done():
		t.Fatal("timed out clearing the plot")
	}
	send(10*time.Second, -5)
	send(50*time.Millisecond, -3)
	checkPlot([]float32{-5, -4})
	checkCaptureLabels("Ramp")
	checkCSV := func(data csvData, want string) {
		t.Helper()
		var out bytes.Buffer
		if err := exportDataToCSV(data, &out); err != nil || out.String() != want {
			t.Errorf("CSV = %q, %v; want %q", out.String(), err, want)
		}
	}
	checkCSV(snapshot, "index,value,elapsed_s\n0,9,0\n1,6,0.125\n2,30,2.125\n3,18,2.5\n")
	checkCSV(state.csvSnapshot(true), "index,value,elapsed_s\n0,-5,0\n1,-4,0.05\n")
	checkCSV(state.csvSnapshot(false), "index,value\n0,-5\n1,-4\n")
}

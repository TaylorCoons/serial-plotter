package gui

import (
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

func TestMovingAverageResetsOnCaptureStartAndClear(t *testing.T) {
	state := appState{app: test.NewTempApp(t), transform: sma.New(3)}
	samples := make(chan float32)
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

	send := func(values ...float32) {
		t.Helper()
		for _, value := range values {
			select {
			case samples <- value:
			case <-ctx.Done():
				t.Fatal("timed out sending a sample")
			}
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
	send(9, 3)
	start("Empty capture")
	start("Ramp")
	send(30, 6)
	checkPlot([]float32{9, 6, 30, 18})
	checkCaptureLabels("Temperature", "Ramp")

	select {
	case clearPlot <- struct{}{}:
	case <-ctx.Done():
		t.Fatal("timed out clearing the plot")
	}
	send(-5, -3)
	checkPlot([]float32{-5, -4})
	checkCaptureLabels("Ramp")
}

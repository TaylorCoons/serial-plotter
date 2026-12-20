package gui

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"github.com/taylorcoons/serial-plotter/datasources/serial"
	"github.com/taylorcoons/serial-plotter/transformers/sma"
)

func TestCollectionResetsMovingAverageAndPreservesElapsedTime(t *testing.T) {
	state := appState{app: test.NewTempApp(t), transform: sma.New(3)}
	samples := make(chan capturedSample)
	clearPlot := make(chan struct{})
	captureStarts := make(chan captureSelection)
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
		case captureStarts <- captureSelection{primary: label}:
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

type frameTestSource struct {
	captureTestSource
	frames []serial.Frame
}

func (s *frameTestSource) ReadFrame() (serial.Frame, error) {
	if len(s.frames) == 0 {
		return serial.Frame{}, io.EOF
	}
	frame := s.frames[0]
	s.frames = s.frames[1:]
	return frame, nil
}

func TestComparisonExportsAlignedFramesAndFiltersSignalsIndependently(t *testing.T) {
	state := appState{transform: sma.New(3), secondTransform: sma.New(3)}
	samples := make(chan capturedSample)
	starts := make(chan captureSelection)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	done := make(chan struct{})
	go func() {
		defer close(done)
		state.collectSamples(ctx, samples, nil, starts, func() {})
	}()
	defer func() { cancel(); <-done }()
	start := func(selection captureSelection) {
		t.Helper()
		select {
		case starts <- selection:
		case <-ctx.Done():
			t.Fatal("timed out starting a capture")
		}
	}
	arrival := time.Unix(100, 0)
	start(captureSelection{primary: "Ramp"})
	select {
	case samples <- capturedSample{value: 42, receivedAt: arrival}:
	case <-ctx.Done():
		t.Fatal("timed out sending a sample")
	}
	start(captureSelection{primary: "Ramp", secondary: "Noise"})
	source := &frameTestSource{frames: []serial.Frame{
		{Values: [2]float32{3, 100}, Present: [2]bool{true, true}},
		{Values: [2]float32{0, 200}, Present: [2]bool{false, true}},
		{Values: [2]float32{9, 0}, Present: [2]bool{true, false}},
		{},
	}}
	if err := capture(ctx, source, samples, func() time.Time {
		arrival = arrival.Add(125 * time.Millisecond)
		return arrival
	}); !errors.Is(err, io.EOF) {
		t.Fatalf("capture returned %v, want EOF", err)
	}
	// The collector handles the next Start after appending the final frame.
	start(captureSelection{primary: "Ramp"})
	var out bytes.Buffer
	const want = "index,value,value_2,elapsed_s\n0,42,,0\n1,3,100,0.125\n2,,150,0.25\n3,6,,0.375\n4,,,0.5\n"
	if err := exportDataToCSV(state.csvSnapshot(true), &out); err != nil || out.String() != want {
		t.Fatalf("CSV = %q, %v, want %q", out.String(), err, want)
	}
}

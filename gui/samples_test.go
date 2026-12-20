package gui

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/taylorcoons/serial-plotter/transformers/sma"
)

func TestMovingAverageResetsOnCaptureStartAndClear(t *testing.T) {
	state := appState{transform: sma.New(3)}
	samples := make(chan float32)
	clearPlot := make(chan struct{})
	resetFilter := make(chan struct{})
	redraw := make(chan struct{}, 1)
	done := make(chan struct{})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer func() {
		cancel()
		<-done
	}()
	go func() {
		defer close(done)
		state.collectSamples(ctx, samples, clearPlot, resetFilter, func() {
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
	signal := func(ch chan<- struct{}) {
		t.Helper()
		select {
		case ch <- struct{}{}:
		case <-ctx.Done():
			t.Fatal("timed out sending a capture control")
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

	send(9, 3)
	signal(resetFilter)
	send(30, 6)
	checkPlot([]float32{9, 6, 30, 18})

	signal(clearPlot)
	send(-5, -3)
	checkPlot([]float32{-5, -4})
}

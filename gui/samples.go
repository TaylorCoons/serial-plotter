package gui

import (
	"context"
	"time"

	"github.com/taylorcoons/serial-plotter/gui/graph"
)

func (a *appState) collectSamples(ctx context.Context, samples <-chan capturedSample, clearPlot <-chan struct{}, captureStarts <-chan string, requestRedraw func()) {
	frames := time.NewTicker(time.Second / 30)
	defer frames.Stop()
	dirty := false
	var captureLabel string
	var firstSampleAt time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case sample := <-samples:
			a.dataMutex.Lock()
			if len(a.sampleElapsed) == 0 {
				firstSampleAt = sample.receivedAt
			}
			a.data.Append(a.transform.Compute(sample.value))
			a.sampleElapsed = append(a.sampleElapsed, sample.receivedAt.Sub(firstSampleAt))
			a.dataMutex.Unlock()
			dirty = true
		case <-clearPlot:
			a.dataMutex.Lock()
			a.data = graph.Series{}
			a.sampleElapsed = nil
			if captureLabel != "" {
				a.data.BeginCapture(captureLabel)
			}
			a.transform.Reset()
			a.dataMutex.Unlock()
			dirty = true
		case captureLabel = <-captureStarts:
			a.dataMutex.Lock()
			a.data.BeginCapture(captureLabel)
			a.transform.Reset()
			a.dataMutex.Unlock()
		case <-frames.C:
			if dirty {
				dirty = false
				requestRedraw()
			}
		}
	}
}

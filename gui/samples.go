package gui

import (
	"context"
	"math"
	"time"

	"github.com/taylorcoons/serial-plotter/gui/graph"
	"github.com/taylorcoons/serial-plotter/transformers"
)

type captureSelection struct {
	primary, secondary string
}

func (a *appState) beginCapture(selection captureSelection) {
	if selection.primary != "" {
		a.data.BeginCapture(selection.primary)
	}
	a.transform.Reset()
	if selection.secondary != "" {
		a.secondData.BeginCapture(selection.secondary)
		a.secondTransform.Reset()
	}
}

func appendReading(series *graph.Series, filter transformers.Transformer, value float32) {
	if math.IsNaN(float64(value)) {
		series.AppendGap()
		return
	}
	series.Append(filter.Compute(value))
}

func (a *appState) collectSamples(ctx context.Context, samples <-chan capturedSample, clearPlot <-chan struct{}, captureStarts <-chan captureSelection, requestRedraw func()) {
	frames := time.NewTicker(time.Second / 30)
	defer frames.Stop()
	dirty := false
	var selection captureSelection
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
			appendReading(&a.data, a.transform, sample.value)
			if selection.secondary != "" {
				appendReading(&a.secondData, a.secondTransform, sample.second)
			} else if len(a.secondData.Samples()) > 0 {
				// Once the second trace has started, keep its end aligned with the first.
				a.secondData.AppendGap()
			}
			a.sampleElapsed = append(a.sampleElapsed, sample.receivedAt.Sub(firstSampleAt))
			a.dataMutex.Unlock()
			dirty = true
		case <-clearPlot:
			a.dataMutex.Lock()
			a.data = graph.Series{}
			a.secondData = graph.Series{}
			a.sampleElapsed = nil
			a.beginCapture(selection)
			a.dataMutex.Unlock()
			dirty = true
		case selection = <-captureStarts:
			a.dataMutex.Lock()
			a.beginCapture(selection)
			a.dataMutex.Unlock()
		case <-frames.C:
			if dirty {
				dirty = false
				requestRedraw()
			}
		}
	}
}

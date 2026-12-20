package gui

import (
	"context"
	"time"

	"github.com/taylorcoons/serial-plotter/gui/graph"
)

func (a *appState) collectSamples(ctx context.Context, samples <-chan float32, clearPlot <-chan struct{}, captureStarts <-chan string, requestRedraw func()) {
	frames := time.NewTicker(time.Second / 30)
	defer frames.Stop()
	dirty := false
	var captureLabel string
	for {
		select {
		case <-ctx.Done():
			return
		case value := <-samples:
			a.dataMutex.Lock()
			a.data.Append(a.transform.Compute(value))
			a.dataMutex.Unlock()
			dirty = true
		case <-clearPlot:
			a.dataMutex.Lock()
			a.data = graph.Series{}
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

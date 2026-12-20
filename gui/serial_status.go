package gui

import (
	"context"
	"fmt"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"
	"github.com/taylorcoons/serial-plotter/datasources/serial"
)

const serialIdleAfter = 2 * time.Second

func serialStatusHeading(s serial.CaptureSnapshot, now time.Time) string {
	switch {
	case s.LastInput.IsZero():
		return "Waiting for serial input"
	case now.Sub(s.LastInput) >= serialIdleAfter:
		return "No recent serial input"
	case s.LastFrame.IsZero() || now.Sub(s.LastFrame) >= serialIdleAfter:
		return "Receiving bytes, waiting for a complete line"
	case s.Result == serial.MalformedFrame:
		return "Malformed serial frame"
	case s.Result == serial.MissingSignal:
		return "Selected signal missing"
	case s.Result == serial.PartialFrame:
		return "Receiving samples with a missing signal"
	default:
		return "Receiving samples"
	}
}

func setSerialStatus(label *widget.Label, heading string, s serial.CaptureSnapshot) {
	text := heading
	if !s.LastFrame.IsZero() {
		text += fmt.Sprintf("\nSamples: %d · Malformed: %d · Missing: %d", s.Samples, s.Malformed, s.Missing)
	}
	if text != label.Text {
		label.SetText(text)
	}
}

func watchSerialStatus(ctx context.Context, status *serial.CaptureStatus, label *widget.Label) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Wait for this update so a busy UI cannot accumulate status refreshes.
			fyne.DoAndWait(func() {
				if ctx.Err() == nil {
					snapshot := status.Snapshot()
					setSerialStatus(label, serialStatusHeading(snapshot, time.Now()), snapshot)
				}
			})
		}
	}
}

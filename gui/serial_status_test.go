package gui

import (
	"testing"
	"time"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"github.com/taylorcoons/serial-plotter/datasources/serial"
)

func TestSerialStatusShowsCaptureHealth(t *testing.T) {
	test.NewTempApp(t)
	label := widget.NewLabel("")
	start := time.Unix(100, 0)
	var snapshot serial.CaptureSnapshot
	check := func(at time.Time, want string) {
		t.Helper()
		setSerialStatus(label, serialStatusHeading(snapshot, at), snapshot)
		if label.Text != want {
			t.Errorf("status label = %q, want %q", label.Text, want)
		}
	}
	check(start, "Waiting for serial input")
	snapshot.LastInput = start
	check(start, "Receiving bytes, waiting for a complete line")
	snapshot.LastFrame = start
	snapshot.Result = serial.MalformedFrame
	snapshot.Malformed = 1
	check(start, "Malformed serial frame\nSamples: 0 · Malformed: 1 · Missing: 0")
	snapshot.Result = serial.MissingSignal
	snapshot.Missing = 1
	check(start, "Selected signal missing\nSamples: 0 · Malformed: 1 · Missing: 1")
	snapshot.Result = serial.SampleReceived
	snapshot.Samples = 1
	const totals = "\nSamples: 1 · Malformed: 1 · Missing: 1"
	check(start, "Receiving samples"+totals)
	afterPause := start.Add(serialIdleAfter)
	check(afterPause, "No recent serial input"+totals)
	snapshot.LastInput = afterPause
	check(afterPause, "Receiving bytes, waiting for a complete line"+totals)
	setSerialStatus(label, "Serial capture stopped", snapshot)
	if label.Text != "Serial capture stopped"+totals {
		t.Errorf("stopped status label lost capture totals: %q", label.Text)
	}
	snapshot = serial.CaptureSnapshot{}
	check(afterPause, "Waiting for serial input")
}

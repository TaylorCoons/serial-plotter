package gui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"github.com/taylorcoons/serial-plotter/gui/preference"
)

func TestRefreshPortsRestoresRememberedSelection(t *testing.T) {
	const saved, other = "/dev/ttyUSB0", "/dev/ttyUSB1"
	app := test.NewTempApp(t)
	portKey := preference.PortName.String()
	app.Preferences().SetString(portKey, saved)
	state := appState{app: app}
	var available []string
	options, err := state.serialSourceOptions(func() ([]string, error) {
		return slices.Clone(available), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	picker := options.Objects[0].(*widget.Select)
	refresh := options.Objects[1].(*widget.Button)
	check := func(wantPorts []string, wantSelected, wantSaved string) {
		t.Helper()
		if !slices.Equal(picker.Options, wantPorts) || picker.Disabled() != (len(wantPorts) == 0) {
			t.Errorf("picker has ports %v and disabled=%t, want ports %v", picker.Options, picker.Disabled(), wantPorts)
		}
		if picker.Selected != wantSelected || state.serialPortName != wantSelected {
			t.Errorf("picker selection %q and active port %q, want %q", picker.Selected, state.serialPortName, wantSelected)
		}
		if got := app.Preferences().String(portKey); got != wantSaved {
			t.Errorf("saved port = %q, want %q", got, wantSaved)
		}
	}

	check(nil, "", saved)
	available = []string{other}
	test.Tap(refresh)
	check(available, "", saved)

	available = []string{other, saved}
	test.Tap(refresh)
	check(available, saved, saved)

	available = []string{other}
	test.Tap(refresh)
	check(available, "", saved)

	picker.SetSelected(other)
	check(available, other, other)
	available = []string{saved}
	test.Tap(refresh)
	check(available, "", other)

	available = []string{saved, other}
	test.Tap(refresh)
	check(available, other, other)
}

func TestRefreshPortsKeepsSelectionOnEnumerationError(t *testing.T) {
	const saved = "/dev/ttyUSB0"
	app := test.NewTempApp(t)
	app.Preferences().SetString(preference.PortName.String(), saved)
	state := appState{app: app}
	var listErr error
	options, err := state.serialSourceOptions(func() ([]string, error) {
		if listErr != nil {
			return nil, listErr
		}
		return []string{saved}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	picker := options.Objects[0].(*widget.Select)
	refresh := options.Objects[1].(*widget.Button)
	status := options.Objects[2].(*widget.Label)

	listErr = errors.New("enumeration failed")
	test.Tap(refresh)
	if !status.Visible() || !strings.Contains(status.Text, listErr.Error()) {
		t.Fatalf("expected the enumeration error to be shown, got %q", status.Text)
	}
	if !slices.Equal(picker.Options, []string{saved}) || picker.Selected != saved || state.serialPortName != saved {
		t.Fatal("a failed refresh discarded the last available port or selection")
	}
	listErr = nil
	test.Tap(refresh)
	if status.Visible() {
		t.Fatal("a successful refresh did not clear the error")
	}
}

func TestSerialSignalPickerReceivesDiscoveredNames(t *testing.T) {
	const port = "/dev/ttyUSB0"
	app := test.NewTempApp(t)
	app.Preferences().SetString(preference.PortName.String(), port)
	state := appState{app: app}
	options, err := state.serialSourceOptions(func() ([]string, error) { return []string{port, "/dev/ttyUSB1"}, nil })
	if err != nil {
		t.Fatal(err)
	}
	picker := options.Objects[0].(*widget.Select)
	state.serialSignal.SetText("Ramp")
	state.dataSourceType = "Serial"
	state.secondSignal.SetText(" Ramp ")
	if _, _, err := state.selectedSource(); err == nil {
		t.Fatal("accepted the same signal for both traces")
	}
	state.secondSignal.SetText(" Noise ")
	if _, selection, err := state.selectedSource(); err != nil || selection != (captureSelection{primary: "Ramp", secondary: "Noise"}) {
		t.Fatalf("capture selection = %+v, %v", selection, err)
	}
	observe := state.serialSignalObserver()
	observe("Noise")
	observe("Ramp")
	observe("Noise")
	if !slices.Equal(state.serialSignals, []string{"Noise", "Ramp"}) || state.serialSignal.Text != "Ramp" {
		t.Fatalf("suggestions = %v, selected name = %q", state.serialSignals, state.serialSignal.Text)
	}
	if state.secondSignal.Text != " Noise " {
		t.Fatalf("second signal selection changed to %q while discovering signals", state.secondSignal.Text)
	}
	picker.SetSelected("/dev/ttyUSB1")
	observe("Late from the first port")
	if len(state.serialSignals) != 0 {
		t.Fatalf("suggestions carried over from the previous port: %v", state.serialSignals)
	}
}

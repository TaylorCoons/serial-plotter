package gui

import (
	"slices"
	"strings"

	"fyne.io/fyne/v2"
)

const maxSignalSuggestions = 64

// serialSignalObserver is owned by one capture and queues only newly seen names.
func (a *appState) serialSignalObserver() func(string) {
	port, picker := a.serialPortName, a.serialSignal
	secondPicker := a.secondSignal
	seen := make(map[string]struct{}, len(a.serialSignals))
	for _, name := range a.serialSignals {
		seen[name] = struct{}{}
	}
	return func(name string) {
		if _, ok := seen[name]; ok || len(seen) >= maxSignalSuggestions {
			return
		}
		name = strings.Clone(name)
		seen[name] = struct{}{}
		fyne.Do(func() {
			if a.serialPortName != port || a.serialSignal != picker || a.secondSignal != secondPicker {
				return
			}
			if len(a.serialSignals) < maxSignalSuggestions && !slices.Contains(a.serialSignals, name) {
				a.serialSignals = append(a.serialSignals, name)
				picker.SetOptions(a.serialSignals)
				if secondPicker != nil {
					secondPicker.SetOptions(a.serialSignals)
				}
			}
		})
	}
}

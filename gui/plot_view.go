package gui

import (
	"errors"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

func (a *appState) plotViewOptions(redraw func()) *fyne.Container {
	const fullView, latestView = "Full capture", "Latest samples"
	lastValidCount := 1000
	setLimit := func(limit int) {
		if a.latestSamples != limit {
			a.latestSamples = limit
			redraw()
		}
	}
	count := widget.NewEntry()
	count.SetPlaceHolder("Sample count")
	count.SetText(strconv.Itoa(lastValidCount))
	count.Validator = func(text string) error {
		_, err := parseSampleCount(text)
		return err
	}
	count.OnChanged = func(text string) {
		if value, err := parseSampleCount(text); err == nil {
			lastValidCount = value
			if a.latestSamples > 0 {
				setLimit(value)
			}
		}
	}
	countBox := container.NewGridWrap(fyne.NewSize(120, count.MinSize().Height), count)
	view := widget.NewSelect([]string{fullView, latestView}, func(selected string) {
		if selected == latestView {
			countBox.Show()
			setLimit(lastValidCount)
		} else {
			setLimit(0)
			count.SetText(strconv.Itoa(lastValidCount))
			countBox.Hide()
		}
	})
	view.SetSelected(fullView)
	return container.NewHBox(view, countBox)
}

func parseSampleCount(text string) (int, error) {
	count, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || count <= 0 {
		return 0, errors.New("enter a positive whole number of samples")
	}
	return count, nil
}

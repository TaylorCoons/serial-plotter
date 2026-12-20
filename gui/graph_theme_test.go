package gui

import (
	"image/color"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
)

func TestGraphFollowsThemeWhileIdle(t *testing.T) {
	app := test.NewTempApp(t)
	dark := theme.DarkTheme()
	app.Settings().SetTheme(dark)
	plot := container.NewWithoutLayout()
	plot.Resize(fyne.NewSize(360, 240))
	samples := []float32{-2, 0, 2}
	state := appState{app: app}
	for _, sample := range samples {
		state.data.Append(sample)
	}
	state.setupGraph(plot)

	checkColors := func(t *testing.T, current fyne.Theme) {
		t.Helper()
		variant := app.Settings().ThemeVariant()
		foreground := current.Color(theme.ColorNameForeground, variant)
		primary := current.Color(theme.ColorNamePrimary, variant)
		checkColor := func(element string, got, want color.Color) {
			t.Helper()
			if got == nil || color.RGBAModel.Convert(got) != color.RGBAModel.Convert(want) {
				t.Errorf("%s color = %v, want %v", element, got, want)
			}
		}

		var markings, labels, segments int
		for _, obj := range plot.Objects {
			switch obj := obj.(type) {
			case *canvas.Line:
				if obj.StrokeWidth == 1 {
					checkColor("trace", obj.StrokeColor, primary)
					segments++
				} else {
					checkColor("axis or tick", obj.StrokeColor, foreground)
					markings++
				}
			case *canvas.Text:
				checkColor("label", obj.Color, foreground)
				labels++
			}
		}
		if markings == 0 || labels == 0 || segments != len(samples)-1 {
			t.Fatalf("expected axes, labels and the existing trace, got %d markings, %d labels and %d trace segments", markings, labels, segments)
		}
	}

	t.Run("starts in dark", func(t *testing.T) { checkColors(t, dark) })
	t.Run("switches to light", func(t *testing.T) {
		light := theme.LightTheme()
		app.Settings().SetTheme(light)
		checkColors(t, light)
	})
	t.Run("switches to custom colors", func(t *testing.T) {
		custom := test.NewTheme()
		app.Settings().SetTheme(custom)
		checkColors(t, custom)
	})
}

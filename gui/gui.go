package gui

import (
	"context"
	"fmt"
	"image/color"
	"slices"
	"strconv"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"
	"github.com/taylorcoons/serial-plotter/datasources"
	"github.com/taylorcoons/serial-plotter/datasources/dummy"
	"github.com/taylorcoons/serial-plotter/datasources/serial"
	"github.com/taylorcoons/serial-plotter/gui/graph"
	"github.com/taylorcoons/serial-plotter/gui/preference"
	"github.com/taylorcoons/serial-plotter/transformers"
	"github.com/taylorcoons/serial-plotter/transformers/gaussian"
	"github.com/taylorcoons/serial-plotter/transformers/passthrough"
	"github.com/taylorcoons/serial-plotter/transformers/sma"
)

type appState struct {
	dataSourceType string
	serialPortName string
	serialBaud     int
	refreshPorts   *widget.Button
	serialSignal   *widget.SelectEntry
	serialSignals  []string
	dummySource    *dummy.Dummy
	transform      transformers.Transformer
	latestSamples  int
	data           graph.Series
	app            fyne.App
	dataMutex      sync.RWMutex
}

func (a *appState) DataSourcesPanel(serialSourceContainer *fyne.Container, dummySourceContainer *fyne.Container) *fyne.Container {
	dataSourcesList := []string{"Serial", "Dummy"}
	dataSourcesSelect := widget.NewSelect(dataSourcesList, func(value string) {
		serialSourceContainer.Hide()
		dummySourceContainer.Hide()
		switch value {
		case "Serial":
			serialSourceContainer.Show()
		case "Dummy":
			dummySourceContainer.Show()
		}
		a.app.Preferences().SetString(preference.DataSource.String(), value)
		a.dataSourceType = value
	})
	selected := a.app.Preferences().StringWithFallback(preference.DataSource.String(), "Dummy")
	dataSourcesSelect.SetSelected(selected)
	a.dataSourceType = selected
	dataSourcesContainer := container.NewVBox(dataSourcesSelect)
	return dataSourcesContainer
}

func (a *appState) SerialSourceOptions() (*fyne.Container, error) {
	return a.serialSourceOptions(serial.GetPorts)
}

func (a *appState) serialSourceOptions(listPorts func() ([]string, error)) (*fyne.Container, error) {
	prefs := a.app.Preferences()
	portKey := preference.PortName.String()
	baudOptions := serial.BaudOptions()
	defaultBaud := prefs.StringWithFallback(preference.Baud.String(), "9600")
	defaultBaudValue, err := strconv.Atoi(defaultBaud)
	if err != nil {
		fmt.Println("failed to parse baud option", err)
		return nil, err
	}
	a.serialBaud = defaultBaudValue
	a.serialSignal = widget.NewSelectEntry(nil)
	a.serialSignal.SetPlaceHolder("Signal name (optional)")
	portSelect := widget.NewSelect(nil, func(value string) {
		if value != a.serialPortName {
			a.serialSignals = nil
			a.serialSignal.SetOptions(nil)
		}
		a.serialPortName = value
		if value != "" && value != prefs.String(portKey) {
			prefs.SetString(portKey, value)
		}
	})
	portSelect.PlaceHolder = "Serial Port"
	portSelect.Disable()
	portError := widget.NewLabel("")
	portError.Wrapping = fyne.TextWrapWord
	portError.Hide()
	refreshPorts := func() {
		ports, err := listPorts()
		if err != nil {
			portError.SetText(fmt.Sprintf("Could not list serial ports: %v", err))
			portError.Show()
			return
		}
		portError.Hide()
		if len(ports) == 0 {
			portSelect.PlaceHolder = "No serial ports"
			portSelect.Disable()
		} else {
			portSelect.PlaceHolder = "Serial Port"
			portSelect.Enable()
		}
		portSelect.SetOptions(ports)
		savedPort := prefs.String(portKey)
		if savedPort != "" && slices.Contains(ports, savedPort) {
			portSelect.SetSelected(savedPort)
		} else {
			// Clear the picker without forgetting the user's saved port.
			portSelect.ClearSelected()
		}
	}
	a.refreshPorts = widget.NewButton("Refresh Ports", refreshPorts)
	refreshPorts()
	baudSelect := widget.NewSelect(baudOptions, func(value string) {
		baudValue, err := strconv.Atoi(value)
		if err != nil {
			fmt.Println("failed to parse baud option", err)
			return
		}
		a.serialBaud = baudValue
		prefs.SetString(preference.Baud.String(), value)
	})
	baudSelect.SetSelected(defaultBaud)
	serialOptions := container.NewVBox(portSelect, a.refreshPorts, portError, baudSelect, a.serialSignal)
	return serialOptions, nil
}

func (a *appState) DummySourceOptions() *fyne.Container {
	functionMap := map[string]dummy.Function{
		"Sine":     dummy.SinFunction,
		"Square":   dummy.SquareFunction,
		"Sawtooth": dummy.SawtoothFunction,
		"Constant": dummy.ConstantFunction,
		"xSin(x)":  dummy.XSinXFunction,
		"-100x":    dummy.Neg100X,
	}
	functionKeys := []string{}
	for k := range functionMap {
		functionKeys = append(functionKeys, k)
	}
	selectedFunction := a.app.Preferences().StringWithFallback(preference.Function.String(), "Sine")
	a.dummySource = dummy.New(time.Millisecond*250, functionMap[selectedFunction])
	functionSelect := widget.NewSelect(functionKeys, func(value string) {
		a.dummySource.SetFunction(functionMap[value])
		a.app.Preferences().SetString(preference.Function.String(), value)
	})
	functionSelect.SetSelected(selectedFunction)
	return container.NewVBox(functionSelect)
}

func (a *appState) TransformOptions() *fyne.Container {
	transformMap := map[string]transformers.Transformer{
		"None":                  passthrough.New(),
		"Simple Moving Average": sma.New(3),
		"Guassian Noise":        gaussian.New(0, 0.5),
	}
	transformKeys := []string{}
	for k := range transformMap {
		transformKeys = append(transformKeys, k)
	}
	selected := a.app.Preferences().StringWithFallback(preference.Transform.String(), "None")
	if _, ok := transformMap[selected]; !ok {
		selected = "None"
	}
	transformSelect := widget.NewSelect(transformKeys, func(value string) {
		transform, ok := transformMap[value]
		if !ok {
			return
		}
		a.dataMutex.Lock()
		transform.Reset()
		a.transform = transform
		a.dataMutex.Unlock()
		a.app.Preferences().SetString(preference.Transform.String(), value)
	})
	transformSelect.SetSelected(selected)
	return container.NewVBox(transformSelect)
}

func (a *appState) selectedSource() datasources.DataSourcer {
	switch a.dataSourceType {
	case "Dummy":
		return a.dummySource
	case "Serial":
		source := serial.New(a.serialPortName, a.serialBaud)
		if a.serialSignal != nil {
			source.SelectSignal(a.serialSignal.Text, a.serialSignalObserver())
		}
		return source
	}
	return nil
}

func (a *appState) ControlsPanel(samples chan<- float32, clearPlot, resetFilter chan<- struct{}, window fyne.Window) *fyne.Container {
	var cancelCapture context.CancelFunc
	var startButtonContainer *fyne.Container
	var stopButtonContainer *fyne.Container
	stopButton := widget.NewButton("Stop", func() {
		if cancelCapture != nil {
			cancelCapture()
		}
	})
	startButton := widget.NewButton("Start", func() {
		if cancelCapture != nil {
			return
		}
		var refreshPorts *widget.Button
		var signalPicker *widget.SelectEntry
		if a.dataSourceType == "Serial" {
			if a.serialPortName == "" {
				dialog.ShowInformation("Serial Port", "Select a serial port before starting. Use Refresh Ports to look for connected devices.", window)
				return
			}
			refreshPorts = a.refreshPorts
			signalPicker = a.serialSignal
		}
		source := a.selectedSource()
		if source == nil {
			dialog.ShowError(fmt.Errorf("unknown data source selected"), window)
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancelCapture = cancel
		if refreshPorts != nil {
			refreshPorts.Disable()
		}
		if signalPicker != nil {
			signalPicker.Disable()
		}
		startButtonContainer.Hide()
		stopButtonContainer.Show()
		go func() {
			defer cancel()
			var err error
			// Order the reset after the previous capture and before publishing new samples.
			select {
			case <-ctx.Done():
			case resetFilter <- struct{}{}:
				err = capture(ctx, source, samples)
			}
			fyne.Do(func() {
				cancelCapture = nil
				if refreshPorts != nil {
					refreshPorts.Enable()
				}
				if signalPicker != nil {
					signalPicker.Enable()
				}
				startButtonContainer.Show()
				stopButtonContainer.Hide()
				if err != nil {
					dialog.ShowError(err, window)
				}
			})
		}()
	})
	clearButton := widget.NewButton("Clear", func() {
		clearPlot <- struct{}{}
	})
	saveButton := widget.NewButton("Save", func() {
		// The captured prefix stays valid as new samples arrive or Clear starts a new series.
		a.dataMutex.RLock()
		snapshot := a.data.Samples()
		a.dataMutex.RUnlock()

		if len(snapshot) == 0 {
			dialog.ShowInformation("Save CSV", "No data to save.", window)
			return
		}

		file := dialog.NewFileSave(func(writer fyne.URIWriteCloser, openErr error) {
			if writer == nil && openErr == nil {
				return // The user canceled.
			}
			go func() {
				err := saveCSVFile(snapshot, writer, openErr)
				fyne.Do(func() {
					if err != nil {
						dialog.ShowError(fmt.Errorf("save failed: %w", err), window)
						return
					}
					dialog.ShowInformation("CSV saved", fmt.Sprintf("Saved %d samples.", len(snapshot)), window)
				})
			}()
		}, window)
		file.SetFilter(storage.NewExtensionFileFilter([]string{".csv"}))
		file.SetFileName(time.Now().Format("serial_data_20060102_150405.csv"))
		file.Show()
	})
	startButton.Importance = widget.LowImportance
	stopButton.Importance = widget.LowImportance
	startButtonContainer = container.NewStack(canvas.NewRectangle(color.RGBA{0, 255, 0, 127}), startButton)
	stopButtonContainer = container.NewStack(canvas.NewRectangle(color.RGBA{255, 0, 0, 127}), stopButton)
	stopButtonContainer.Hide()

	return container.NewVBox(startButtonContainer, stopButtonContainer, clearButton, saveButton)
}

func (a *appState) setupGraph(plot *fyne.Container) func() {
	var graphView graph.GraphStruct
	redraw := func() {
		a.dataMutex.RLock()
		view := a.data.LatestOverview(int(plot.Size().Width), a.latestSamples)
		a.dataMutex.RUnlock()
		graphView.UpdateOverview(plot, view)
		plot.Refresh()
	}
	redraw()
	a.app.Settings().AddListener(func(fyne.Settings) { redraw() })
	return redraw
}

type graphLayout struct {
	redraw func()
}

func (l graphLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	for _, plot := range objects {
		if plot.Size() != size {
			plot.Resize(size)
			l.redraw()
		}
	}
}

func (graphLayout) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.Size{} }

func Main() {
	dataChannel := make(chan float32)
	clearPlot := make(chan struct{})
	resetFilter := make(chan struct{})

	app := app.New()
	appState := &appState{app: app}
	window := app.NewWindow("Serial Plotter")

	window.Resize(fyne.NewSize(800, 800))

	serialOptions, err := appState.SerialSourceOptions()
	if err != nil {
		fmt.Println("failed to create serial source options")
	}
	dummyOptions := appState.DummySourceOptions()
	controlsPanel := appState.ControlsPanel(dataChannel, clearPlot, resetFilter, window)
	dataSourcesPanel := appState.DataSourcesPanel(serialOptions, dummyOptions)
	transformOptions := appState.TransformOptions()
	options := container.NewGridWithColumns(4, dataSourcesPanel, serialOptions, dummyOptions, transformOptions, controlsPanel)
	graphContainer := container.NewWithoutLayout()
	redrawGraph := appState.setupGraph(graphContainer)
	graphPane := container.New(graphLayout{redraw: redrawGraph}, graphContainer)
	plotOptions := appState.plotViewOptions(redrawGraph)
	window.SetContent(container.NewBorder(container.NewVBox(options, plotOptions), nil, nil, nil, graphPane))

	redrawPending := make(chan struct{}, 1)
	requestRedraw := func() {
		// Keep at most one redraw pending if the UI takes longer than a frame.
		select {
		case redrawPending <- struct{}{}:
			fyne.Do(func() {
				<-redrawPending
				redrawGraph()
			})
		default:
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go appState.collectSamples(ctx, dataChannel, clearPlot, resetFilter, requestRedraw)
	window.ShowAndRun()
}

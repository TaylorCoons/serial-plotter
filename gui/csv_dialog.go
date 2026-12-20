package gui

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"
)

func showCSVSaveDialog(data csvData, window fyne.Window) {
	if len(data.samples) == 0 {
		dialog.ShowInformation("Save CSV", "No data to save.", window)
		return
	}
	filename := time.Now().Format("serial_data_20060102_150405.csv")
	if runtime.GOOS == "android" || runtime.GOOS == "ios" || runtime.GOOS == "js" {
		// Document providers supply a writer rather than a replaceable local path.
		file := dialog.NewFileSave(func(writer fyne.URIWriteCloser, openErr error) {
			if writer != nil || openErr != nil {
				runCSVSave(len(data.samples), window, func() error { return saveCSVFile(data, writer, openErr) })
			}
		}, window)
		file.SetFilter(storage.NewExtensionFileFilter([]string{".csv"}))
		file.SetFileName(filename)
		file.Show()
		return
	}
	// The file-save dialog opens its writer before the callback runs. Choose a
	// folder and name separately so an existing local file stays untouched.
	folderPicker := dialog.NewFolderOpen(func(folder fyne.ListableURI, err error) {
		if err != nil {
			showCSVSaveError(err, window)
			return
		}
		if folder == nil {
			return
		}
		name := widget.NewEntry()
		name.SetText(filename)
		name.Validator = func(text string) error {
			_, err := csvFileName(text)
			return err
		}
		form := dialog.NewForm("Save CSV", "Save", "Cancel", []*widget.FormItem{
			widget.NewFormItem("File name", name),
		}, func(ok bool) {
			if !ok {
				return
			}
			filename, err := csvFileName(name.Text)
			if err != nil {
				showCSVSaveError(err, window)
				return
			}
			destination, err := storage.Child(folder, filename)
			if err != nil {
				showCSVSaveError(err, window)
				return
			}
			confirmCSVSave(data, destination, window)
		}, window)
		form.Show()
	}, window)
	folderPicker.SetTitleText("Choose CSV folder")
	folderPicker.SetConfirmText("Choose folder")
	folderPicker.Show()
}

func csvFileName(text string) (string, error) {
	name := strings.TrimSpace(text)
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\:`+"\x00") {
		return "", errors.New("enter a file name without a path")
	}
	if !strings.EqualFold(filepath.Ext(name), ".csv") {
		name += ".csv"
	}
	if !filepath.IsLocal(name) {
		return "", errors.New("enter a valid CSV file name")
	}
	return name, nil
}

func confirmCSVSave(data csvData, destination fyne.URI, window fyne.Window) {
	local := destination.Scheme() == "file"
	var exists bool
	var err error
	if local {
		info, checkErr := localCSVTarget(destination.Path())
		exists, err = info != nil, checkErr
	} else {
		exists, err = storage.Exists(destination)
	}
	if err != nil {
		showCSVSaveError(err, window)
		return
	}

	save := func(overwrite bool) {
		runCSVSave(len(data.samples), window, func() error {
			if local {
				return saveLocalCSV(data, destination.Path(), overwrite)
			}
			writer, openErr := storage.Writer(destination)
			return saveCSVFile(data, writer, openErr)
		})
	}
	if exists {
		dialog.ShowConfirm("Replace CSV?", fmt.Sprintf("Replace %q?", destination.Name()), func(ok bool) {
			if ok {
				save(true)
			}
		}, window)
		return
	}
	save(false)
}

func runCSVSave(count int, window fyne.Window, save func() error) {
	go func() {
		err := save()
		fyne.Do(func() {
			if err != nil {
				showCSVSaveError(err, window)
				return
			}
			dialog.ShowInformation("CSV saved", fmt.Sprintf("Saved %d samples.", count), window)
		})
	}()
}

func showCSVSaveError(err error, window fyne.Window) {
	dialog.ShowError(fmt.Errorf("save failed: %w", err), window)
}

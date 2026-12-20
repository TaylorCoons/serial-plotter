package gui

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"time"
)

type csvData struct {
	samples        []float32
	second         []float32 // Right-aligned with samples, starting at the first comparison frame.
	elapsed        []time.Duration
	includeElapsed bool
}

func (a *appState) csvSnapshot(includeElapsed bool) csvData {
	a.dataMutex.RLock()
	defer a.dataMutex.RUnlock()
	// Appending or clearing keeps both captured prefixes valid during export.
	data := csvData{samples: a.data.Samples(), second: a.secondData.Samples(), includeElapsed: includeElapsed}
	if includeElapsed {
		data.elapsed = a.sampleElapsed[:len(a.sampleElapsed):len(a.sampleElapsed)]
	}
	return data
}

// saveCSVFile takes ownership of the writer and returns after it has closed.
func saveCSVFile(data csvData, writer io.WriteCloser, openErr error) error {
	var saveErr error
	if openErr != nil {
		saveErr = fmt.Errorf("open CSV file: %w", openErr)
	} else if writer == nil {
		return errors.New("no CSV destination")
	} else if err := exportDataToCSV(data, writer); err != nil {
		saveErr = fmt.Errorf("write CSV file: %w", err)
	}

	if writer != nil {
		if err := writer.Close(); err != nil {
			saveErr = errors.Join(saveErr, fmt.Errorf("close CSV file: %w", err))
		}
	}
	return saveErr
}

// exportDataToCSV keeps the original sample indices and optionally adds elapsed seconds.
func exportDataToCSV(data csvData, writer io.Writer) error {
	header := []string{"index", "value"}
	includeSecond := len(data.second) > 0
	if includeSecond {
		header = append(header, "value_2")
	}
	if data.includeElapsed {
		if len(data.elapsed) != len(data.samples) {
			return errors.New("elapsed time is unavailable for some samples")
		}
		header = append(header, "elapsed_s")
	}
	file := csv.NewWriter(writer)
	if err := file.Write(header); err != nil {
		return err
	}
	row := make([]string, len(header))
	secondStart := len(data.samples) - len(data.second)
	for index, value := range data.samples {
		row[0] = strconv.Itoa(index)
		row[1] = formatCSVValue(value)
		if includeSecond {
			row[2] = ""
			if index >= secondStart {
				row[2] = formatCSVValue(data.second[index-secondStart])
			}
		}
		if data.includeElapsed {
			row[len(row)-1] = strconv.FormatFloat(data.elapsed[index].Seconds(), 'f', -1, 64)
		}
		if err := file.Write(row); err != nil {
			return err
		}
	}
	file.Flush()
	return file.Error()
}

func formatCSVValue(value float32) string {
	if math.IsNaN(float64(value)) {
		return ""
	}
	return strconv.FormatFloat(float64(value), 'f', -1, 32)
}

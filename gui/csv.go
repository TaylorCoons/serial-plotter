package gui

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
)

// saveCSVFile takes ownership of the writer and returns after it has closed.
func saveCSVFile(data []float32, writer io.WriteCloser, openErr error) error {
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

// exportDataToCSV writes the samples with an index,value header.
func exportDataToCSV(data []float32, writer io.Writer) error {
	file := csv.NewWriter(writer)
	if err := file.Write([]string{"index", "value"}); err != nil {
		return err
	}
	for index, value := range data {
		if err := file.Write([]string{strconv.Itoa(index), strconv.FormatFloat(float64(value), 'f', -1, 32)}); err != nil {
			return err
		}
	}
	file.Flush()
	return file.Error()
}

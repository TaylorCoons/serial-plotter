package gui

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
)

type csvTestWriter struct {
	data        bytes.Buffer
	writeErr    error
	closeErr    error
	closeCalls  int
	dataAtClose string
}

func (w *csvTestWriter) Write(p []byte) (int, error) {
	if w.writeErr != nil {
		return 0, w.writeErr
	}
	return w.data.Write(p)
}

func (w *csvTestWriter) Close() error {
	w.closeCalls++
	w.dataAtClose = w.data.String()
	return w.closeErr
}

func TestSaveCSVFileFlushesBeforeClosing(t *testing.T) {
	writer := &csvTestWriter{}
	if err := saveCSVFile(csvData{samples: []float32{-2.5, 0, 3}}, writer, nil); err != nil {
		t.Fatal(err)
	}
	if writer.closeCalls != 1 {
		t.Fatalf("closed file %d times, want one", writer.closeCalls)
	}
	got, err := csv.NewReader(strings.NewReader(writer.dataAtClose)).ReadAll()
	want := [][]string{{"index", "value"}, {"0", "-2.5"}, {"1", "0"}, {"2", "3"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("CSV when file closed = %v, %v; want %v", got, err, want)
	}
}

func TestSaveCSVFileReportsErrorsAndCloses(t *testing.T) {
	openErr := errors.New("permission denied")
	writeErr := errors.New("disk full")
	closeErr := errors.New("flush to storage failed")
	for _, tc := range []struct {
		name     string
		writer   *csvTestWriter
		openErr  error
		want     []error
		messages []string
	}{
		{"open", nil, openErr, []error{openErr}, []string{"open CSV file"}},
		{"write", &csvTestWriter{writeErr: writeErr}, nil, []error{writeErr}, []string{"write CSV file"}},
		{"close", &csvTestWriter{closeErr: closeErr}, nil, []error{closeErr}, []string{"close CSV file"}},
		{"write and close", &csvTestWriter{writeErr: writeErr, closeErr: closeErr}, nil, []error{writeErr, closeErr}, []string{"write CSV file", "close CSV file"}},
		{"open and close", &csvTestWriter{closeErr: closeErr}, openErr, []error{openErr, closeErr}, []string{"open CSV file", "close CSV file"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var writer io.WriteCloser
			if tc.writer != nil {
				writer = tc.writer
			}
			err := saveCSVFile(csvData{samples: []float32{1}}, writer, tc.openErr)
			if err == nil {
				t.Fatal("save reported success despite a file error")
			}
			for _, want := range tc.want {
				if !errors.Is(err, want) {
					t.Errorf("got %v, want it to include %v", err, want)
				}
			}
			for _, message := range tc.messages {
				if !strings.Contains(err.Error(), message) {
					t.Errorf("got %q, want operation %q", err, message)
				}
			}
			if tc.writer != nil && tc.writer.closeCalls != 1 {
				t.Errorf("closed file %d times, want one", tc.writer.closeCalls)
			}
			if tc.writer != nil && tc.openErr != nil && tc.writer.data.Len() != 0 {
				t.Error("wrote to the destination after an open error")
			}
		})
	}
}

package gui

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestSaveLocalCSVWritesAndReplaces(t *testing.T) {
	for _, tc := range []struct {
		name           string
		overwrite      bool
		includeElapsed bool
		want           string
	}{
		{"new file", false, false, "index,value\n0,2.5\n1,-3\n"},
		{"replace file with elapsed time", true, true, "index,value,elapsed_s\n0,2.5,0\n1,-3,0.125\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "capture.csv")
			if tc.overwrite {
				if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
					t.Fatal(err)
				}
				if runtime.GOOS != "windows" {
					if err := os.Chmod(path, 0640); err != nil {
						t.Fatal(err)
					}
				}
			}
			data := csvData{samples: []float32{2.5, -3}, elapsed: []time.Duration{0, 125 * time.Millisecond}, includeElapsed: tc.includeElapsed}
			if err := saveLocalCSV(data, path, tc.overwrite); err != nil {
				t.Fatal(err)
			}
			checkCSVContents(t, path, tc.want)
			checkNoCSVTempFiles(t, dir)
			if tc.overwrite && runtime.GOOS != "windows" {
				info, err := os.Stat(path)
				if err != nil {
					t.Fatal(err)
				}
				if info.Mode().Perm() != 0640 {
					t.Errorf("replaced file mode = %v, want 0640", info.Mode().Perm())
				}
			}
		})
	}
}

type failingCSVTemp struct {
	*os.File
	writeErr, closeErr error
	closed             bool
}

func (f *failingCSVTemp) Write(p []byte) (int, error) {
	if f.writeErr != nil {
		n, err := f.File.Write(p[:len(p)/2])
		return n, errors.Join(err, f.writeErr)
	}
	return f.File.Write(p)
}

func (f *failingCSVTemp) Close() error {
	defer func() { f.closed = true }()
	return errors.Join(f.File.Close(), f.closeErr)
}

func TestSaveLocalCSVKeepsOriginalOnFailure(t *testing.T) {
	writeErr := errors.New("disk full")
	closeErr := errors.New("close failed")
	replaceErr := errors.New("replacement denied")
	for _, tc := range []struct {
		name                           string
		writeErr, closeErr, replaceErr error
	}{
		{"partial write", writeErr, nil, nil},
		{"close", nil, closeErr, nil},
		{"write and close", writeErr, closeErr, nil},
		{"replace", nil, nil, replaceErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "capture.csv")
			const original = "index,value\n0,123\n"
			if err := os.WriteFile(path, []byte(original), 0600); err != nil {
				t.Fatal(err)
			}
			var temp *failingCSVTemp
			var replaceCalled bool
			err := saveLocalCSVWith(csvData{samples: []float32{2.5, -3}}, path, true, func(dir string) (csvTempFile, error) {
				if dir != filepath.Dir(path) {
					t.Fatalf("temporary file directory = %q, want %q", dir, filepath.Dir(path))
				}
				file, err := os.CreateTemp(dir, ".csv-test-*")
				if err != nil {
					return nil, err
				}
				temp = &failingCSVTemp{File: file, writeErr: tc.writeErr, closeErr: tc.closeErr}
				return temp, nil
			}, func(from, to string) error {
				replaceCalled = true
				if !temp.closed || from != temp.Name() || to != path {
					t.Error("replacement must use the closed temporary file and the requested destination")
				}
				checkCSVContents(t, path, original)
				checkCSVContents(t, from, "index,value\n0,2.5\n1,-3\n")
				return tc.replaceErr
			})
			for _, want := range []error{tc.writeErr, tc.closeErr, tc.replaceErr} {
				if want != nil && !errors.Is(err, want) {
					t.Errorf("save returned %v, want %v", err, want)
				}
			}
			if temp == nil || !temp.closed || replaceCalled != (tc.replaceErr != nil) {
				t.Error("unexpected close or replacement behavior")
			}
			checkCSVContents(t, path, original)
			checkNoCSVTempFiles(t, dir)
		})
	}
}

func TestSaveLocalCSVDoesNotReplaceFileThatAppearsDuringSave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "capture.csv")
	err := saveLocalCSVWith(csvData{samples: []float32{1}}, path, false, func(dir string) (csvTempFile, error) {
		if err := os.WriteFile(path, []byte("new destination"), 0600); err != nil {
			return nil, err
		}
		return os.CreateTemp(dir, ".csv-test-*")
	}, os.Rename)
	if !errors.Is(err, os.ErrExist) {
		t.Fatalf("save returned %v, want destination-exists error", err)
	}
	checkCSVContents(t, path, "new destination")
	checkNoCSVTempFiles(t, dir)
}

func checkCSVContents(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Fatalf("contents of %q = %q, %v; want %q", path, got, err, want)
	}
}

func checkNoCSVTempFiles(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "capture.csv" {
		t.Fatalf("save left unexpected files in %q: %v, %v", dir, entries, err)
	}
}

func TestCSVFileNameResolvesOnlyFileNames(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{" capture ", "capture.csv"},
		{"capture.CSV", "capture.CSV"},
		{"", ""},
		{"..", ""},
		{"../capture.csv", ""},
		{`nested\capture.csv`, ""},
		{"/capture.csv", ""},
	} {
		if got, err := csvFileName(tc.input); got != tc.want || (err == nil) != (tc.want != "") {
			t.Errorf("csvFileName(%q) = %q, %v; want %q", tc.input, got, err, tc.want)
		}
	}
}

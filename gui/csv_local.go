package gui

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type csvTempFile interface {
	io.WriteCloser
	Name() string
}

func localCSVTarget(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("check CSV destination: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("CSV destination must be a regular file")
	}
	return info, nil
}

func saveLocalCSV(data []float32, path string, overwrite bool) error {
	return saveLocalCSVWith(data, path, overwrite, func(dir string) (csvTempFile, error) {
		return os.CreateTemp(dir, ".serial-plotter-*.tmp")
	}, os.Rename)
}

func saveLocalCSVWith(data []float32, path string, overwrite bool, createTemp func(string) (csvTempFile, error), replace func(string, string) error) (saveErr error) {
	checkTarget := func() (os.FileInfo, error) {
		info, err := localCSVTarget(path)
		if err == nil && info != nil && !overwrite {
			return nil, fmt.Errorf("CSV destination already exists: %w", os.ErrExist)
		}
		return info, err
	}
	if _, err := checkTarget(); err != nil {
		return err
	}

	temp, err := createTemp(filepath.Dir(path))
	if err != nil {
		return fmt.Errorf("create temporary CSV file: %w", err)
	}
	tempPath := temp.Name()
	replaced := false
	defer func() {
		if !replaced {
			if err := os.Remove(tempPath); err != nil && !errors.Is(err, os.ErrNotExist) {
				saveErr = errors.Join(saveErr, fmt.Errorf("remove temporary CSV file: %w", err))
			}
		}
	}()
	if err := saveCSVFile(data, temp, nil); err != nil {
		return err
	}

	// The destination may have changed while the temporary file was being written.
	info, err := checkTarget()
	if err != nil {
		return err
	}
	if info != nil {
		if err := os.Chmod(tempPath, info.Mode().Perm()); err != nil {
			return fmt.Errorf("preserve CSV file permissions: %w", err)
		}
	}
	if err := replace(tempPath, path); err != nil {
		return fmt.Errorf("replace CSV file: %w", err)
	}
	replaced = true
	return nil
}

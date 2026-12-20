package gui

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/taylorcoons/serial-plotter/datasources"
	"github.com/taylorcoons/serial-plotter/datasources/serial"
)

type capturedSample struct {
	value      float32
	receivedAt time.Time
}

func capture(ctx context.Context, source datasources.DataSourcer, samples chan<- capturedSample, now func() time.Time) (err error) {
	if ctx.Err() != nil {
		return nil
	}
	if openErr := source.Open(ctx); openErr != nil {
		if ctx.Err() != nil {
			return nil
		}
		return fmt.Errorf("open data source: %w", openErr)
	}
	defer func() {
		if closeErr := source.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close data source: %w", closeErr))
		}
	}()

	for ctx.Err() == nil {
		datum, readErr := source.ReadSource()
		if ctx.Err() != nil {
			return nil
		}
		if readErr != nil {
			var parseErr *serial.ParseError
			if errors.As(readErr, &parseErr) {
				fmt.Println("failed to parse source, skipping", parseErr)
				continue
			}
			return fmt.Errorf("read data source: %w", readErr)
		}
		sample := capturedSample{value: datum, receivedAt: now()}
		select {
		case <-ctx.Done():
			return nil
		case samples <- sample:
		}
	}
	return nil
}

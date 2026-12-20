package serial

import (
	"bufio"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

func TestReadSourceFramesSamplesByLine(t *testing.T) {
	const input = "Temperature:12.5\r\nTemperature:-2.5e-1,Other:10\nTemperature:+3\n"
	for _, tc := range []struct {
		name   string
		reader io.Reader
	}{
		{"batched lines", strings.NewReader(input)},
		{"fragmented lines", iotest.OneByteReader(strings.NewReader(input))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			port := SerialPort{reader: bufio.NewReaderSize(tc.reader, maxLineBytes)}
			for i, want := range []float32{12.5, -0.25, 3} {
				if got, err := port.ReadSource(); err != nil || got != want {
					t.Fatalf("sample %d: got (%v, %v), want (%v, nil)", i, got, err, want)
				}
			}
			if _, err := port.ReadSource(); !errors.Is(err, io.EOF) {
				t.Fatalf("after last sample: got %v, want EOF", err)
			}
		})
	}
}

func TestReadSourceRecoversAfterInvalidLines(t *testing.T) {
	input := "booting\nTemperature:1.2.3\nTemperature:NaN\n" +
		strings.Repeat("x", maxLineBytes) + "Temperature:99\nTemperature:7\n"
	port := SerialPort{reader: bufio.NewReaderSize(strings.NewReader(input), maxLineBytes)}
	for i := 0; i < 4; i++ {
		var parseErr *ParseError
		if _, err := port.ReadSource(); !errors.As(err, &parseErr) {
			t.Fatalf("invalid line %d: got %v, want ParseError", i, err)
		}
	}
	if got, err := port.ReadSource(); err != nil || got != 7 {
		t.Fatalf("next valid line: got (%v, %v), want (7, nil)", got, err)
	}
}

func TestReadSourceDropsUnterminatedLine(t *testing.T) {
	port := SerialPort{reader: bufio.NewReader(strings.NewReader("Temperature:12"))}
	if _, err := port.ReadSource(); !errors.Is(err, io.EOF) {
		t.Fatalf("unterminated line: got %v, want EOF", err)
	}
}

type serialReadFunc func([]byte) (int, error)

func (f serialReadFunc) Read(p []byte) (int, error) { return f(p) }

func TestReadSourceKeepsPartialLineAcrossTimeouts(t *testing.T) {
	reads := 0
	port := serialReadFunc(func(p []byte) (int, error) {
		reads++
		switch reads {
		case 1:
			return copy(p, "Temperature:-"), nil
		case 102:
			return copy(p, "2.5\n"), nil
		default:
			if reads > 102 {
				return 0, io.EOF
			}
			return 0, nil
		}
	})
	source := SerialPort{reader: bufio.NewReaderSize(captureReader{ctx: context.Background(), port: port}, maxLineBytes)}
	if got, err := source.ReadSource(); err != nil || got != -2.5 {
		t.Fatalf("got (%v, %v), want (-2.5, nil) across serial read timeouts", got, err)
	}
}

func TestReadSourceCancelsStalledLine(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reading := make(chan struct{})
	reads := 0
	port := serialReadFunc(func(p []byte) (int, error) {
		reads++
		if reads == 1 {
			return copy(p, "Temperature:12"), nil
		}
		if reads == 2 {
			close(reading)
			<-ctx.Done() // Hold this read until the test requests Stop.
		}
		return 0, nil
	})
	source := SerialPort{reader: bufio.NewReaderSize(captureReader{ctx: ctx, port: port}, maxLineBytes)}
	result := make(chan error, 1)
	go func() {
		_, err := source.ReadSource()
		result <- err
	}()
	select {
	case <-reading:
		cancel()
	case <-time.After(time.Second):
		t.Fatal("serial read did not start")
	}
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("stalled read returned %v, want context cancellation", err)
		}
	case <-time.After(time.Second):
		t.Fatal("serial read stayed blocked after cancellation")
	}
}

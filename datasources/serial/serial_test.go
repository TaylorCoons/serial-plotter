package serial

import (
	"bufio"
	"context"
	"errors"
	"io"
	"slices"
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

func TestReadSourceFollowsNamedSignalAcrossFrames(t *testing.T) {
	const input = "Noise:7,Ramp:-1.2\r\n" +
		"Ramp:+2e-1,Noise:22\n" +
		"Noise:80\n" +
		"ramp:10,Noise:90\n" +
		"Noise:18,Ramp:NaN\n" +
		"Bad:invalid, Ramp :4.5\n"
	for _, tc := range []struct {
		name   string
		reader io.Reader
	}{
		{"batched", strings.NewReader(input)},
		{"fragmented", iotest.OneByteReader(strings.NewReader(input))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			port := SerialPort{reader: bufio.NewReaderSize(tc.reader, maxLineBytes)}
			var observed []string
			port.SelectSignal(" Ramp ", func(name string) { observed = append(observed, name) })
			for i, want := range []float32{-1.2, 0.2, 4.5} {
				if got, err := port.ReadSource(); err != nil || got != want {
					t.Fatalf("sample %d: got (%v, %v), want (%v, nil)", i, got, err, want)
				}
			}
			if _, err := port.ReadSource(); !errors.Is(err, io.EOF) {
				t.Fatalf("after selected samples: got %v, want EOF", err)
			}
			if !slices.Equal(observed, []string{"Noise", "Ramp", "Ramp", "Noise", "Noise", "ramp", "Noise", "Noise", "Ramp"}) {
				t.Errorf("observed names %v, want valid labels from each frame", observed)
			}
		})
	}
}

func TestSignalDiscoveryPreservesFirstFieldMode(t *testing.T) {
	const input = "Noise:invalid,Ramp:100\nNoise:4,Ramp:20\nRamp:6,Noise:30\n"
	port := SerialPort{reader: bufio.NewReader(strings.NewReader(input))}
	var observed []string
	port.SelectSignal("", func(name string) { observed = append(observed, name) })
	var parseErr *ParseError
	if _, err := port.ReadSource(); !errors.As(err, &parseErr) {
		t.Fatalf("invalid first field returned %v, want ParseError", err)
	}
	for _, want := range []float32{4, 6} {
		if got, err := port.ReadSource(); err != nil || got != want {
			t.Fatalf("got (%v, %v), want (%v, nil)", got, err, want)
		}
	}
	if !slices.Equal(observed, []string{"Ramp", "Noise", "Ramp", "Ramp", "Noise"}) {
		t.Errorf("observed names %v, want discovery to include fields after the first", observed)
	}
}

func TestReadFramePairsReorderedFieldsAndKeepsMissingSlots(t *testing.T) {
	const input = "Noise:10,Ramp:1\r\nRamp:2,Noise:20\nNoise:30\nRamp:4,Noise:NaN\nOther:5\nbooting\nNoise:60,Ramp:0\n"
	source := SerialPort{reader: bufio.NewReaderSize(iotest.OneByteReader(strings.NewReader(input)), maxLineBytes)}
	source.SelectSignals("Ramp", " Noise ", nil)
	status := source.TrackStatus()
	want := []Frame{
		{[2]float32{1, 10}, [2]bool{true, true}},
		{[2]float32{2, 20}, [2]bool{true, true}},
		{[2]float32{0, 30}, [2]bool{false, true}},
		{[2]float32{4, 0}, [2]bool{true, false}},
		{},
		{[2]float32{0, 60}, [2]bool{true, true}},
	}
	for i, expected := range want {
		if got, err := source.ReadFrame(); err != nil || got != expected {
			t.Fatalf("frame %d = %+v, %v, want %+v", i, got, err, expected)
		}
	}
	if _, err := source.ReadFrame(); !errors.Is(err, io.EOF) {
		t.Fatalf("after frames: %v, want EOF", err)
	}
	if got := status.Snapshot(); got.Samples != 5 || got.Missing != 3 || got.Malformed != 1 {
		t.Errorf("status = %+v, want five frames with samples, three with gaps, and one malformed", got)
	}
}

func TestReadSourceRecoversAfterInvalidLines(t *testing.T) {
	input := "booting\nTemperature:1.2.3\nTemperature:NaN\n" +
		strings.Repeat("x", maxLineBytes) + "Temperature:99\nTemperature:7\n"
	port := SerialPort{reader: bufio.NewReaderSize(strings.NewReader(input), maxLineBytes)}
	status := port.TrackStatus()
	for i := 0; i < 4; i++ {
		var parseErr *ParseError
		if _, err := port.ReadSource(); !errors.As(err, &parseErr) {
			t.Fatalf("invalid line %d: got %v, want ParseError", i, err)
		}
	}
	if got, err := port.ReadSource(); err != nil || got != 7 {
		t.Fatalf("next valid line: got (%v, %v), want (7, nil)", got, err)
	}
	if got := status.Snapshot(); got.Samples != 1 || got.Malformed != 4 || got.Missing != 0 {
		t.Errorf("status = %+v, want one sample and four malformed lines", got)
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

func TestCaptureStatusTracksSerialInputAndFrameResults(t *testing.T) {
	source := New("", 9600)
	source.SelectSignal("Ramp", nil)
	status := source.TrackStatus()
	steps := []struct {
		input     string
		previous  FrameResult
		malformed uint64
		missing   uint64
	}{
		{input: ""}, // A serial timeout before any data.
		{input: "booting\n"},
		{input: "Noise:3\n", previous: MalformedFrame, malformed: 1},
		{input: "Ramp:NaN,Noise:2\n", previous: MissingSignal, malformed: 1, missing: 1},
		{input: "Noise:1,Ramp:", previous: MalformedFrame, malformed: 2, missing: 1},
		{input: "", previous: MalformedFrame, malformed: 2, missing: 1}, // Timeout mid-frame.
		{input: "4.5\n", previous: MalformedFrame, malformed: 2, missing: 1},
	}
	next := 0
	port := serialReadFunc(func(p []byte) (int, error) {
		if next == len(steps) {
			return 0, io.EOF
		}
		step := steps[next]
		got := status.Snapshot()
		if got.Result != step.previous || got.Malformed != step.malformed || got.Missing != step.missing || got.Samples != 0 {
			t.Errorf("before read %d: status = %+v, want result %v and %d malformed, %d missing", next, got, step.previous, step.malformed, step.missing)
		}
		if got.LastInput.IsZero() != (next < 2) || got.LastFrame.IsZero() != (step.previous == 0) {
			t.Errorf("before read %d: unexpected input or frame timestamp in %+v", next, got)
		}
		next++
		return copy(p, step.input), nil
	})
	source.reader = bufio.NewReaderSize(captureReader{ctx: context.Background(), port: port, status: status}, maxLineBytes)
	if got, err := source.ReadSource(); err != nil || got != 4.5 {
		t.Fatalf("got (%v, %v), want (4.5, nil)", got, err)
	}
	if got := status.Snapshot(); got.Result != SampleReceived || got.Samples != 1 || got.Malformed != 2 || got.Missing != 1 {
		t.Errorf("final status = %+v, want one sample, two malformed lines, and one missing signal", got)
	}
}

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
	var source SerialPort
	status := source.TrackStatus()
	source.reader = bufio.NewReaderSize(captureReader{ctx: ctx, port: port, status: status}, maxLineBytes)
	result := make(chan error, 1)
	go func() {
		_, err := source.ReadSource()
		result <- err
	}()
	select {
	case <-reading:
		if got := status.Snapshot(); got.LastInput.IsZero() || !got.LastFrame.IsZero() {
			t.Errorf("stalled partial frame status = %+v, want byte activity without a complete frame", got)
		}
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

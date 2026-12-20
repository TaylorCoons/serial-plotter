package gui

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/taylorcoons/serial-plotter/datasources/serial"
)

type captureTestSource struct {
	ctx        context.Context
	read       func(context.Context) (float32, error)
	closeCalls int
}

func (s *captureTestSource) Open(ctx context.Context) error {
	s.ctx = ctx
	return nil
}

func (s *captureTestSource) ReadSource() (float32, error) { return s.read(s.ctx) }

func (s *captureTestSource) Close() error {
	s.closeCalls++
	return nil
}

func TestCaptureClosesAfterStop(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	readStarted := make(chan struct{})
	source := &captureTestSource{read: func(ctx context.Context) (float32, error) {
		close(readStarted)
		<-ctx.Done()
		return 0, ctx.Err()
	}}
	result := make(chan error, 1)
	go func() { result <- capture(ctx, source, make(chan capturedSample), time.Now) }()
	select {
	case <-readStarted:
		stop()
	case <-time.After(time.Second):
		t.Fatal("capture did not begin reading")
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("Stop returned a capture error: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("capture did not exit after Stop")
	}
	if source.closeCalls != 1 {
		t.Fatalf("closed source %d times, want one", source.closeCalls)
	}
}

func TestCaptureClosesAfterReadFailure(t *testing.T) {
	disconnected := errors.New("device disconnected")
	source := &captureTestSource{read: func(context.Context) (float32, error) {
		return 0, disconnected
	}}
	if err := capture(context.Background(), source, make(chan capturedSample), time.Now); !errors.Is(err, disconnected) {
		t.Fatalf("capture returned %v, want device disconnect", err)
	}
	if source.closeCalls != 1 {
		t.Fatalf("closed source %d times, want one", source.closeCalls)
	}
}

func TestCaptureTimestampsAcceptedSamples(t *testing.T) {
	start := time.Unix(100, 0)
	frames := []struct {
		at    time.Time
		value float32
		err   error
	}{
		{at: start, value: 2.5},
		{at: start.Add(time.Millisecond), err: &serial.ParseError{}},
		{at: start.Add(250 * time.Millisecond), value: -3},
	}
	read := 0
	source := &captureTestSource{read: func(context.Context) (float32, error) {
		if read == len(frames) {
			return 0, io.EOF
		}
		frame := frames[read]
		read++
		return frame.value, frame.err
	}}
	samples := make(chan capturedSample, len(frames))
	if err := capture(context.Background(), source, samples, func() time.Time {
		if frames[read-1].err != nil {
			t.Fatal("timestamped a skipped frame")
		}
		return frames[read-1].at
	}); !errors.Is(err, io.EOF) {
		t.Fatalf("capture returned %v, want EOF", err)
	}
	if len(samples) != 2 {
		t.Fatalf("got %d captured samples, want two", len(samples))
	}
	for _, frame := range []int{0, 2} {
		got := <-samples
		want := frames[frame]
		if got.value != want.value || !got.receivedAt.Equal(want.at) {
			t.Errorf("sample %+v, want %v at %v", got, want.value, want.at)
		}
	}
}

package gui

import (
	"context"
	"errors"
	"testing"
	"time"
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
	go func() { result <- capture(ctx, source, make(chan float32)) }()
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
	if err := capture(context.Background(), source, make(chan float32)); !errors.Is(err, disconnected) {
		t.Fatalf("capture returned %v, want device disconnect", err)
	}
	if source.closeCalls != 1 {
		t.Fatalf("closed source %d times, want one", source.closeCalls)
	}
}

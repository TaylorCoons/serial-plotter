package serial

import (
	"sync"
	"time"
)

type FrameResult uint8

const (
	SampleReceived FrameResult = iota + 1
	MalformedFrame
	MissingSignal
	PartialFrame
)

// CaptureSnapshot describes the input and complete lines seen in one capture.
type CaptureSnapshot struct {
	LastInput time.Time
	LastFrame time.Time
	Result    FrameResult
	Samples   uint64
	Malformed uint64
	Missing   uint64
}

// CaptureStatus can be sampled while the serial reader waits for more input.
type CaptureStatus struct {
	mu       sync.Mutex
	snapshot CaptureSnapshot
}

// TrackStatus enables diagnostics for this capture. Call it before Open.
func (s *SerialPort) TrackStatus() *CaptureStatus {
	s.status = &CaptureStatus{}
	return s.status
}

func (s *CaptureStatus) Snapshot() CaptureSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshot
}

func (s *CaptureStatus) recordInput() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.snapshot.LastInput = time.Now()
	s.mu.Unlock()
}

func (s *CaptureStatus) recordFrame(result FrameResult) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.snapshot.LastFrame = time.Now()
	s.snapshot.Result = result
	switch result {
	case SampleReceived:
		s.snapshot.Samples++
	case PartialFrame:
		s.snapshot.Samples++
		s.snapshot.Missing++
	case MalformedFrame:
		s.snapshot.Malformed++
	case MissingSignal:
		s.snapshot.Missing++
	}
	s.mu.Unlock()
}

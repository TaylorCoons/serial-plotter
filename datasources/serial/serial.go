package serial

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"go.bug.st/serial"
)

const (
	maxLineBytes = 4096 // Includes the newline delimiter.
	readTimeout  = 100 * time.Millisecond
)

type SerialPort struct {
	portName string
	baud     int
	port     serial.Port
	reader   *bufio.Reader
	signals  [2]string
	onSignal func(string)
	status   *CaptureStatus
}

func GetPorts() ([]string, error) {
	portNames, err := serial.GetPortsList()
	if err != nil {
		return []string{}, err
	}
	return portNames, nil
}

func BaudOptions() []string {
	return []string{
		"300",
		"600",
		"750",
		"1200",
		"2400",
		"4800",
		"9600",
		"19200",
		"31250",
		"38400",
		"57600",
		"74880",
		"115200",
		"230400",
		"250000",
		"460800",
		"500000",
		"921600",
		"1000000",
		"2000000",
	}
}

func (s *SerialPort) Open(ctx context.Context) error {
	mode := &serial.Mode{
		BaudRate: s.baud,
		Parity:   serial.NoParity,
		DataBits: 8,
		StopBits: serial.OneStopBit,
	}
	port, err := serial.Open(s.portName, mode)
	if err != nil {
		return err
	}
	if err := port.SetReadTimeout(readTimeout); err != nil {
		return errors.Join(fmt.Errorf("set serial read timeout: %w", err), port.Close())
	}
	s.port = port
	s.reader = bufio.NewReaderSize(captureReader{ctx: ctx, port: port, status: s.status}, maxLineBytes)
	return nil
}

type captureReader struct {
	ctx    context.Context
	port   io.Reader
	status *CaptureStatus
}

func (r captureReader) Read(p []byte) (int, error) {
	for {
		if err := r.ctx.Err(); err != nil {
			return 0, err
		}
		n, err := r.port.Read(p)
		if n > 0 {
			r.status.recordInput()
		}
		if n > 0 || err != nil {
			return n, err
		}
		// A serial read timeout returns (0, nil). Keep the partial line buffered.
	}
}

func parseField(field string) (string, float32, error) {
	name, value, ok := strings.Cut(field, ":")
	name = strings.TrimSpace(name)
	if !ok || name == "" {
		return "", 0, &ParseError{msg: fmt.Sprintf("expected a labeled value in %q", field)}
	}
	datum, err := strconv.ParseFloat(strings.TrimSpace(value), 32)
	if err != nil || math.IsNaN(datum) || math.IsInf(datum, 0) {
		return name, 0, &ParseError{msg: fmt.Sprintf("expected a finite number in %q", field)}
	}
	return name, float32(datum), nil
}

// Frame is one complete line. Present distinguishes missing readings from zero.
type Frame struct {
	Values  [2]float32
	Present [2]bool
}

func (s *SerialPort) frameValues(line string) (Frame, FrameResult, error) {
	var frame Frame
	var hasValidField bool
	var invalidSelection bool
	var firstError error
	comparison := s.signals[1] != ""
	for first := true; ; first = false {
		field, rest, more := strings.Cut(line, ",")
		name, value, err := parseField(field)
		if err == nil {
			hasValidField = true
			if s.onSignal != nil {
				s.onSignal(name)
			}
		} else if name != "" && name == s.signals[0] {
			invalidSelection = true
		}
		if s.signals[0] == "" && first {
			frame.Values[0], frame.Present[0], firstError = value, err == nil, err
		} else if err == nil && !frame.Present[0] && name == s.signals[0] {
			frame.Values[0], frame.Present[0] = value, true
		}
		if err == nil && !frame.Present[1] && name == s.signals[1] {
			frame.Values[1], frame.Present[1] = value, true
		}
		selected := frame.Present[0] && (!comparison || frame.Present[1])
		if !more || (s.onSignal == nil && (selected || firstError != nil)) {
			break
		}
		line = rest
	}
	if frame.Present[0] && (!comparison || frame.Present[1]) {
		return frame, SampleReceived, nil
	}
	if frame.Present[0] || frame.Present[1] {
		return frame, PartialFrame, nil
	}
	if hasValidField && (comparison || (s.signals[0] != "" && !invalidSelection)) {
		return frame, MissingSignal, nil
	}
	return frame, MalformedFrame, firstError
}

func New(portName string, baud int) *SerialPort {
	return &SerialPort{
		portName: portName,
		baud:     baud,
	}
}

// SelectSignal configures a capture before Open. An empty name reads the first field.
// onSignal, if set, observes each valid label on the capture goroutine.
func (s *SerialPort) SelectSignal(name string, onSignal func(string)) {
	s.SelectSignals(name, "", onSignal)
}

// SelectSignals configures the names to read. Comparison requires two distinct names.
func (s *SerialPort) SelectSignals(first, second string, onSignal func(string)) {
	first, second = strings.TrimSpace(first), strings.TrimSpace(second)
	if first == "" || first == second {
		second = ""
	}
	s.signals = [2]string{first, second}
	s.onSignal = onSignal
}

func (s *SerialPort) readLine() ([]byte, error) {
	line, err := s.reader.ReadSlice('\n')
	if err == bufio.ErrBufferFull {
		// Discard the rest of the oversized line so its tail isn't parsed as a sample.
		for err == bufio.ErrBufferFull {
			_, err = s.reader.ReadSlice('\n')
		}
		if err == nil {
			return nil, &ParseError{msg: fmt.Sprintf("serial line exceeds %d bytes", maxLineBytes)}
		}
	}
	return line, err
}

func (s *SerialPort) ReadSource() (float32, error) {
	for {
		frame, err := s.ReadFrame()
		if err != nil || frame.Present[0] {
			return frame.Values[0], err
		}
	}
}

// ReadFrame returns a complete selected reading, or a valid line with gaps in comparison mode.
func (s *SerialPort) ReadFrame() (Frame, error) {
	for {
		line, err := s.readLine()
		if err != nil {
			var parseErr *ParseError
			if errors.As(err, &parseErr) {
				s.status.recordFrame(MalformedFrame)
			}
			return Frame{}, err
		}
		frame, result, err := s.frameValues(string(line))
		s.status.recordFrame(result)
		if result == SampleReceived || result == PartialFrame || (s.signals[1] != "" && result == MissingSignal) || err != nil {
			return frame, err
		}
	}
}

func (s *SerialPort) Close() error {
	return s.port.Close()
}

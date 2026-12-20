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
	s.reader = bufio.NewReaderSize(captureReader{ctx: ctx, port: port}, maxLineBytes)
	return nil
}

type captureReader struct {
	ctx  context.Context
	port io.Reader
}

func (r captureReader) Read(p []byte) (int, error) {
	for {
		if err := r.ctx.Err(); err != nil {
			return 0, err
		}
		n, err := r.port.Read(p)
		if n > 0 || err != nil {
			return n, err
		}
		// A serial read timeout returns (0, nil). Keep the partial line buffered.
	}
}

func parseData(raw string) (float32, error) {
	field, _, _ := strings.Cut(strings.TrimSpace(raw), ",")
	name, value, ok := strings.Cut(field, ":")
	if !ok || strings.TrimSpace(name) == "" {
		return 0, &ParseError{msg: fmt.Sprintf("expected a labeled value in %q", field)}
	}
	datum, err := strconv.ParseFloat(strings.TrimSpace(value), 32)
	if err != nil || math.IsNaN(datum) || math.IsInf(datum, 0) {
		return 0, &ParseError{msg: fmt.Sprintf("expected a finite number in %q", field)}
	}
	return float32(datum), nil
}

func New(portName string, baud int) *SerialPort {
	return &SerialPort{
		portName: portName,
		baud:     baud,
	}
}

func (s *SerialPort) ReadSource() (float32, error) {
	line, err := s.reader.ReadSlice('\n')
	if err == bufio.ErrBufferFull {
		// Discard the rest of the oversized line so its tail isn't parsed as a sample.
		for err == bufio.ErrBufferFull {
			_, err = s.reader.ReadSlice('\n')
		}
		if err == nil {
			return 0, &ParseError{msg: fmt.Sprintf("serial line exceeds %d bytes", maxLineBytes)}
		}
	}
	if err != nil {
		return 0, err
	}
	return parseData(string(line))
}

func (s *SerialPort) Close() error {
	return s.port.Close()
}

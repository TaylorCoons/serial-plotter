package datasources

import "context"

type DataSourcer interface {
	// Open binds the source to a capture. Cancellation interrupts a pending read.
	Open(ctx context.Context) error
	ReadSource() (float32, error)
	Close() error
}

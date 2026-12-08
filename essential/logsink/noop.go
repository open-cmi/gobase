package logsink

import (
	"context"
	"encoding/json"
)

// NoopBackend is a no-op logsink backend used when log persistence is disabled.
type NoopBackend struct{}

// NewNoop creates a NoopBackend.
func NewNoop() *NoopBackend {
	return &NoopBackend{}
}

func (n *NoopBackend) Write(_ string, _ ...any) error {
	return nil
}

func (n *NoopBackend) Flush(_ context.Context) error {
	return nil
}

func (n *NoopBackend) Query(_ context.Context, _ string, _ QueryOpt) (int, []json.RawMessage, error) {
	return 0, []json.RawMessage{}, nil
}

func (n *NoopBackend) Close() error {
	return nil
}

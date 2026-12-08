package logsink

import (
	"context"
	"encoding/json"
	"errors"
	"sync"

	"github.com/open-cmi/gobase/initial"
)

var (
	defaultMu      sync.RWMutex
	defaultBackend Backend
)

// Init initializes the default logsink backend during gobase startup.
func Init() error {
	cfg := normalizeConfig(gConf)
	var b Backend
	switch cfg.Type {
	case TypeNoop:
		b = NewNoop()
	default:
		b = NewVictoriaLogs(cfg, nil)
	}
	defaultMu.Lock()
	defaultBackend = b
	defaultMu.Unlock()
	return nil
}

// Fini flushes and closes the default logsink backend during gobase shutdown.
func Fini() {
	defaultMu.Lock()
	b := defaultBackend
	defaultBackend = nil
	defaultMu.Unlock()
	if b != nil {
		_ = b.Close()
	}
}

// Default returns the initialized default Backend.
func Default() Backend {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultBackend
}

// Write enqueues records to the default logsink backend.
func Write(stream string, records ...any) error {
	b := Default()
	if b == nil {
		return errors.New("logsink is not initialized")
	}
	return b.Write(stream, records...)
}

// Flush flushes buffered records on the default logsink backend.
func Flush(ctx context.Context) error {
	b := Default()
	if b == nil {
		return nil
	}
	return b.Flush(ctx)
}

// Query executes a structured log query on the default logsink backend.
func Query(ctx context.Context, stream string, opt QueryOpt) (int, []json.RawMessage, error) {
	b := Default()
	if b == nil {
		return 0, nil, errors.New("logsink is not initialized")
	}
	return b.Query(ctx, stream, opt)
}

// QueryInto executes a structured log query and unmarshals rows into []T.
func QueryInto[T any](ctx context.Context, stream string, opt QueryOpt) (int, []T, error) {
	total, rawRows, err := Query(ctx, stream, opt)
	if err != nil {
		return 0, nil, err
	}
	out := make([]T, 0, len(rawRows))
	for _, raw := range rawRows {
		var item T
		if err := json.Unmarshal(raw, &item); err != nil {
			return 0, nil, err
		}
		out = append(out, item)
	}
	return total, out, nil
}

func init() {
	_ = initial.RegisterWithFini("logsink", initial.PhaseEssential+2, Init, Fini)
}

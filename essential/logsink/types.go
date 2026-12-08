package logsink

import (
	"context"
	"encoding/json"
	"time"
)

// FilterOp defines the matching operator for a log query filter.
type FilterOp string

const (
	OpEq       FilterOp = "eq"
	OpContains FilterOp = "contains"
	OpPrefix   FilterOp = "prefix"
)

// Filter represents a single field predicate in a log query.
type Filter struct {
	Field string
	Op    FilterOp
	Value string
}

// QueryOpt defines structured query parameters for logsink backends.
type QueryOpt struct {
	Filters  []Filter
	Start    *time.Time
	End      *time.Time
	OrderBy  string
	Desc     bool
	Page     int
	PageSize int
}

// Backend defines the pluggable log storage/forwarding interface.
type Backend interface {
	Write(stream string, records ...any) error
	Flush(ctx context.Context) error
	Query(ctx context.Context, stream string, opt QueryOpt) (int, []json.RawMessage, error)
	Close() error
}

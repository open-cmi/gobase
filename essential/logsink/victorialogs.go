package logsink

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ErrQueueFull is returned when the async write buffer is full.
var ErrQueueFull = errors.New("logsink: write queue is full")

// VictoriaLogsBackend writes NDJSON batches to VictoriaLogs and queries via LogsQL.
type VictoriaLogsBackend struct {
	cfg        Config
	endpoint   string
	httpClient *http.Client

	ch      chan []byte
	flushCh chan chan error
	stopCh  chan struct{}
	doneCh  chan struct{}
	once    sync.Once
}

// NewVictoriaLogs creates a VictoriaLogsBackend and starts its async flush worker.
func NewVictoriaLogs(cfg Config, hc *http.Client) *VictoriaLogsBackend {
	cfg = normalizeConfig(cfg)
	if hc == nil {
		hc = &http.Client{
			Timeout: time.Duration(cfg.Timeout) * time.Second,
		}
	}
	b := &VictoriaLogsBackend{
		cfg:        cfg,
		endpoint:   strings.TrimRight(cfg.Endpoint, "/"),
		httpClient: hc,
		ch:         make(chan []byte, cfg.QueueSize),
		flushCh:    make(chan chan error),
		stopCh:     make(chan struct{}),
		doneCh:     make(chan struct{}),
	}
	go b.worker()
	return b
}

func (b *VictoriaLogsBackend) worker() {
	defer close(b.doneCh)

	ticker := time.NewTicker(time.Duration(b.cfg.FlushInterval) * time.Millisecond)
	defer ticker.Stop()

	batch := make([][]byte, 0, b.cfg.BatchSize)

	flushBatch := func() error {
		if len(batch) == 0 {
			return nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(b.cfg.Timeout)*time.Second)
		err := b.sendBatch(ctx, batch)
		cancel()
		batch = batch[:0]
		return err
	}

	for {
		select {
		case line := <-b.ch:
			batch = append(batch, line)
			if len(batch) >= b.cfg.BatchSize {
				_ = flushBatch()
			}
		case <-ticker.C:
			_ = flushBatch()
		case reply := <-b.flushCh:
			for {
				select {
				case line := <-b.ch:
					batch = append(batch, line)
				default:
					goto drained
				}
			}
		drained:
			reply <- flushBatch()
		case <-b.stopCh:
			for {
				select {
				case line := <-b.ch:
					batch = append(batch, line)
					if len(batch) >= b.cfg.BatchSize {
						_ = flushBatch()
					}
				default:
					_ = flushBatch()
					return
				}
			}
		}
	}
}

func (b *VictoriaLogsBackend) Write(stream string, records ...any) error {
	if stream == "" {
		return errors.New("logsink: stream is required")
	}
	for _, rec := range records {
		if rec == nil {
			continue
		}
		line, err := encodeRecord(stream, rec)
		if err != nil {
			return err
		}
		select {
		case b.ch <- line:
		default:
			return ErrQueueFull
		}
	}
	return nil
}

func encodeRecord(stream string, rec any) ([]byte, error) {
	raw, err := json.Marshal(rec)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	m["stream"] = stream
	if _, ok := m["_msg"]; !ok {
		m["_msg"] = ""
	}
	if _, ok := m["_time"]; !ok {
		m["_time"] = resolveRecordTime(m["time"])
	}
	return json.Marshal(m)
}

func resolveRecordTime(v any) string {
	switch tv := v.(type) {
	case float64:
		sec := int64(tv)
		if sec > 1e12 {
			return time.UnixMilli(sec).UTC().Format(time.RFC3339Nano)
		}
		if sec > 0 {
			return time.Unix(sec, 0).UTC().Format(time.RFC3339Nano)
		}
	case int64:
		if tv > 1e12 {
			return time.UnixMilli(tv).UTC().Format(time.RFC3339Nano)
		}
		if tv > 0 {
			return time.Unix(tv, 0).UTC().Format(time.RFC3339Nano)
		}
	case string:
		if tv != "" {
			return tv
		}
	}
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func (b *VictoriaLogsBackend) sendBatch(ctx context.Context, batch [][]byte) error {
	var buf bytes.Buffer
	for _, line := range batch {
		buf.Write(line)
		buf.WriteByte('\n')
	}

	u := b.endpoint + "/insert/jsonline?_stream_fields=stream&_time_field=_time&_msg_field=_msg"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/stream+json")

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("victorialogs insert HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func (b *VictoriaLogsBackend) Flush(ctx context.Context) error {
	reply := make(chan error, 1)
	select {
	case b.flushCh <- reply:
	case <-ctx.Done():
		return ctx.Err()
	case <-b.doneCh:
		return nil
	}
	select {
	case err := <-reply:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (b *VictoriaLogsBackend) Close() error {
	b.once.Do(func() {
		close(b.stopCh)
	})
	<-b.doneCh
	return nil
}

func escapeLogsQLString(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}

func buildBaseLogsQL(stream string, opt QueryOpt) string {
	var parts []string
	parts = append(parts, fmt.Sprintf(`stream:="%s"`, escapeLogsQLString(stream)))

	if opt.Start != nil || opt.End != nil {
		startStr := "0"
		if opt.Start != nil {
			startStr = opt.Start.UTC().Format(time.RFC3339Nano)
		}
		endStr := "now"
		if opt.End != nil {
			endStr = opt.End.UTC().Format(time.RFC3339Nano)
		}
		parts = append(parts, fmt.Sprintf(`_time:[%s, %s]`, startStr, endStr))
	}

	for _, f := range opt.Filters {
		if f.Field == "" || f.Value == "" {
			continue
		}
		val := escapeLogsQLString(f.Value)
		switch f.Op {
		case OpEq:
			parts = append(parts, fmt.Sprintf(`%s:="%s"`, f.Field, val))
		case OpPrefix:
			parts = append(parts, fmt.Sprintf(`%s:"%s"*`, f.Field, val))
		default: // OpContains
			parts = append(parts, fmt.Sprintf(`%s:"%s"`, f.Field, val))
		}
	}

	return strings.Join(parts, " ")
}

func (b *VictoriaLogsBackend) Query(ctx context.Context, stream string, opt QueryOpt) (int, []json.RawMessage, error) {
	if stream == "" {
		return 0, nil, errors.New("logsink: stream is required")
	}

	base := buildBaseLogsQL(stream, opt)

	// 1. Count query
	countLines, err := b.execLogsQL(ctx, base+" | stats count() as total")
	if err != nil {
		return 0, nil, err
	}
	total := 0
	if len(countLines) > 0 {
		var row map[string]any
		if err := json.Unmarshal(countLines[0], &row); err == nil {
			switch tv := row["total"].(type) {
			case string:
				total, _ = strconv.Atoi(tv)
			case float64:
				total = int(tv)
			}
		}
	}

	// 2. Data query
	orderBy := opt.OrderBy
	if orderBy == "" {
		orderBy = "_time"
	}
	dir := "asc"
	if opt.Desc {
		dir = "desc"
	}
	pageSize := opt.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	page := opt.Page
	if page <= 0 {
		page = 1
	}
	offset := (page - 1) * pageSize

	dataQuery := fmt.Sprintf("%s | sort by (%s) %s | offset %d | limit %d", base, orderBy, dir, offset, pageSize)
	rows, err := b.execLogsQL(ctx, dataQuery)
	if err != nil {
		return 0, nil, err
	}
	return total, rows, nil
}

func (b *VictoriaLogsBackend) execLogsQL(ctx context.Context, logsQL string) ([]json.RawMessage, error) {
	form := url.Values{}
	form.Set("query", logsQL)

	u := b.endpoint + "/select/logsql/query"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("victorialogs query HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var results []json.RawMessage
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		cp := make([]byte, len(line))
		copy(cp, line)
		results = append(results, json.RawMessage(cp))
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

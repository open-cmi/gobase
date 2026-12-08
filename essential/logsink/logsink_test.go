package logsink

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestVictoriaLogsBatchWriteAndFlush(t *testing.T) {
	var mu sync.Mutex
	var bodies []string

	hc := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path != "/insert/jsonline" {
				t.Fatalf("unexpected path: %s", r.URL.Path)
			}
			b, _ := io.ReadAll(r.Body)
			mu.Lock()
			bodies = append(bodies, string(b))
			mu.Unlock()
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader("")),
			}, nil
		}),
	}

	b := NewVictoriaLogs(Config{
		Endpoint:      "http://mock:9428",
		BatchSize:     10,
		FlushInterval: 5000,
		QueueSize:     100,
	}, hc)
	defer b.Close()

	type sampleLog struct {
		UID     string `json:"uid"`
		SrcAddr string `json:"src_addr"`
		Time    int64  `json:"time"`
	}

	if err := b.Write("session_log",
		sampleLog{UID: "u1", SrcAddr: "10.0.0.1", Time: 1700000000},
		sampleLog{UID: "u2", SrcAddr: "10.0.0.2", Time: 1700000001000},
	); err != nil {
		t.Fatalf("write: %v", err)
	}

	if err := b.Flush(context.Background()); err != nil {
		t.Fatalf("flush: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(bodies) != 1 {
		t.Fatalf("expected 1 batch request, got %d", len(bodies))
	}
	lines := strings.Split(strings.TrimSpace(bodies[0]), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 NDJSON lines, got %d", len(lines))
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &m); err != nil {
		t.Fatalf("unmarshal line 0: %v", err)
	}
	if m["stream"] != "session_log" || m["uid"] != "u1" || m["_time"] == "" {
		t.Fatalf("unexpected encoded record: %+v", m)
	}
}

func TestVictoriaLogsBuildLogsQL(t *testing.T) {
	start := time.Date(2026, 12, 8, 1, 0, 0, 0, time.UTC)
	end := time.Date(2026, 12, 8, 2, 0, 0, 0, time.UTC)

	q := buildBaseLogsQL("acg_log", QueryOpt{
		Start: &start,
		End:   &end,
		Filters: []Filter{
			{Field: "src_addr", Op: OpContains, Value: "192.168"},
			{Field: "app", Op: OpEq, Value: `dns"test`},
			{Field: "dst_addr", Op: OpPrefix, Value: "10.0."},
		},
	})

	if !strings.Contains(q, `stream:="acg_log"`) {
		t.Fatalf("missing stream filter: %s", q)
	}
	if !strings.Contains(q, `_time:[2026-12-08T01:00:00Z, 2026-12-08T02:00:00Z]`) {
		t.Fatalf("missing time range: %s", q)
	}
	if !strings.Contains(q, `src_addr:"192.168"`) {
		t.Fatalf("missing contains filter: %s", q)
	}
	if !strings.Contains(q, `app:="dns\"test"`) {
		t.Fatalf("missing escaped eq filter: %s", q)
	}
	if !strings.Contains(q, `dst_addr:"10.0."*`) {
		t.Fatalf("missing prefix filter: %s", q)
	}
}

func TestVictoriaLogsQueryInto(t *testing.T) {
	hc := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			rawBody, _ := io.ReadAll(r.Body)
			vals, _ := url.ParseQuery(string(rawBody))
			q := vals.Get("query")

			if strings.Contains(q, "| stats count()") {
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(`{"total":"2"}` + "\n")),
				}, nil
			}
			ndjson := `{"uid":"u1","src_addr":"1.1.1.1"}` + "\n" + `{"uid":"u2","src_addr":"2.2.2.2"}` + "\n"
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewBufferString(ndjson)),
			}, nil
		}),
	}

	b := NewVictoriaLogs(Config{Endpoint: "http://mock:9428"}, hc)
	defer b.Close()

	defaultMu.Lock()
	prev := defaultBackend
	defaultBackend = b
	defaultMu.Unlock()
	defer func() {
		defaultMu.Lock()
		defaultBackend = prev
		defaultMu.Unlock()
	}()

	type row struct {
		UID     string `json:"uid"`
		SrcAddr string `json:"src_addr"`
	}
	total, rows, err := QueryInto[row](context.Background(), "session_log", QueryOpt{
		OrderBy:  "_time",
		Desc:     true,
		Page:     1,
		PageSize: 20,
	})
	if err != nil {
		t.Fatalf("QueryInto: %v", err)
	}
	if total != 2 || len(rows) != 2 || rows[0].UID != "u1" || rows[1].SrcAddr != "2.2.2.2" {
		t.Fatalf("unexpected QueryInto result: total=%d rows=%+v", total, rows)
	}
}

func TestNoopBackend(t *testing.T) {
	b := NewNoop()
	if err := b.Write("s", map[string]any{"a": 1}); err != nil {
		t.Fatalf("noop write: %v", err)
	}
	if err := b.Flush(context.Background()); err != nil {
		t.Fatalf("noop flush: %v", err)
	}
	total, rows, err := b.Query(context.Background(), "s", QueryOpt{})
	if err != nil || total != 0 || len(rows) != 0 {
		t.Fatalf("unexpected noop query: total=%d rows=%v err=%v", total, rows, err)
	}
	if err := b.Close(); err != nil {
		t.Fatalf("noop close: %v", err)
	}
}

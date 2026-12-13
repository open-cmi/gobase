package ginparam

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

type testPayload struct {
	Name string `json:"name"`
	Age  int    `json:"age"`
}

type validatedPayload struct {
	Name string `json:"name"`
}

func (v *validatedPayload) Validate() error {
	if v.Name == "" {
		return errors.New("name is required")
	}
	return nil
}

func newJSONContext(body string) *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	req := httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	c.Request = req
	return c
}

func TestBindJSON_Valid(t *testing.T) {
	c := newJSONContext(`{"name":"alice","age":30}`)
	var p testPayload
	if err := BindJSON(c, &p); err != nil {
		t.Fatalf("BindJSON failed: %v", err)
	}
	if p.Name != "alice" || p.Age != 30 {
		t.Errorf("got %+v, want {Name:alice Age:30}", p)
	}
}

func TestBindJSON_InvalidJSON(t *testing.T) {
	c := newJSONContext(`{"name":`)
	var p testPayload
	if err := BindJSON(c, &p); err == nil {
		t.Fatal("expected error for invalid JSON, got nil")
	}
}

func TestBindJSON_NilBody(t *testing.T) {
	if err := BindJSON(nil, &testPayload{}); err == nil {
		t.Fatal("expected error for nil context, got nil")
	}

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = &http.Request{Body: nil}
	if err := BindJSON(c, &testPayload{}); err == nil {
		t.Fatal("expected error for nil body, got nil")
	}
}

func TestBindJSON_Validator(t *testing.T) {
	c1 := newJSONContext(`{"name":"bob"}`)
	var v1 validatedPayload
	if err := BindJSON(c1, &v1); err != nil {
		t.Fatalf("expected valid payload, got %v", err)
	}

	c2 := newJSONContext(`{"name":""}`)
	var v2 validatedPayload
	if err := BindJSON(c2, &v2); err == nil {
		t.Fatal("expected validation error, got nil")
	}
}

func TestBindJSONReusable_MultipleReads(t *testing.T) {
	c := newJSONContext(`{"name":"carol","age":25}`)

	var p1 testPayload
	if err := BindJSONReusable(c, &p1); err != nil {
		t.Fatalf("first BindJSONReusable failed: %v", err)
	}
	var p2 testPayload
	if err := BindJSONReusable(c, &p2); err != nil {
		t.Fatalf("second BindJSONReusable failed: %v", err)
	}
	if p1 != p2 || p1.Name != "carol" || p1.Age != 25 {
		t.Errorf("got p1=%+v p2=%+v, want carol/25", p1, p2)
	}
}

func TestBindJSONReusable_InvalidAndNilAndValidator(t *testing.T) {
	if err := BindJSONReusable(nil, &testPayload{}); err == nil {
		t.Fatal("expected error for nil context, got nil")
	}

	cNil, _ := gin.CreateTestContext(httptest.NewRecorder())
	cNil.Request = &http.Request{Body: nil}
	if err := BindJSONReusable(cNil, &testPayload{}); err == nil {
		t.Fatal("expected error for nil body, got nil")
	}

	cBad := newJSONContext(`{bad}`)
	if err := BindJSONReusable(cBad, &testPayload{}); err == nil {
		t.Fatal("expected error for invalid JSON, got nil")
	}

	cVal := newJSONContext(`{"name":""}`)
	if err := BindJSONReusable(cVal, &validatedPayload{}); err == nil {
		t.Fatal("expected validation error, got nil")
	}
}

func newQueryContext(rawURL string) *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	u, _ := url.Parse(rawURL)
	c.Request = &http.Request{
		Method: http.MethodGet,
		URL:    u,
		Header: make(http.Header),
	}
	return c
}

type embeddedQuery struct {
	Page int `form:"page,default=1"`
}

type queryPayload struct {
	embeddedQuery
	Keyword  string        `form:"keyword"`
	Count    int64         `form:"count"`
	UID      uint          `form:"uid"`
	Ratio    float64       `form:"ratio"`
	Enabled  bool          `form:"enabled"`
	Timeout  time.Duration `form:"timeout"`
	NoTag    string
	Ignored  string    `form:"-"`
	OptStr   *string   `form:"opt_str"`
	OptInt   *int      `form:"opt_int"`
	OptBool  *bool     `form:"opt_bool"`
	Tags     []string  `form:"tags"`
	IDs      []int     `form:"ids"`
	Since    time.Time `form:"since"`
}

type validatedQuery struct {
	Name string `form:"name"`
}

func (v *validatedQuery) Validate() error {
	if v.Name == "" {
		return errors.New("name is required")
	}
	return nil
}

func TestBindQuery_AllTypes(t *testing.T) {
	c := newQueryContext("/api?keyword=hello&count=-42&uid=7&ratio=3.5&enabled=true&timeout=5s&NoTag=plain&Ignored=secret&opt_str=hi&opt_int=9&tags=a&tags=b&ids=1&ids=2&since=2026-12-13T10:00:00Z")
	var q queryPayload
	if err := BindQuery(c, &q); err != nil {
		t.Fatalf("BindQuery failed: %v", err)
	}
	if q.Page != 1 {
		t.Errorf("Page = %d, want 1 (default)", q.Page)
	}
	if q.Keyword != "hello" || q.Count != -42 || q.UID != 7 || q.Ratio != 3.5 || !q.Enabled || q.Timeout != 5*time.Second {
		t.Errorf("unexpected scalar fields: %+v", q)
	}
	if q.NoTag != "plain" || q.Ignored != "" {
		t.Errorf("NoTag=%q Ignored=%q", q.NoTag, q.Ignored)
	}
	if q.OptStr == nil || *q.OptStr != "hi" || q.OptInt == nil || *q.OptInt != 9 || q.OptBool != nil {
		t.Errorf("unexpected pointer fields: OptStr=%v OptInt=%v OptBool=%v", q.OptStr, q.OptInt, q.OptBool)
	}
	if len(q.Tags) != 2 || q.Tags[0] != "a" || q.Tags[1] != "b" {
		t.Errorf("Tags = %v, want [a b]", q.Tags)
	}
	if len(q.IDs) != 2 || q.IDs[0] != 1 || q.IDs[1] != 2 {
		t.Errorf("IDs = %v, want [1 2]", q.IDs)
	}
	if q.Since.IsZero() || q.Since.Year() != 2026 {
		t.Errorf("Since = %v, want 2026-12-13", q.Since)
	}
}

func TestBindQuery_Validator(t *testing.T) {
	if err := BindQuery(newQueryContext("/api?name=ok"), &validatedQuery{}); err != nil {
		t.Fatalf("expected valid query, got %v", err)
	}
	if err := BindQuery(newQueryContext("/api"), &validatedQuery{}); err == nil {
		t.Fatal("expected validation error, got nil")
	}
}

func TestBindQuery_Errors(t *testing.T) {
	if err := BindQuery(nil, &queryPayload{}); err == nil {
		t.Fatal("expected error for nil context")
	}
	if err := BindQuery(newQueryContext("/api"), queryPayload{}); err == nil {
		t.Fatal("expected error for non-pointer dst")
	}
	var s string
	if err := BindQuery(newQueryContext("/api"), &s); err == nil {
		t.Fatal("expected error for non-struct pointer dst")
	}
	if err := BindQuery(newQueryContext("/api?count=abc"), &queryPayload{}); err == nil {
		t.Fatal("expected error for invalid int")
	}
	if err := BindQuery(newQueryContext("/api?enabled=maybe"), &queryPayload{}); err == nil {
		t.Fatal("expected error for invalid bool")
	}
	if err := BindQuery(newQueryContext("/api?ratio=nanx"), &queryPayload{}); err == nil {
		t.Fatal("expected error for invalid float")
	}
}

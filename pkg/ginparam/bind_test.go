package ginparam

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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

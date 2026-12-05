package initial

import (
	"errors"
	"reflect"
	"testing"
)

func TestInitAndReverseFiniOrder(t *testing.T) {
	orig := businesses
	businesses = nil
	defer func() { businesses = orig }()

	var order []string
	_ = RegisterWithFini("second", PhaseDefault, func() error {
		order = append(order, "init:second")
		return nil
	}, func() {
		order = append(order, "fini:second")
	})
	_ = RegisterWithFini("first", PhaseZero, func() error {
		order = append(order, "init:first")
		return nil
	}, func() {
		order = append(order, "fini:first")
	})
	_ = Register("no-fini", PhaseFinal, func() error {
		order = append(order, "init:no-fini")
		return nil
	})

	if err := Init(); err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	Fini()

	want := []string{
		"init:first",
		"init:second",
		"init:no-fini",
		"fini:second",
		"fini:first",
	}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("unexpected lifecycle order: got %v, want %v", order, want)
	}
}

func TestFiniSkipsUninitialized(t *testing.T) {
	orig := businesses
	businesses = nil
	defer func() { businesses = orig }()

	var finiCalled []string
	_ = RegisterWithFini("ok", 1, func() error {
		return nil
	}, func() {
		finiCalled = append(finiCalled, "ok")
	})
	_ = RegisterWithFini("fail", 2, func() error {
		return errors.New("boom")
	}, func() {
		finiCalled = append(finiCalled, "fail")
	})
	_ = RegisterWithFini("never", 3, func() error {
		return nil
	}, func() {
		finiCalled = append(finiCalled, "never")
	})

	if err := Init(); err == nil {
		t.Fatal("expected Init to fail")
	}
	Fini()

	if !reflect.DeepEqual(finiCalled, []string{"ok"}) {
		t.Fatalf("expected only initialized module to run Fini, got %v", finiCalled)
	}
}

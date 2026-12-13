package dev

import (
	"sync"
	"testing"
)

func TestGetDeviceIDCustomProvider(t *testing.T) {
	t.Cleanup(func() {
		SetDeviceIDProvider(nil)
		SetDeviceIDTransform(nil)
	})

	defaultID := defaultGetDeviceID()
	if got := GetDeviceID(); got != defaultID {
		t.Fatalf("expected default device ID %q, got %q", defaultID, got)
	}

	SetDeviceIDProvider(func() string {
		return "  custom-device-123  "
	})
	if got := GetDeviceID(); got != "custom-device-123" {
		t.Fatalf("expected trimmed custom device ID %q, got %q", "custom-device-123", got)
	}

	SetDeviceIDProvider(func() string {
		return ""
	})
	if got := GetDeviceID(); got != defaultID {
		t.Fatalf("expected fallback to default %q on empty string, got %q", defaultID, got)
	}

	SetDeviceIDProvider(func() string {
		return "   \t\n "
	})
	if got := GetDeviceID(); got != defaultID {
		t.Fatalf("expected fallback to default %q on whitespace string, got %q", defaultID, got)
	}

	// Passing GetDeviceID itself must not cause recursion.
	SetDeviceIDProvider(GetDeviceID)
	if got := GetDeviceID(); got != defaultID {
		t.Fatalf("expected default %q when passing GetDeviceID as provider, got %q", defaultID, got)
	}

	SetDeviceIDProvider(nil)
	if got := GetDeviceID(); got != defaultID {
		t.Fatalf("expected default %q after resetting provider to nil, got %q", defaultID, got)
	}
}

func TestGetDeviceIDTransform(t *testing.T) {
	t.Cleanup(func() {
		SetDeviceIDProvider(nil)
		SetDeviceIDTransform(nil)
	})

	defaultID := defaultGetDeviceID()
	if defaultID != "" {
		SetDeviceIDTransform(func(raw string) string {
			return "  enc:" + raw + "  "
		})
		if got, want := GetDeviceID(), "enc:"+defaultID; got != want {
			t.Fatalf("expected transformed default ID %q, got %q", want, got)
		}
	}

	SetDeviceIDProvider(func() string {
		return "raw-dev-001"
	})
	SetDeviceIDTransform(func(raw string) string {
		return "  hash(" + raw + ")  "
	})
	if got, want := GetDeviceID(), "hash(raw-dev-001)"; got != want {
		t.Fatalf("expected transformed provider ID %q, got %q", want, got)
	}

	// Empty or whitespace transform output falls back to raw.
	SetDeviceIDTransform(func(raw string) string {
		return ""
	})
	if got := GetDeviceID(); got != "raw-dev-001" {
		t.Fatalf("expected fallback to raw %q on empty transform, got %q", "raw-dev-001", got)
	}

	SetDeviceIDTransform(func(raw string) string {
		return "  \t\n "
	})
	if got := GetDeviceID(); got != "raw-dev-001" {
		t.Fatalf("expected fallback to raw %q on whitespace transform, got %q", "raw-dev-001", got)
	}

	SetDeviceIDTransform(nil)
	if got := GetDeviceID(); got != "raw-dev-001" {
		t.Fatalf("expected raw %q after disabling transform, got %q", "raw-dev-001", got)
	}
}

func TestGetDeviceIDCustomProviderConcurrent(t *testing.T) {
	t.Cleanup(func() {
		SetDeviceIDProvider(nil)
		SetDeviceIDTransform(nil)
	})

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			if idx%2 == 0 {
				SetDeviceIDProvider(func() string {
					return "concurrent-id"
				})
				SetDeviceIDTransform(func(raw string) string {
					return "enc:" + raw
				})
			} else {
				SetDeviceIDProvider(nil)
				SetDeviceIDTransform(nil)
			}
			_ = GetDeviceID()
		}(i)
	}
	wg.Wait()
}

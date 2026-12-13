package dev

import (
	"reflect"
	"strings"
	"sync"
)

var (
	customDeviceIDMu        sync.RWMutex
	customDeviceIDProvider  func() string
	customDeviceIDTransform func(string) string
)

// SetDeviceIDProvider registers a custom DeviceID provider for GetDeviceID.
// Passing nil (or GetDeviceID itself) resets GetDeviceID to the platform default implementation.
// If the registered provider returns an empty or whitespace-only string,
// GetDeviceID falls back to the platform default implementation.
func SetDeviceIDProvider(fn func() string) {
	if fn != nil && reflect.ValueOf(fn).Pointer() == reflect.ValueOf(GetDeviceID).Pointer() {
		fn = nil
	}
	customDeviceIDMu.Lock()
	customDeviceIDProvider = fn
	customDeviceIDMu.Unlock()
}

// SetDeviceIDTransform registers a post-processing transform (such as hashing or encryption)
// applied to the non-empty raw DeviceID returned by the provider or platform default.
// Passing nil disables the transform. If fn returns an empty or whitespace-only string,
// GetDeviceID falls back to returning the raw DeviceID.
func SetDeviceIDTransform(fn func(raw string) string) {
	customDeviceIDMu.Lock()
	customDeviceIDTransform = fn
	customDeviceIDMu.Unlock()
}

// GetDeviceID returns the DeviceID from the registered provider (or platform default),
// optionally post-processed by the registered transform.
func GetDeviceID() string {
	customDeviceIDMu.RLock()
	provider := customDeviceIDProvider
	transform := customDeviceIDTransform
	customDeviceIDMu.RUnlock()

	var raw string
	if provider != nil {
		raw = strings.TrimSpace(provider())
	}
	if raw == "" {
		raw = defaultGetDeviceID()
	}

	if raw != "" && transform != nil {
		if out := strings.TrimSpace(transform(raw)); out != "" {
			return out
		}
	}
	return raw
}

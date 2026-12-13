package xstream

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/open-cmi/gobase/essential/logger"
	"github.com/open-cmi/gobase/initial"
	pkgxstream "github.com/open-cmi/gobase/pkg/xstream"
)

// EventHandler handles a decoded xstream event.
type EventHandler = pkgxstream.EventHandler

// Message represents the JSON envelope received from an xstream sender.
type Message = pkgxstream.Message

var (
	mu              sync.RWMutex
	handlers        = make(map[string]EventHandler)
	defaultReceiver *pkgxstream.Receiver
	cancelFunc      context.CancelFunc
	doneCh          chan struct{}
)

// RegisterHandler registers an event callback for a specific event name.
// It returns an error if the event name is empty, fn is nil, or the event is already registered.
func RegisterHandler(event string, fn EventHandler) error {
	if strings.TrimSpace(event) == "" {
		return errors.New("xstream event name is required")
	}
	if fn == nil {
		return errors.New("xstream event handler is required")
	}

	mu.Lock()
	defer mu.Unlock()
	if _, exists := handlers[event]; exists {
		return fmt.Errorf("xstream handler for event %q already registered", event)
	}
	handlers[event] = fn
	if defaultReceiver != nil {
		defaultReceiver.RegisterHandler(event, fn)
	}
	return nil
}

// Default returns the initialized global xstream Receiver, or nil if not configured/started.
func Default() *pkgxstream.Receiver {
	mu.RLock()
	defer mu.RUnlock()
	return defaultReceiver
}

// Init initializes and starts the global xstream Receiver if channel is configured.
func Init() error {
	ch := strings.TrimSpace(gConf.Channel)
	if ch == "" {
		return nil
	}

	Fini()

	r := pkgxstream.NewReceiver(gConf.Method, ch, pkgxstream.WithLogger(logger.Default()))

	mu.Lock()
	for event, fn := range handlers {
		r.RegisterHandler(event, fn)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	defaultReceiver = r
	cancelFunc = cancel
	doneCh = done
	mu.Unlock()

	go func() {
		defer close(done)
		if err := r.Start(ctx); err != nil && ctx.Err() == nil {
			logger.Errorf("[xstream] receiver exited with error: %v", err)
		}
	}()

	return nil
}

// Fini stops the global xstream Receiver during gobase shutdown.
func Fini() {
	mu.Lock()
	cancel := cancelFunc
	done := doneCh
	defaultReceiver = nil
	cancelFunc = nil
	doneCh = nil
	mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
	}
}

func init() {
	_ = initial.RegisterWithFini("xstream", initial.PhaseDefault, Init, Fini)
}

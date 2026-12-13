package xstream

import (
	"context"
	"strings"
	"time"

	"github.com/open-cmi/gobase/essential/logger"
	"github.com/open-cmi/gobase/initial"
	pkgxstream "github.com/open-cmi/gobase/pkg/xstream"
)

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

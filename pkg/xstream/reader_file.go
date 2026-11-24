package xstream

import (
	"context"
	"io"
	"strings"
	"time"

	"github.com/nxadm/tail"
	"github.com/open-cmi/gobase/essential/logger"
)

func init() {
	RegisterReader("file", readFile)
}

func readFile(ctx context.Context, channel string, onMessage func([]byte)) error {
	filePath := strings.TrimPrefix(channel, "file://")
	logger.Infof("[xstream] file tail listener started on %s", filePath)

	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		t, err := tail.TailFile(filePath, tail.Config{
			Follow:    true,
			ReOpen:    true,
			MustExist: false,
			Location:  &tail.SeekInfo{Offset: 0, Whence: io.SeekEnd},
			Logger:    tail.DiscardingLogger,
		})
		if err != nil {
			logger.Errorf("[xstream] tail file %s failed: %v", filePath, err)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Second):
			}
			continue
		}

		done := make(chan struct{})
		go func() {
			select {
			case <-ctx.Done():
				_ = t.Stop()
			case <-done:
			}
		}()

		for line := range t.Lines {
			if line == nil {
				continue
			}
			if line.Err != nil {
				logger.Warnf("[xstream] tail line error on %s: %v", filePath, line.Err)
				continue
			}
			trimmed := strings.TrimSpace(line.Text)
			if trimmed != "" {
				onMessage([]byte(trimmed))
			}
		}

		close(done)
		_ = t.Stop()
		t.Cleanup()

		if ctx.Err() != nil {
			return ctx.Err()
		}
		time.Sleep(time.Second)
	}
}

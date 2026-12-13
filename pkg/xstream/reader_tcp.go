package xstream

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"time"
)

func init() {
	RegisterReader("tcp", readTCP)
}

func openStreamListener(channel string) (net.Listener, error) {
	if strings.HasPrefix(channel, "unix://") || strings.HasPrefix(channel, "/") || strings.HasSuffix(channel, ".sock") {
		sockPath := strings.TrimPrefix(channel, "unix://")
		_ = os.Remove(sockPath)
		return net.Listen("unix", sockPath)
	}

	addrStr := strings.TrimPrefix(channel, "tcp://")
	return net.Listen("tcp", addrStr)
}

func readTCP(ctx context.Context, channel string, onMessage func([]byte), log Logger) error {
	if log == nil {
		log = NopLogger{}
	}
	ln, err := openStreamListener(channel)
	if err != nil {
		return err
	}
	defer ln.Close()

	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()

	log.Infof("[xstream] stream listener started on %s", channel)
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			log.Warnf("[xstream] stream accept failed: %v", err)
			time.Sleep(time.Second)
			continue
		}
		go handleStreamConn(ctx, conn, onMessage, log)
	}
}

func handleStreamConn(ctx context.Context, conn net.Conn, onMessage func([]byte), log Logger) {
	defer conn.Close()

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-done:
		}
	}()

	reader := bufio.NewReaderSize(conn, 64*1024)
	for {
		line, err := reader.ReadBytes('\n')
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) > 0 {
			onMessage(trimmed)
		}
		if err != nil {
			if !errors.Is(err, io.EOF) && ctx.Err() == nil {
				log.Debugf("[xstream] stream conn closed: %v", err)
			}
			return
		}
	}
}

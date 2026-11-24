package xstream

import (
	"context"
	"net"
	"os"
	"strings"
	"time"

	"github.com/open-cmi/gobase/essential/logger"
)

func init() {
	RegisterReader("udp", readUDP)
}

func isUnixChannel(channel string) bool {
	return strings.HasPrefix(channel, "unix://") ||
		strings.HasPrefix(channel, "unixgram://") ||
		strings.HasPrefix(channel, "/") ||
		strings.HasSuffix(channel, ".sock")
}

func openPacketConn(channel string) (net.PacketConn, error) {
	if isUnixChannel(channel) {
		sockPath := strings.TrimPrefix(channel, "unix://")
		sockPath = strings.TrimPrefix(sockPath, "unixgram://")
		_ = os.Remove(sockPath)
		addr, err := net.ResolveUnixAddr("unixgram", sockPath)
		if err != nil {
			return nil, err
		}
		return net.ListenUnixgram("unixgram", addr)
	}

	addrStr := strings.TrimPrefix(channel, "udp://")
	addrStr = strings.TrimPrefix(addrStr, "tcp://")
	udpAddr, err := net.ResolveUDPAddr("udp", addrStr)
	if err != nil {
		return nil, err
	}
	return net.ListenUDP("udp", udpAddr)
}

func readUDP(ctx context.Context, channel string, onMessage func([]byte)) error {
	conn, err := openPacketConn(channel)
	if err != nil {
		return err
	}
	defer conn.Close()

	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	logger.Infof("[xstream] packet listener started on %s", channel)
	buf := make([]byte, 65535)
	for {
		n, _, err := conn.ReadFrom(buf)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			logger.Errorf("[xstream] recv packet failed: %v", err)
			time.Sleep(time.Second)
			continue
		}
		if n > 0 {
			onMessage(buf[:n])
		}
	}
}

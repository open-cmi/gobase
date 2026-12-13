//go:build zmq

package xstream

import (
	"context"
	"time"

	"github.com/pebbe/zmq4"
)

func init() {
	RegisterReader("zmq", readZMQ)
}

func readZMQ(ctx context.Context, channel string, onMessage func([]byte), log Logger) error {
	if log == nil {
		log = NopLogger{}
	}
	pull, err := zmq4.NewSocket(zmq4.PULL)
	if err != nil {
		return err
	}
	defer pull.Close()

	_ = pull.SetRcvhwm(50000)
	_ = pull.SetRcvtimeo(500 * time.Millisecond)
	if err := pull.Bind(channel); err != nil {
		return err
	}
	log.Infof("[xstream] zmq pull listening on %s", channel)

	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		msgs, err := pull.RecvMessage(0)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			continue
		}
		for _, msg := range msgs {
			onMessage([]byte(msg))
		}
	}
}

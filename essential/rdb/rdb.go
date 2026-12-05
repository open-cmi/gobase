package rdb

import (
	"context"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/open-cmi/gobase/essential/logger"
	"github.com/open-cmi/gobase/initial"
)

type Client struct {
	Index int
	Mutex sync.Mutex
	Conn  *redis.Client
}

var gClientPoolMutex sync.RWMutex
var gClientPool map[int]*Client = make(map[int]*Client)

// GetClient get client
func GetClient(dbIndex int) *Client {
	if gConf.Host == "" || gConf.Port == 0 {
		return nil
	}

	if dbIndex < 0 || dbIndex > 15 {
		logger.Errorf("dbIndex should be between 0 and 15\n")
		return nil
	}

	gClientPoolMutex.RLock()
	c, ok := gClientPool[dbIndex]
	gClientPoolMutex.RUnlock()
	if ok {
		return c
	}

	gClientPoolMutex.Lock()
	defer gClientPoolMutex.Unlock()
	if c, ok := gClientPool[dbIndex]; ok {
		return c
	}

	addr := net.JoinHostPort(gConf.Host, strconv.Itoa(gConf.Port))
	cli := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: gConf.Password,
		DB:       dbIndex,
	})
	if cli == nil {
		return nil
	}
	c = &Client{
		Index: dbIndex,
		Conn:  cli,
	}
	gClientPool[dbIndex] = c
	return c
}

func (c *Client) Reconnect() error {
	c.Mutex.Lock()
	defer c.Mutex.Unlock()

	addr := net.JoinHostPort(gConf.Host, strconv.Itoa(gConf.Port))
	cli := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: gConf.Password,
		DB:       c.Index,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := cli.Ping(ctx).Result(); err != nil {
		_ = cli.Close()
		return err
	}

	old := c.Conn
	c.Conn = cli
	if old != nil {
		_ = old.Close()
	}
	return nil
}

// Close closes all pooled Redis clients.
func Close() {
	gClientPoolMutex.Lock()
	defer gClientPoolMutex.Unlock()
	for idx, c := range gClientPool {
		c.Mutex.Lock()
		if c.Conn != nil {
			_ = c.Conn.Close()
			c.Conn = nil
		}
		c.Mutex.Unlock()
		delete(gClientPool, idx)
	}
}

func init() {
	_ = initial.RegisterWithFini("rdb", initial.PhaseEssential, func() error { return nil }, Close)
}

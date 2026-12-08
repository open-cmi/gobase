package logsink

import (
	"encoding/json"

	"github.com/open-cmi/gobase/essential/config"
)

const (
	TypeVictoriaLogs = "victorialogs"
	TypeNoop         = "noop"
)

// Config defines settings for the logsink backend.
type Config struct {
	Type          string `json:"type,omitempty"`
	Endpoint      string `json:"endpoint,omitempty"`
	BatchSize     int    `json:"batch_size,omitempty"`
	FlushInterval int    `json:"flush_interval,omitempty"` // milliseconds
	QueueSize     int    `json:"queue_size,omitempty"`
	Timeout       int    `json:"timeout,omitempty"` // seconds
}

var gConf = Config{
	Type:          TypeVictoriaLogs,
	Endpoint:      "http://127.0.0.1:9428",
	BatchSize:     500,
	FlushInterval: 1000,
	QueueSize:     10000,
	Timeout:       10,
}

func normalizeConfig(c Config) Config {
	if c.Type == "" {
		c.Type = TypeVictoriaLogs
	}
	if c.Endpoint == "" {
		c.Endpoint = "http://127.0.0.1:9428"
	}
	if c.BatchSize <= 0 {
		c.BatchSize = 500
	}
	if c.FlushInterval <= 0 {
		c.FlushInterval = 1000
	}
	if c.QueueSize <= 0 {
		c.QueueSize = 10000
	}
	if c.Timeout <= 0 {
		c.Timeout = 10
	}
	return c
}

// Parse unmarshals the logsink section from config.json.
func Parse(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &gConf); err != nil {
			return err
		}
	}
	gConf = normalizeConfig(gConf)
	return nil
}

// SaveConfig marshals the current logsink configuration.
func SaveConfig() json.RawMessage {
	v, _ := json.Marshal(gConf)
	return v
}

func init() {
	config.RegisterConfig("logsink", Parse, SaveConfig)
}

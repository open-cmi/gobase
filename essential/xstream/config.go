package xstream

import (
	"encoding/json"

	"github.com/open-cmi/gobase/essential/config"
	pkgxstream "github.com/open-cmi/gobase/pkg/xstream"
)

// Config defines the xstream transport configuration.
type Config = pkgxstream.Config

var gConf Config

// Parse unmarshals the xstream section from config.json.
func Parse(raw json.RawMessage) error {
	if len(raw) == 0 {
		gConf = Config{}
		return nil
	}
	var cfg Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return err
	}
	gConf = cfg
	return nil
}

// SaveConfig marshals the current xstream configuration.
func SaveConfig() json.RawMessage {
	v, _ := json.Marshal(gConf)
	return v
}

func init() {
	_ = config.RegisterConfig("xstream", Parse, SaveConfig)
}

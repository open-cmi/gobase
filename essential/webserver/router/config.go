package router

import (
	"encoding/json"

	"github.com/open-cmi/gobase/essential/config"
)

type Conf struct {
	Auth bool `json:"auth"`
}

var gRouterConf Conf

func Parse(mess json.RawMessage) error {
	return json.Unmarshal(mess, &gRouterConf)
}

func Save() json.RawMessage {
	v, _ := json.Marshal(gRouterConf)
	return v
}

func init() {
	config.RegisterConfig("router", Parse, Save)
}

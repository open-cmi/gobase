package logger

import (
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/open-cmi/gobase/essential/config"
	"github.com/open-cmi/gobase/pkg/eyas"
	"github.com/open-cmi/gobase/pkg/logx"
)

type Config struct {
	Level string `json:"level"`
	Path  string `json:"path,omitempty"`
}

var gConf Config

func applyLogger() {
	level := logx.Info
	switch gConf.Level {
	case "debug":
		level = logx.Debug
	case "info":
		level = logx.Info
	case "warn":
		level = logx.Warn
	case "error":
		level = logx.Error
	}

	logPath := gConf.Path
	if logPath != "" && logPath != "stdout" && strings.HasPrefix(logPath, ".") {
		rp := eyas.GetWorkingDir()
		logPath = filepath.Join(rp, logPath)
	}

	newLogger := logx.NewLogger(&logx.Option{
		Dir:        logPath,
		Compress:   true,
		Level:      level,
		ReserveDay: 30,
		Stdout:     config.IsDebug(),
	})
	old := gbaseLogger.Swap(newLogger)
	if old != nil {
		_ = old.Close()
	}
}

func GetLogDir() string {
	logPath := gConf.Path
	if logPath != "" && logPath != "stdout" && strings.HasPrefix(logPath, ".") {
		rp := eyas.GetWorkingDir()
		logPath = filepath.Join(rp, logPath)
	}
	return logPath
}

func Parse(raw json.RawMessage) error {
	err := json.Unmarshal(raw, &gConf)
	if err != nil {
		return err
	}

	applyLogger()
	return nil
}

func Save() json.RawMessage {
	raw, _ := json.Marshal(&gConf)
	return raw
}

func Close() {
	if l := gbaseLogger.Load(); l != nil {
		_ = l.Close()
	}
}

func init() {
	gConf.Level = "debug"
	gbaseLogger.Store(logx.NewLogger(&logx.Option{
		Dir:    "",
		Level:  logx.Debug,
		Stdout: true,
	}))
	config.RegisterConfig("log", Parse, Save)
}

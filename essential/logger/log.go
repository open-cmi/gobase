package logger

import (
	"sync/atomic"

	"github.com/open-cmi/gobase/pkg/logx"
)

var gbaseLogger atomic.Pointer[logx.Logger]

func getLogger() *logx.Logger {
	return gbaseLogger.Load()
}

func Error(v ...interface{})                 { getLogger().Error(v...) }
func Errorf(format string, v ...interface{}) { getLogger().Errorf(format, v...) }
func Warn(v ...interface{})                  { getLogger().Warn(v...) }
func Warnf(format string, v ...interface{})  { getLogger().Warnf(format, v...) }
func Info(v ...interface{})                  { getLogger().Info(v...) }
func Infof(format string, v ...interface{})  { getLogger().Infof(format, v...) }
func Debug(v ...interface{})                 { getLogger().Debug(v...) }
func Debugf(format string, v ...interface{}) { getLogger().Debugf(format, v...) }

// Proxy forwards log calls to the current global logger, safe across config reloads.
type Proxy struct{}

func (Proxy) Error(v ...interface{})                 { Error(v...) }
func (Proxy) Errorf(format string, v ...interface{}) { Errorf(format, v...) }
func (Proxy) Warn(v ...interface{})                  { Warn(v...) }
func (Proxy) Warnf(format string, v ...interface{})  { Warnf(format, v...) }
func (Proxy) Info(v ...interface{})                  { Info(v...) }
func (Proxy) Infof(format string, v ...interface{})  { Infof(format, v...) }
func (Proxy) Debug(v ...interface{})                 { Debug(v...) }
func (Proxy) Debugf(format string, v ...interface{}) { Debugf(format, v...) }

// Default returns a Proxy that delegates to the global logger.
func Default() Proxy { return Proxy{} }

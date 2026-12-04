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

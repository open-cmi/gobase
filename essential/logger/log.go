package logger

import "github.com/open-cmi/gobase/pkg/logx"

var gbaseLogger *logx.Logger

func Error(v ...interface{})                 { gbaseLogger.Error(v...) }
func Errorf(format string, v ...interface{}) { gbaseLogger.Errorf(format, v...) }
func Warn(v ...interface{})                  { gbaseLogger.Warn(v...) }
func Warnf(format string, v ...interface{})  { gbaseLogger.Warnf(format, v...) }
func Info(v ...interface{})                  { gbaseLogger.Info(v...) }
func Infof(format string, v ...interface{})  { gbaseLogger.Infof(format, v...) }
func Debug(v ...interface{})                 { gbaseLogger.Debug(v...) }
func Debugf(format string, v ...interface{}) { gbaseLogger.Debugf(format, v...) }

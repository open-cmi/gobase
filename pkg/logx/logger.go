package logx

import (
	"io"
	"log"
	"os"

	"github.com/open-cmi/gobase/pkg/timewriter"
)

type Level uint8

const (
	Debug Level = iota
	Info
	Warn
	Error
)

type Option struct {
	Dir        string
	Level      Level
	Compress   bool
	ReserveDay int
	Stdout     bool
}

type Logger struct {
	printer map[Level]*log.Logger
	option  Option
}

type colorWriter struct {
	w     io.Writer
	color string
}

func (cw *colorWriter) Write(p []byte) (int, error) {
	if cw.color == "" {
		return cw.w.Write(p)
	}
	colored := make([]byte, 0, len(cw.color)+len(p)+4)
	colored = append(colored, cw.color...)
	colored = append(colored, p...)
	colored = append(colored, "\033[0m"...)
	if _, err := cw.w.Write(colored); err != nil {
		return 0, err
	}
	return len(p), nil
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return (info.Mode() & os.ModeCharDevice) != 0
}

func newLevelWriter(fileWriter io.Writer, useStdout bool, color string) io.Writer {
	var stdoutWriter io.Writer
	if useStdout {
		if isTerminal(os.Stdout) {
			stdoutWriter = &colorWriter{w: os.Stdout, color: color}
		} else {
			stdoutWriter = os.Stdout
		}
	}
	if fileWriter != nil && stdoutWriter != nil {
		return io.MultiWriter(stdoutWriter, fileWriter)
	}
	if fileWriter != nil {
		return fileWriter
	}
	if stdoutWriter != nil {
		return stdoutWriter
	}
	return io.Discard
}

func NewLogger(option *Option) *Logger {
	var logger Logger

	var fileWriter io.Writer
	useStdout := true
	if option.Dir != "" && option.Dir != "stdout" {
		fileWriter = &timewriter.TimeWriter{
			Dir:        option.Dir,        // 日志路径
			Compress:   option.Compress,   // 是否压缩
			ReserveDay: option.ReserveDay, // 老化天数
		}
		useStdout = option.Stdout
	}

	logger.printer = make(map[Level]*log.Logger, 4)
	logger.printer[Debug] = log.New(newLevelWriter(fileWriter, useStdout, "\033[36m"), "[DEBUG] ", log.Ldate|log.Lmicroseconds)
	logger.printer[Info] = log.New(newLevelWriter(fileWriter, useStdout, "\033[32m"), "[INFO] ", log.Ldate|log.Lmicroseconds)
	logger.printer[Warn] = log.New(newLevelWriter(fileWriter, useStdout, "\033[33m"), "[WARN] ", log.Ldate|log.Lmicroseconds)
	logger.printer[Error] = log.New(newLevelWriter(fileWriter, useStdout, "\033[31m"), "[ERROR] ", log.Ldate|log.Lmicroseconds)

	logger.option = *option
	return &logger
}

func (l *Logger) SetLevel(level Level) {
	if level > Error {
		l.option.Level = Error
		return
	}

	l.option.Level = level
}

func (l *Logger) Printf(level Level, format string, args ...interface{}) {
	if level < l.option.Level || level > Error {
		return
	}

	printer := l.printer[level]
	printer.Printf(format, args...)
}

func (l *Logger) Println(level Level, args ...interface{}) {
	if level < l.option.Level || level > Error {
		return
	}

	printer := l.printer[level]
	printer.Println(args...)
}

func (l *Logger) Debugf(format string, args ...interface{}) {
	if Debug < l.option.Level {
		return
	}

	printer := l.printer[Debug]
	printer.Printf(format, args...)
}

func (l *Logger) Debug(args ...interface{}) {
	if Debug < l.option.Level {
		return
	}

	printer := l.printer[Debug]
	printer.Println(args...)
}

func (l *Logger) Infof(format string, args ...interface{}) {
	if Info < l.option.Level {
		return
	}
	printer := l.printer[Info]
	printer.Printf(format, args...)
}

func (l *Logger) Info(args ...interface{}) {
	if Info < l.option.Level {
		return
	}
	printer := l.printer[Info]
	printer.Println(args...)
}

func (l *Logger) Warnf(format string, args ...interface{}) {
	if Warn < l.option.Level {
		return
	}
	printer := l.printer[Warn]
	printer.Printf(format, args...)
}

func (l *Logger) Warn(args ...interface{}) {
	if Warn < l.option.Level {
		return
	}
	printer := l.printer[Warn]
	printer.Println(args...)
}

func (l *Logger) Errorf(format string, args ...interface{}) {
	if Error < l.option.Level {
		return
	}
	printer := l.printer[Error]
	printer.Printf(format, args...)
}

func (l *Logger) Error(args ...interface{}) {
	if Error < l.option.Level {
		return
	}
	printer := l.printer[Error]
	printer.Println(args...)
}

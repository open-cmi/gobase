package logx

import (
	"io"
	"log"
	"os"
	"sync"
	"sync/atomic"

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
	printer    map[Level]*log.Logger
	option     Option
	level      atomic.Uint32
	fileCloser io.Closer
}

type syncWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (sw *syncWriter) Write(p []byte) (int, error) {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	return sw.w.Write(p)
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

func newLevelWriter(fileWriter io.Writer, stdoutWriter io.Writer, color string) io.Writer {
	var sw io.Writer
	if stdoutWriter != nil {
		if isTerminal(os.Stdout) {
			sw = &syncWriter{w: &colorWriter{w: stdoutWriter, color: color}}
		} else {
			sw = stdoutWriter
		}
	}
	if fileWriter != nil && sw != nil {
		return io.MultiWriter(sw, fileWriter)
	}
	if fileWriter != nil {
		return fileWriter
	}
	if sw != nil {
		return sw
	}
	return io.Discard
}

func NewLogger(option *Option) *Logger {
	if option == nil {
		option = &Option{Level: Info, Stdout: true}
	}
	var logger Logger

	var fileWriter *timewriter.TimeWriter
	var fw io.Writer
	useStdout := true
	if option.Dir != "" && option.Dir != "stdout" {
		fileWriter = &timewriter.TimeWriter{
			Dir:        option.Dir,        // 日志路径
			Compress:   option.Compress,   // 是否压缩
			ReserveDay: option.ReserveDay, // 老化天数
		}
		fw = fileWriter
		logger.fileCloser = fileWriter
		useStdout = option.Stdout
	}

	var sharedStdout io.Writer
	if useStdout {
		sharedStdout = &syncWriter{w: os.Stdout}
	}

	logger.printer = make(map[Level]*log.Logger, 4)
	logger.printer[Debug] = log.New(newLevelWriter(fw, sharedStdout, "\033[36m"), "[DEBUG] ", log.Ldate|log.Lmicroseconds)
	logger.printer[Info] = log.New(newLevelWriter(fw, sharedStdout, "\033[32m"), "[INFO] ", log.Ldate|log.Lmicroseconds)
	logger.printer[Warn] = log.New(newLevelWriter(fw, sharedStdout, "\033[33m"), "[WARN] ", log.Ldate|log.Lmicroseconds)
	logger.printer[Error] = log.New(newLevelWriter(fw, sharedStdout, "\033[31m"), "[ERROR] ", log.Ldate|log.Lmicroseconds)

	logger.option = *option
	logger.level.Store(uint32(option.Level))
	return &logger
}

// Close closes any underlying file writer.
func (l *Logger) Close() error {
	if l.fileCloser != nil {
		return l.fileCloser.Close()
	}
	return nil
}

func (l *Logger) SetLevel(level Level) {
	if level > Error {
		l.level.Store(uint32(Error))
		return
	}

	l.level.Store(uint32(level))
}

func (l *Logger) Printf(level Level, format string, args ...interface{}) {
	if uint32(level) < l.level.Load() || level > Error {
		return
	}

	printer := l.printer[level]
	printer.Printf(format, args...)
}

func (l *Logger) Println(level Level, args ...interface{}) {
	if uint32(level) < l.level.Load() || level > Error {
		return
	}

	printer := l.printer[level]
	printer.Println(args...)
}

func (l *Logger) Debugf(format string, args ...interface{}) {
	if uint32(Debug) < l.level.Load() {
		return
	}

	printer := l.printer[Debug]
	printer.Printf(format, args...)
}

func (l *Logger) Debug(args ...interface{}) {
	if uint32(Debug) < l.level.Load() {
		return
	}

	printer := l.printer[Debug]
	printer.Println(args...)
}

func (l *Logger) Infof(format string, args ...interface{}) {
	if uint32(Info) < l.level.Load() {
		return
	}
	printer := l.printer[Info]
	printer.Printf(format, args...)
}

func (l *Logger) Info(args ...interface{}) {
	if uint32(Info) < l.level.Load() {
		return
	}
	printer := l.printer[Info]
	printer.Println(args...)
}

func (l *Logger) Warnf(format string, args ...interface{}) {
	if uint32(Warn) < l.level.Load() {
		return
	}
	printer := l.printer[Warn]
	printer.Printf(format, args...)
}

func (l *Logger) Warn(args ...interface{}) {
	if uint32(Warn) < l.level.Load() {
		return
	}
	printer := l.printer[Warn]
	printer.Println(args...)
}

func (l *Logger) Errorf(format string, args ...interface{}) {
	if uint32(Error) < l.level.Load() {
		return
	}
	printer := l.printer[Error]
	printer.Printf(format, args...)
}

func (l *Logger) Error(args ...interface{}) {
	if uint32(Error) < l.level.Load() {
		return
	}
	printer := l.printer[Error]
	printer.Println(args...)
}

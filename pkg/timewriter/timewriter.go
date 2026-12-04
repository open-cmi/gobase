package timewriter

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// io.WriteCloser
var _ io.WriteCloser = (*TimeWriter)(nil)

const (
	compressSuffix = ".gz"
	timeFormat     = "2006-01-02 15:04:05"
	dateFormat     = "20060102"
)

type TimeWriter struct {
	Dir           string
	Compress      bool
	ReserveDay    int
	LogFilePrefix string

	curFilename string
	file        *os.File
	mu          sync.Mutex
	millCh      chan bool
	closed      bool

	// 缓存当前日期的字符串，避免每次 Write 都重新格式化
	curDateStr string
}

func (l *TimeWriter) dir() string {
	if l.Dir != "" {
		return l.Dir
	}
	return os.TempDir()
}

func (l *TimeWriter) Write(p []byte) (n int, err error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.file == nil {
		if err = l.openExistingOrNew(len(p)); err != nil {
			fmt.Printf("write fail, msg(%s)\n", err)
			return 0, err
		}
	}

	// 优化：仅在日期字符串变化时才尝试 rotate
	now := time.Now()
	if l.curDateStr != now.Format(dateFormat) {
		if err = l.rotate(); err != nil {
			return 0, err
		}
	}

	n, err = l.file.Write(p)

	return n, err
}

func (l *TimeWriter) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closed = true
	if l.millCh != nil {
		close(l.millCh)
		l.millCh = nil
	}
	return l.close()
}

func (l *TimeWriter) Rotate() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.rotate()
}

func (l *TimeWriter) close() error {
	if l.file == nil {
		return nil
	}
	err := l.file.Close()
	l.file = nil
	return err
}

func (l *TimeWriter) rotate() error {
	if err := l.close(); err != nil {
		return err
	}
	if err := l.openNew(); err != nil {
		return err
	}

	l.mill()
	return nil
}

func (l *TimeWriter) oldLogFiles() ([]logInfo, error) {
	dir := l.dir()
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("can't read log file directory: %s", err)
	}
	logFiles := []logInfo{}

	prefix, ext := l.prefixAndExt()
	l.mu.Lock()
	curName := filepath.Base(l.curFilename)
	l.mu.Unlock()

	for _, f := range files {
		if f.IsDir() {
			continue
		}
		name := f.Name()
		if name == curName {
			continue
		}

		// os.ReadDir 返回的是 os.DirEntry，需要通过 Info() 获取 os.FileInfo
		info, err := f.Info()
		if err != nil {
			continue // 无法获取文件信息则跳过
		}

		if t, err := l.timeFromName(name, prefix, ext); err == nil {
			logFiles = append(logFiles, logInfo{timestamp: t, FileInfo: info})
			continue
		}
		if t, err := l.timeFromName(name, prefix, ext+compressSuffix); err == nil {
			logFiles = append(logFiles, logInfo{timestamp: t, FileInfo: info})
			continue
		}
	}

	sort.Sort(byFormatTime(logFiles))

	return logFiles, nil
}

func (l *TimeWriter) timeFromName(filename, prefix, ext string) (time.Time, error) {
	if !strings.HasPrefix(filename, prefix) {
		return time.Time{}, errors.New("mismatched prefix")
	}
	if !strings.HasSuffix(filename, ext) {
		return time.Time{}, errors.New("mismatched extension")
	}
	ts := filename[len(prefix) : len(filename)-len(ext)]
	if len(ts) != 8 {
		return time.Time{}, errors.New("mismatched date")
	}
	return time.ParseInLocation(dateFormat, ts, time.Local)
}

func (l *TimeWriter) prefixAndExt() (prefix, ext string) {
	filename := filepath.Base(l.filename())
	ext = filepath.Ext(filename)
	prefix = filename[:len(filename)-len(ext)-8]
	return prefix, ext
}

func (l *TimeWriter) millRunOnce() error {
	if l.ReserveDay == 0 && !l.Compress {
		return nil
	}

	files, err := l.oldLogFiles()
	if err != nil {
		return err
	}

	var compress, remove []logInfo

	if l.ReserveDay > 0 {
		diff := time.Duration(int64(24*time.Hour) * int64(l.ReserveDay))
		cutoff := time.Now().Add(-1 * diff)

		var remaining []logInfo
		for _, f := range files {
			if f.timestamp.Before(cutoff) {
				remove = append(remove, f)
			} else {
				remaining = append(remaining, f)
			}
		}

		files = remaining
	}

	if l.Compress {
		for _, f := range files {
			if !strings.HasSuffix(f.Name(), compressSuffix) {
				compress = append(compress, f)
			}
		}
	}

	dir := l.dir()
	for _, f := range remove {
		errRemove := os.Remove(filepath.Join(dir, f.Name()))
		if err == nil && errRemove != nil {
			err = errRemove
		}
	}
	for _, f := range compress {
		fn := filepath.Join(dir, f.Name())
		errCompress := compressLogFile(fn, fn+compressSuffix)
		if err == nil && errCompress != nil {
			err = errCompress
		}
	}

	return err
}

func (l *TimeWriter) millRun(ch <-chan bool) {
	for range ch {
		_ = l.millRunOnce()
	}
}

func (l *TimeWriter) mill() {
	if l.closed {
		return
	}
	if l.millCh == nil {
		l.millCh = make(chan bool, 1)
		go l.millRun(l.millCh)
	}
	select {
	case l.millCh <- true:
	default:
	}
}

func (l *TimeWriter) openNew() error {
	now := time.Now()
	dateStr := now.Format(dateFormat)
	name := l.filenameForDate(dateStr)

	err := os.MkdirAll(l.dir(), 0755)
	if err != nil {
		return fmt.Errorf("can't make directories for new logfile: %s", err)
	}

	mode := os.FileMode(0644)

	f, err := os.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_APPEND, mode)
	if err != nil {
		return fmt.Errorf("can't open new logfile: %s", err)
	}
	l.curFilename = name
	l.curDateStr = dateStr
	l.file = f
	return nil
}

func (l *TimeWriter) openExistingOrNew(writeLen int) error {
	now := time.Now()
	dateStr := now.Format(dateFormat)
	filename := l.filenameForDate(dateStr)

	if _, err := os.Stat(filename); os.IsNotExist(err) {
		return l.openNew()
	} else if err != nil {
		return fmt.Errorf("error getting log file info: %s", err)
	}

	file, err := os.OpenFile(filename, os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return l.openNew()
	}
	l.curFilename = filename
	l.curDateStr = dateStr
	l.file = file
	return nil
}

// 抽离出 filename 逻辑，避免副作用
func (l *TimeWriter) filename() string {
	return l.filenameForDate(time.Now().Format(dateFormat))
}

func (l *TimeWriter) filenameForDate(date string) string {
	prefix := l.LogFilePrefix
	if prefix == "" {
		prefix = filepath.Base(os.Args[0])
	}
	name := fmt.Sprintf("%s.%s.log", filepath.Base(prefix), date)
	if l.Dir != "" {
		return filepath.Join(l.Dir, name)
	}
	return filepath.Join(os.TempDir(), name)
}

func compressLogFile(src, dst string) (err error) {
	f, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("failed to open log file: %v", err)
	}
	defer f.Close()

	fi, err := os.Stat(src)
	if err != nil {
		return fmt.Errorf("failed to stat log file: %v", err)
	}

	gzf, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, fi.Mode())
	if err != nil {
		return fmt.Errorf("failed to open compressed log file: %v", err)
	}
	defer gzf.Close()

	gz := gzip.NewWriter(gzf)

	defer func() {
		if err != nil {
			os.Remove(dst)
			err = fmt.Errorf("failed to compress log file: %v", err)
		}
	}()

	if _, err := io.Copy(gz, f); err != nil {
		return err
	}
	if err := gz.Close(); err != nil {
		return err
	}
	if err := gzf.Close(); err != nil {
		return err
	}

	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Remove(src); err != nil {
		return err
	}

	return nil
}

type logInfo struct {
	timestamp time.Time
	os.FileInfo
}

// byFormatTime sorts by newest time formatted in the name.
type byFormatTime []logInfo

func (b byFormatTime) Less(i, j int) bool {
	return b[i].timestamp.After(b[j].timestamp)
}

func (b byFormatTime) Swap(i, j int) {
	b[i], b[j] = b[j], b[i]
}

func (b byFormatTime) Len() int {
	return len(b)
}

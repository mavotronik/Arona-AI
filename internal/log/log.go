package log

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	reset  = "\033[0m"
	blue   = "\033[34m"
	green  = "\033[32m"
	orange = "\033[38;5;208m"
	red    = "\033[31m"
)

// Logger writes one colored system log file per local day.
type Logger struct {
	dir   string
	debug bool
	now   func() time.Time

	mu     sync.Mutex
	day    string
	file   *os.File
	dialog *os.File
}

// Open creates the log directory. Dialog lines are stored only when debug is true.
func Open(dir string, debug bool) (*Logger, error) {
	return OpenAt(dir, debug, time.Now)
}

// OpenAt is Open with a clock, for tests.
func OpenAt(dir string, debug bool, now func() time.Time) (*Logger, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("лог: %w", err)
	}
	return &Logger{dir: dir, debug: debug, now: now}, nil
}

func (l *Logger) Debug(msg string)   { l.write(blue, "DEBUG", msg) }
func (l *Logger) Info(msg string)    { l.write(green, "INFO", msg) }
func (l *Logger) Warning(msg string) { l.write(orange, "WARNING", msg) }
func (l *Logger) Error(msg string)   { l.write(red, "ERROR", msg) }

// Dialog appends a dialog line when debug mode is on.
func (l *Logger) Dialog(line string) {
	if l == nil || !l.debug {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.rotate(); err != nil {
		return
	}
	if l.dialog == nil {
		path := filepath.Join(l.dir, "dialog-"+l.day+".log")
		file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return
		}
		l.dialog = file
	}
	fmt.Fprintln(l.dialog, line)
}

// TodayPath is the system log file for the current local day.
func (l *Logger) TodayPath() string {
	return filepath.Join(l.dir, l.now().Format("2006-01-02")+".log")
}

// Close closes the open log files.
func (l *Logger) Close() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	var err error
	if l.file != nil {
		err = l.file.Close()
		l.file = nil
	}
	if l.dialog != nil {
		if closeErr := l.dialog.Close(); err == nil {
			err = closeErr
		}
		l.dialog = nil
	}
	return err
}

func (l *Logger) write(color, level, msg string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.rotate(); err != nil || l.file == nil {
		return
	}
	stamp := l.now().Format("2006-01-02 15:04:05")
	fmt.Fprintf(l.file, "%s%s %s %s%s\n", color, stamp, level, msg, reset)
}

func (l *Logger) rotate() error {
	day := l.now().Format("2006-01-02")
	if l.file != nil && l.day == day {
		return nil
	}
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
	if l.dialog != nil {
		_ = l.dialog.Close()
		l.dialog = nil
	}
	path := filepath.Join(l.dir, day+".log")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	l.file = file
	l.day = day
	return nil
}

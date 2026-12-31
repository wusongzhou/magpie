package applog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	LevelInfo  = "info"
	LevelWarn  = "warn"
	LevelError = "error"

	defaultCapacity = 1000
	maxFileBytes    = 5 * 1024 * 1024
)

type Entry struct {
	ID        uint64 `json:"id"`
	Timestamp string `json:"timestamp"`
	Level     string `json:"level"`
	Module    string `json:"module"`
	Message   string `json:"message"`
}

type Logger struct {
	mu       sync.RWMutex
	entries  []Entry
	capacity int
	seq      atomic.Uint64
	emit     func(Entry)
	logFile  *os.File
	logPath  string
}

var defaultLogger = New(defaultCapacity)

func New(capacity int) *Logger {
	if capacity <= 0 {
		capacity = defaultCapacity
	}
	return &Logger{
		entries:  make([]Entry, 0, capacity),
		capacity: capacity,
	}
}

func InitFile(logPath string) error {
	return defaultLogger.InitFile(logPath)
}

func CloseFile() {
	defaultLogger.CloseFile()
}

func SetEmitter(fn func(Entry)) {
	defaultLogger.SetEmitter(fn)
}

func Info(module, format string, args ...any) {
	defaultLogger.Log(LevelInfo, module, fmt.Sprintf(format, args...))
}

func Warn(module, format string, args ...any) {
	defaultLogger.Log(LevelWarn, module, fmt.Sprintf(format, args...))
}

func Error(module, format string, args ...any) {
	defaultLogger.Log(LevelError, module, fmt.Sprintf(format, args...))
}

func List(level, module, keyword string, limit int) []Entry {
	return defaultLogger.List(level, module, keyword, limit)
}

func Clear() {
	defaultLogger.Clear()
}

func (l *Logger) InitFile(logPath string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.logFile != nil {
		_ = l.logFile.Close()
		l.logFile = nil
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return err
	}
	if info, err := os.Stat(logPath); err == nil && info.Size() > maxFileBytes {
		_ = os.Truncate(logPath, 0)
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	l.logFile = f
	l.logPath = logPath
	return nil
}

func (l *Logger) CloseFile() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.logFile != nil {
		_ = l.logFile.Close()
		l.logFile = nil
	}
}

func (l *Logger) SetEmitter(fn func(Entry)) {
	l.mu.Lock()
	l.emit = fn
	l.mu.Unlock()
}

func (l *Logger) Log(level, module, message string) {
	entry := Entry{
		ID:        l.seq.Add(1),
		Timestamp: time.Now().Format("15:04:05.000"),
		Level:     strings.ToLower(strings.TrimSpace(level)),
		Module:    strings.ToLower(strings.TrimSpace(module)),
		Message:   strings.TrimSpace(message),
	}
	if entry.Level == "" {
		entry.Level = LevelInfo
	}
	if entry.Module == "" {
		entry.Module = "system"
	}

	l.mu.Lock()
	if len(l.entries) >= l.capacity {
		copy(l.entries, l.entries[1:])
		l.entries[len(l.entries)-1] = entry
	} else {
		l.entries = append(l.entries, entry)
	}
	if l.logFile != nil {
		_, _ = fmt.Fprintf(l.logFile, "%s [%s] [%s] %s\n",
			time.Now().Format("2006-01-02 15:04:05.000"),
			strings.ToUpper(entry.Level),
			entry.Module,
			entry.Message,
		)
	}
	emitFn := l.emit
	l.mu.Unlock()

	if emitFn != nil {
		emitFn(entry)
	}
}

func (l *Logger) List(level, module, keyword string, limit int) []Entry {
	lvl := strings.ToLower(strings.TrimSpace(level))
	mod := strings.ToLower(strings.TrimSpace(module))
	kw := strings.ToLower(strings.TrimSpace(keyword))

	l.mu.RLock()
	defer l.mu.RUnlock()

	out := make([]Entry, 0, len(l.entries))
	for _, e := range l.entries {
		if lvl != "" && e.Level != lvl {
			continue
		}
		if mod != "" && e.Module != mod {
			continue
		}
		if kw != "" && !strings.Contains(strings.ToLower(e.Message), kw) && !strings.Contains(e.Module, kw) {
			continue
		}
		out = append(out, e)
	}
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out
}

func (l *Logger) Clear() {
	l.mu.Lock()
	l.entries = l.entries[:0]
	l.mu.Unlock()
}

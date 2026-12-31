package applog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRingBufferFilterAndFile(t *testing.T) {
	l := New(3)
	logPath := filepath.Join(t.TempDir(), "magpie.log")
	if err := l.InitFile(logPath); err != nil {
		t.Fatalf("InitFile: %v", err)
	}
	t.Cleanup(l.CloseFile)

	var emitted []Entry
	l.SetEmitter(func(e Entry) { emitted = append(emitted, e) })

	l.Log(LevelInfo, "scrape", "first")
	l.Log(LevelWarn, "site", "second timeout")
	l.Log(LevelError, "acp", "third err")
	l.Log(LevelInfo, "scrape", "fourth ok")

	all := l.List("", "", "", 0)
	if len(all) != 3 || all[0].Message != "second timeout" || all[2].Message != "fourth ok" {
		t.Fatalf("ring buffer eviction failed: %+v", all)
	}
	if len(emitted) != 4 {
		t.Fatalf("expected 4 emitted entries, got %d", len(emitted))
	}

	filtered := l.List("warn", "site", "timeout", 10)
	if len(filtered) != 1 || filtered[0].Message != "second timeout" {
		t.Fatalf("unexpected filtered logs: %+v", filtered)
	}

	data, err := os.ReadFile(logPath)
	if err != nil || !strings.Contains(string(data), "fourth ok") {
		t.Fatalf("expected log file to contain entries, err=%v", err)
	}

	l.Clear()
	if len(l.List("", "", "", 0)) != 0 {
		t.Fatalf("expected empty logs after Clear")
	}
}

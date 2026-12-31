package parsing

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseFileInfoPhasesAndSubtitles(t *testing.T) {
	tmpDir := t.TempDir()
	videoPath := filepath.Join(tmpDir, "SSIS-001-4K-UC-CD1.mp4")
	subMatch := filepath.Join(tmpDir, "ssis-001.zh.srt")
	subOther := filepath.Join(tmpDir, "ABP-999.srt")

	for _, p := range []string{videoPath, subMatch, subOther} {
		if err := os.WriteFile(p, []byte("test"), 0o644); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
	}

	fi := ParseFileInfo(videoPath, nil)
	if fi.Number != "SSIS-001" {
		t.Fatalf("Number = %q, want SSIS-001", fi.Number)
	}
	if fi.Mosaic != "cracked" {
		t.Fatalf("Mosaic = %q, want cracked", fi.Mosaic)
	}
	if fi.Definition != "4k" {
		t.Fatalf("Definition = %q, want 4k", fi.Definition)
	}
	if fi.CD != "1" {
		t.Fatalf("CD = %q, want 1", fi.CD)
	}
	if !fi.HasExtSub {
		t.Fatalf("expected HasExtSub=true")
	}

	subs := FindMatchingSubtitles(videoPath, nil)
	if len(subs) != 1 || filepath.Base(subs[0]) != "ssis-001.zh.srt" {
		t.Fatalf("unexpected matched subtitles: %+v", subs)
	}

	// Mosaic priority: cracked > leaked > uncensored.
	if got := detectMosaic("ABP-123-无码流出-破解"); got != "cracked" {
		t.Fatalf("mosaic priority failed: got %q, want cracked", got)
	}
	if got := detectMosaic("ABP-123-无码流出"); got != "leaked" {
		t.Fatalf("mosaic priority failed: got %q, want leaked", got)
	}
	if got := detectMosaic("ABP-123-C-1080p"); got != "" {
		t.Fatalf("expected empty mosaic, got %q", got)
	}
	fiSub := ParseFileInfo(filepath.Join(tmpDir, "ABP-123-C-1080p.mkv"), nil)
	if !fiSub.HasSubName || fiSub.Definition != "1080p" {
		t.Fatalf("expected HasSubName=true and 1080p, got %+v", fiSub)
	}
}

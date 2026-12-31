package parsing

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var VideoExtensions = map[string]struct{}{
	".mp4":  {},
	".mkv":  {},
	".avi":  {},
	".wmv":  {},
	".mov":  {},
	".ts":   {},
	".m2ts": {},
	".flv":  {},
	".webm": {},
	".iso":  {},
	".strm": {},
}

var DefaultSubtitleExts = []string{".srt", ".ass", ".ssa", ".vtt", ".sub"}

var (
	reCracked    = regexp.MustCompile(`(?i)(?:^|[-_\s.\[\(])(?:UC|UMR|CRACK|CRACKED)(?:$|[-_\s.\]\)])|破解|無碼破解|无码破解`)
	reLeaked     = regexp.MustCompile(`(?i)(?:^|[-_\s.\[\(])(?:LEAK|LEAKED)(?:$|[-_\s.\]\)])|流出|無碼流出|无码流出`)
	reUncensored = regexp.MustCompile(`(?i)(?:^|[-_\s.\[\(])(?:U|UNCENSORED)(?:$|[-_\s.\]\)])|无码|無碼|無修正|无修正`)

	reDef8K    = regexp.MustCompile(`(?i)(?:^|[-_\s.\[\(])(?:8K|4320P)(?:$|[-_\s.\]\)])`)
	reDef4K    = regexp.MustCompile(`(?i)(?:^|[-_\s.\[\(])(?:4K|2160P|UHD)(?:$|[-_\s.\]\)])`)
	reDef1440P = regexp.MustCompile(`(?i)(?:^|[-_\s.\[\(])(?:1440P|2K)(?:$|[-_\s.\]\)])`)
	reDef1080P = regexp.MustCompile(`(?i)(?:^|[-_\s.\[\(])(?:1080P|FHD)(?:$|[-_\s.\]\)])`)
	reDef720P  = regexp.MustCompile(`(?i)(?:^|[-_\s.\[\(])(?:720P|HD)(?:$|[-_\s.\]\)])`)
	reDef480P  = regexp.MustCompile(`(?i)(?:^|[-_\s.\[\(])(?:480P|SD)(?:$|[-_\s.\]\)])`)

	reSubName = regexp.MustCompile(`(?i)(?:^|[-_\s.\[\(])(?:C|CH|CHS|CHT|CN|SUB|SUBTITLE)(?:$|[-_\s.\]\)])|中字|中文|字幕`)
	reCD      = regexp.MustCompile(`(?i)(?:^|[-_\s.\[\(])(?:CD|PART)[-_]?(\d+)(?:$|[-_\s.\]\)])`)
)

type FileInfo struct {
	Number     string
	Mosaic     string
	Definition string
	HasSubName bool
	HasExtSub  bool
	CD         string
}

func IsVideoFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	_, ok := VideoExtensions[ext]
	return ok
}

// NormalizePathKey returns a normalized case-insensitive slash path key for prefix matching.
func NormalizePathKey(path string) string {
	return strings.ToLower(filepath.ToSlash(filepath.Clean(path)))
}

func detectMosaic(stem string) string {
	// Priority: cracked > leaked > uncensored.
	if reCracked.MatchString(stem) {
		return "cracked"
	}
	if reLeaked.MatchString(stem) {
		return "leaked"
	}
	if reUncensored.MatchString(stem) {
		return "uncensored"
	}
	return ""
}

func detectDefinition(stem string) string {
	switch {
	case reDef8K.MatchString(stem):
		return "8k"
	case reDef4K.MatchString(stem):
		return "4k"
	case reDef1440P.MatchString(stem):
		return "1440p"
	case reDef1080P.MatchString(stem):
		return "1080p"
	case reDef720P.MatchString(stem):
		return "720p"
	case reDef480P.MatchString(stem):
		return "480p"
	default:
		return ""
	}
}

func detectCD(stem string) string {
	if m := reCD.FindStringSubmatch(stem); len(m) == 2 {
		return m[1]
	}
	return ""
}

// FindMatchingSubtitles scans ONLY the immediate parent directory of videoPath
// for subtitle files belonging to the same video (same number & CD, or matching stem).
func FindMatchingSubtitles(videoPath string, subtitleExts []string) []string {
	dir := filepath.Dir(videoPath)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	if len(subtitleExts) == 0 {
		subtitleExts = DefaultSubtitleExts
	}
	extSet := make(map[string]struct{}, len(subtitleExts))
	for _, e := range subtitleExts {
		e = strings.ToLower(strings.TrimSpace(e))
		if e != "" {
			if !strings.HasPrefix(e, ".") {
				e = "." + e
			}
			extSet[e] = struct{}{}
		}
	}

	videoBase := filepath.Base(videoPath)
	videoStem := strings.TrimSuffix(videoBase, filepath.Ext(videoBase))
	videoNum := ExtractNumberFromText(videoBase)
	videoFold := FoldNumber(videoNum)
	videoCD := detectCD(videoStem)
	videoStemLower := strings.ToLower(videoStem)

	var matches []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		ext := strings.ToLower(filepath.Ext(name))
		if _, ok := extSet[ext]; !ok {
			continue
		}
		stem := strings.TrimSuffix(name, filepath.Ext(name))
		subCD := detectCD(stem)
		if videoCD != "" && subCD != "" && videoCD != subCD {
			continue
		}

		matched := false
		if videoFold != "" {
			subNum := ExtractNumberFromText(stem)
			if subNum != "" && FoldNumber(subNum) == videoFold {
				matched = true
			}
		}
		if !matched && videoStemLower != "" {
			stemLower := strings.ToLower(stem)
			if stemLower == videoStemLower || strings.HasPrefix(stemLower, videoStemLower+".") {
				matched = true
			}
		}
		if matched {
			matches = append(matches, filepath.Join(dir, name))
		}
	}
	return matches
}

// ParseFileInfo extracts number, mosaic, resolution, subtitle flags, and CD part from a video path.
func ParseFileInfo(videoPath string, subtitleExts []string) FileInfo {
	base := filepath.Base(videoPath)
	stem := strings.TrimSuffix(base, filepath.Ext(base))

	fi := FileInfo{
		Number:     ExtractNumberFromText(base),
		Mosaic:     detectMosaic(stem),
		Definition: detectDefinition(stem),
		HasSubName: reSubName.MatchString(stem),
		CD:         detectCD(stem),
	}
	if len(FindMatchingSubtitles(videoPath, subtitleExts)) > 0 {
		fi.HasExtSub = true
	}
	return fi
}

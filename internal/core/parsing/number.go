package parsing

import (
	"path/filepath"
	"regexp"
	"strings"
)

var (
	reLeadingDigits = regexp.MustCompile(`^(\d+)([A-Za-z].*)$`)
	reBracketTag    = regexp.MustCompile(`\[[^\]]*\]|\([^)]*\)|【[^】]*】`)
	reFC2           = regexp.MustCompile(`(?i)\bFC2[-_\s]*(?:PPV[-_\s]*)?(\d{5,8})\b`)
	reHeyzo         = regexp.MustCompile(`(?i)\bHEYZO[-_\s]*(\d{4})\b`)
	reDateCode      = regexp.MustCompile(`\b(\d{6})([_-])(\d{2,3})\b`)
	reAmateur       = regexp.MustCompile(`(?i)^(\d{3}[A-Z]{2,5})-?(\d{3,4})$`)
	reStandardCode  = regexp.MustCompile(`(?i)\b(\d{0,3}[A-Z]{2,6})[-_\s]?(\d{3,5})\b`)
	reUncensoredKw  = regexp.MustCompile(`(?i)^(HEYZO|CARIB|1PON|1PONDO|PACO|PACOPACOMAMA|TOKYO[-_]?HOT|10MUSUME|MURAMURA)`)
)

// FoldNumber normalizes case, hyphens, and spaces for number comparison.
// Underscores are intentionally preserved so 010115_001 and 010115-001 stay distinct.
func FoldNumber(number string) string {
	s := strings.ToLower(strings.TrimSpace(number))
	s = strings.ReplaceAll(s, "-", "")
	s = strings.ReplaceAll(s, " ", "")
	return s
}

// NumberVariants returns candidate forms for searching sites that omit leading
// series digits on amateur numbers (e.g. "390JAC-079" -> ["390JAC-079", "JAC-079"]).
func NumberVariants(number string) []string {
	trimmed := strings.TrimSpace(number)
	if trimmed == "" {
		return nil
	}
	variants := []string{trimmed}
	if m := reLeadingDigits.FindStringSubmatch(trimmed); len(m) == 3 {
		stripped := m[2]
		if stripped != "" && stripped != trimmed {
			variants = append(variants, stripped)
		}
	}
	return variants
}

// SelectNumberIndex picks the best matching index in candidates for query.
// Exact folded matches take precedence over leading-digit variant matches.
// Returns -1 if no candidate matches.
func SelectNumberIndex(candidates []string, query string) int {
	queryFold := FoldNumber(query)
	if queryFold == "" {
		return -1
	}

	// Pass 1: exact folded match.
	for i, cand := range candidates {
		if FoldNumber(cand) == queryFold {
			return i
		}
	}

	// Pass 2: leading-digit stripped variant match in either direction.
	queryVariants := make(map[string]struct{})
	for _, v := range NumberVariants(query) {
		queryVariants[FoldNumber(v)] = struct{}{}
	}
	for i, cand := range candidates {
		for _, cv := range NumberVariants(cand) {
			if _, ok := queryVariants[FoldNumber(cv)]; ok {
				return i
			}
		}
	}

	return -1
}

// GuessContentType classifies a canonical number into fc2, uncensored, amateur, or censored.
func GuessContentType(number string) string {
	trimmed := strings.TrimSpace(number)
	upper := strings.ToUpper(trimmed)

	if strings.HasPrefix(upper, "FC2") {
		return "fc2"
	}
	if reUncensoredKw.MatchString(upper) || reDateCode.MatchString(trimmed) {
		return "uncensored"
	}
	if reAmateur.MatchString(upper) {
		return "amateur"
	}
	return "censored"
}

// ExtractNumberFromText extracts a normalized number from user input or a filename.
func ExtractNumberFromText(input string) string {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return ""
	}

	// Strip directory and file extension if input looks like a media filename.
	base := filepath.Base(trimmed)
	ext := strings.ToLower(filepath.Ext(base))
	switch ext {
	case ".mp4", ".mkv", ".avi", ".wmv", ".mov", ".ts", ".m2ts", ".flv", ".webm", ".iso", ".strm":
		base = strings.TrimSuffix(base, filepath.Ext(base))
	}

	cleaned := reBracketTag.ReplaceAllString(base, " ")
	cleaned = strings.TrimSpace(cleaned)

	if m := reFC2.FindStringSubmatch(cleaned); len(m) == 2 {
		return "FC2-PPV-" + m[1]
	}
	if m := reHeyzo.FindStringSubmatch(cleaned); len(m) == 2 {
		return "HEYZO-" + m[1]
	}
	if m := reDateCode.FindStringSubmatch(cleaned); len(m) == 4 {
		return m[1] + m[2] + m[3]
	}
	if m := reStandardCode.FindStringSubmatch(cleaned); len(m) == 3 {
		return strings.ToUpper(m[1]) + "-" + m[2]
	}

	return strings.ToUpper(trimmed)
}

package parsing

import (
	"path/filepath"
	"regexp"
	"strings"
)

var (
	reLeadingDigits = regexp.MustCompile(`^(\d+)([A-Za-z].*)$`)
	reMultiHyphen   = regexp.MustCompile(`-{2,}`)
	reBracketTag    = regexp.MustCompile(`\[[^\]]*\]|\([^)]*\)|【[^】]*】`)
	reDomainPrefix  = regexp.MustCompile(`(?i)^[A-Z0-9.-]+\.[A-Z]{2,}@`)
	reFC2           = regexp.MustCompile(`(?i)\bFC2[-_\s]*(?:PPV[-_\s]*)?(\d{5,8})\b`)
	reHeyzo         = regexp.MustCompile(`(?i)\bHEYZO[-_\s]*(\d{4})\b`)
	reKin8          = regexp.MustCompile(`(?i)\bKIN8(?:TENGOKU)?[-_\s]*(\d{1,4})\b`)
	reH4610         = regexp.MustCompile(`(?i)\b(H4610|C0930|H0930)[-_\s]*([A-Za-z0-9]+)\b`)
	reDateCode      = regexp.MustCompile(`\b(\d{6})([_-])(\d{2,4})\b`)
	reWesternCode   = regexp.MustCompile(`(?i)^([A-Za-z][A-Za-z0-9]{1,24})\.(\d{2}|\d{4})\.(\d{2})\.(\d{2})$`)
	reAmateur       = regexp.MustCompile(`(?i)^(\d{3}[A-Z]{2,5})-?(\d{3,4})$`)
	reAmateurPrefix = regexp.MustCompile(`(?i)^(SIRO|MIUM|LUXU|GANA|ARA|MAAN|NTK|OREC|OREB|JAC|SCO|HOI|GACHIP|200GANA|259LUXU|300MIUM|300MAAN|300NTK|390JAC)-?\d+`)
	reChinesePrefix = regexp.MustCompile(`(?i)^(MD|MDX|MKY|MCY|TMW|TM|91CM|91KCM|XK|XKTC|PMC|PM|MSD|MTVQ|JDSY|JD|CUS|RS|RAS|SZL|PH)-\d+`)
	reHentaiPrefix  = regexp.MustCompile(`(?i)^(GETCHU|DLID)-?\d+`)
	reStandardCode  = regexp.MustCompile(`(?i)(?:^|[^A-Z0-9])(\d{0,3}[A-Z]{2,6})[-_\s]?(\d{3,5})(?:$|[^0-9])`)
	reUncensoredKw  = regexp.MustCompile(`(?i)^(HEYZO|CARIB|1PON|1PONDO|PACO|PACOPACOMAMA|TOKYO[-_]?HOT|10MUSUME|MURAMURA|H4610|C0930|H0930|KIN8|KIN8TENGOKU)`)
)

// normalizeInputChars folds fullwidth ASCII alphanumerics/spaces and Unicode
// dash variants (—, –, －, −, ―, ‐, ‑, ‒, ﹣, etc.) into standard ASCII characters.
func normalizeInputChars(s string) string {
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r >= 'Ａ' && r <= 'Ｚ':
			b.WriteRune(r - 'Ａ' + 'A')
		case r >= 'ａ' && r <= 'ｚ':
			b.WriteRune(r - 'ａ' + 'a')
		case r >= '０' && r <= '９':
			b.WriteRune(r - '０' + '0')
		case r == '\u2014' || r == '\u2013' || r == '\u2015' || r == '\u2212' ||
			r == '\uFF0D' || r == '\u2010' || r == '\u2011' || r == '\u2012' || r == '\uFE63':
			b.WriteByte('-')
		case r == '\uFF3F':
			b.WriteByte('_')
		case r == '\u3000' || r == '\u00a0':
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	return reMultiHyphen.ReplaceAllString(b.String(), "-")
}

// FoldNumber normalizes case, hyphens, Unicode dashes, and spaces for number comparison.
// Underscores are intentionally preserved so 010115_001 and 010115-001 stay distinct.
func FoldNumber(number string) string {
	s := strings.ToLower(strings.TrimSpace(normalizeInputChars(number)))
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

// GuessContentType classifies a canonical number into fc2, uncensored, amateur, chinese, western, hentai, or censored.
func GuessContentType(number string) string {
	trimmed := strings.TrimSpace(number)
	upper := strings.ToUpper(trimmed)

	if strings.HasPrefix(upper, "FC2") {
		return "fc2"
	}
	if reHentaiPrefix.MatchString(upper) {
		return "hentai"
	}
	if reWesternCode.MatchString(trimmed) {
		return "western"
	}
	if reUncensoredKw.MatchString(upper) || reDateCode.MatchString(trimmed) {
		return "uncensored"
	}
	if reChinesePrefix.MatchString(upper) {
		return "chinese"
	}
	if reAmateur.MatchString(upper) || reAmateurPrefix.MatchString(upper) {
		return "amateur"
	}
	return "censored"
}

// ExtractNumberFromText extracts a normalized number from user input or a filename.
func ExtractNumberFromText(input string) string {
	trimmed := strings.TrimSpace(normalizeInputChars(input))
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
	cleaned = strings.TrimSpace(reDomainPrefix.ReplaceAllString(cleaned, ""))

	if m := reFC2.FindStringSubmatch(cleaned); len(m) == 2 {
		return "FC2-PPV-" + m[1]
	}
	if m := reHeyzo.FindStringSubmatch(cleaned); len(m) == 2 {
		return "HEYZO-" + m[1]
	}
	if m := reKin8.FindStringSubmatch(cleaned); len(m) == 2 {
		digits := strings.TrimLeft(m[1], "0")
		if digits != "" {
			for len(digits) < 4 {
				digits = "0" + digits
			}
			return "KIN8-" + digits
		}
	}
	if m := reH4610.FindStringSubmatch(cleaned); len(m) == 3 {
		return strings.ToUpper(m[1]) + "-" + strings.ToLower(m[2])
	}
	if reWesternCode.MatchString(cleaned) {
		return cleaned
	}
	if m := reDateCode.FindStringSubmatch(cleaned); len(m) == 4 {
		return m[1] + m[2] + m[3]
	}
	if m := reStandardCode.FindStringSubmatch(cleaned); len(m) == 3 {
		digits := m[2]
		if len(digits) == 5 && strings.HasPrefix(digits, "00") {
			digits = digits[2:]
		}
		return strings.ToUpper(m[1]) + "-" + digits
	}

	return strings.ToUpper(trimmed)
}

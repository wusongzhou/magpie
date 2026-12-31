package organize

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"magpie/internal/core/parsing"
	"magpie/internal/model"
)

var (
	reOptionalGroup = regexp.MustCompile(`\[([^\[\]]+)\]`)
	rePlaceholder   = regexp.MustCompile(`\{([a-zA-Z0-9_]+)(\?)?\}`)
	reIllegalWin    = regexp.MustCompile(`[<>:"/\\|?*]`)
)

type TemplateContext struct {
	Number      string
	Title       string
	Actor       string
	Actors      string
	Studio      string
	Publisher   string
	Series      string
	Director    string
	Year        string
	Release     string
	ContentType string
	Mosaic      string
	Sub         string
	CD          string
	Definition  string
	Ext         string
}

func BuildContext(meta *model.Metadata, mf *model.MediaFile, fi parsing.FileInfo, ext string) TemplateContext {
	actor := ""
	actorsJoined := ""
	if len(meta.Actors) > 0 {
		actor = meta.Actors[0]
		limit := len(meta.Actors)
		if limit > 3 {
			limit = 3
		}
		actorsJoined = strings.Join(meta.Actors[:limit], ",")
	}

	year := ""
	if len(meta.ReleaseDate) >= 4 {
		year = meta.ReleaseDate[:4]
	}

	mosaic := mf.Mosaic
	if mosaic == "" && meta.ContentType == "uncensored" {
		mosaic = "uncensored"
	}

	sub := ""
	if mf.HasSubName || mf.HasExtSub {
		sub = "C"
	}

	return TemplateContext{
		Number:      meta.Number,
		Title:       meta.Title,
		Actor:       actor,
		Actors:      actorsJoined,
		Studio:      meta.Studio,
		Publisher:   meta.Publisher,
		Series:      meta.Series,
		Director:    meta.Director,
		Year:        year,
		Release:     meta.ReleaseDate,
		ContentType: meta.ContentType,
		Mosaic:      mosaic,
		Sub:         sub,
		CD:          fi.CD,
		Definition:  mf.Definition,
		Ext:         strings.TrimPrefix(ext, "."),
	}
}

func (c TemplateContext) lookup(key string) string {
	switch strings.ToLower(key) {
	case "number":
		return c.Number
	case "title":
		return c.Title
	case "actor":
		return c.Actor
	case "actors":
		return c.Actors
	case "studio":
		return c.Studio
	case "publisher":
		return c.Publisher
	case "series":
		return c.Series
	case "director":
		return c.Director
	case "year":
		return c.Year
	case "release":
		return c.Release
	case "content_type":
		return c.ContentType
	case "mosaic":
		return c.Mosaic
	case "sub":
		return c.Sub
	case "cd":
		return c.CD
	case "definition":
		return c.Definition
	case "ext":
		return c.Ext
	default:
		return ""
	}
}

func truncateUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	b := 0
	for i, r := range s {
		rl := utf8.RuneLen(r)
		if b+rl > maxBytes {
			return s[:i]
		}
		b += rl
	}
	return s
}

// SanitizeSegment cleans a single path component for Windows/macOS/Linux filesystems.
func SanitizeSegment(seg string) string {
	var sb strings.Builder
	sb.Grow(len(seg))
	for _, r := range seg {
		if unicode.IsControl(r) {
			sb.WriteByte(' ')
			continue
		}
		sb.WriteRune(r)
	}
	cleaned := reIllegalWin.ReplaceAllString(sb.String(), "_")
	cleaned = strings.TrimSpace(cleaned)
	// Windows strips trailing dots and spaces on path segments.
	cleaned = strings.TrimRight(cleaned, ". ")
	cleaned = truncateUTF8(cleaned, 160)
	cleaned = strings.TrimRight(cleaned, ". ")
	return cleaned
}

func renderTokenString(tpl string, ctx TemplateContext) (string, bool) {
	anyNonEmpty := false
	hasPlaceholder := false
	rendered := rePlaceholder.ReplaceAllStringFunc(tpl, func(match string) string {
		hasPlaceholder = true
		sub := rePlaceholder.FindStringSubmatch(match)
		key := sub[1]
		optional := sub[2] == "?"
		val := strings.TrimSpace(ctx.lookup(key))
		if val != "" {
			anyNonEmpty = true
			return val
		}
		if optional {
			return ""
		}
		anyNonEmpty = true
		return "Unknown"
	})
	if !hasPlaceholder {
		return rendered, true
	}
	return rendered, anyNonEmpty
}

// RenderRelativePath renders a path template into a safe relative file path with extension.
func RenderRelativePath(template string, ctx TemplateContext, ext string) (string, error) {
	tpl := strings.TrimSpace(template)
	if tpl == "" {
		tpl = "{actor}/{number}/{number}[-CD{cd?}][-{sub?}]"
	}

	// Evaluate optional bracket groups [...] first.
	expanded := reOptionalGroup.ReplaceAllStringFunc(tpl, func(match string) string {
		inner := match[1 : len(match)-1]
		val, keep := renderTokenString(inner, ctx)
		if !keep {
			return ""
		}
		return val
	})

	// Evaluate remaining placeholders.
	expanded, _ = renderTokenString(expanded, ctx)
	expanded = strings.ReplaceAll(expanded, "\\", "/")

	rawSegs := strings.Split(expanded, "/")
	cleanSegs := make([]string, 0, len(rawSegs))
	for _, seg := range rawSegs {
		if seg == "" {
			continue
		}
		if seg == "." || seg == ".." {
			return "", fmt.Errorf("path template contains forbidden segment %q", seg)
		}
		s := SanitizeSegment(seg)
		if s == "" || s == "." || s == ".." {
			s = "Unknown"
		}
		cleanSegs = append(cleanSegs, s)
	}
	if len(cleanSegs) == 0 {
		return "", fmt.Errorf("path template rendered empty path")
	}

	rel := filepath.Join(cleanSegs...)
	if ext != "" {
		if !strings.HasPrefix(ext, ".") {
			ext = "." + ext
		}
		if !strings.EqualFold(filepath.Ext(rel), ext) {
			rel += ext
		}
	}
	return rel, nil
}

// ResolveTargetPath joins rootPath with the rendered relative path and enforces
// that the final path stays strictly within rootPath.
func ResolveTargetPath(rootPath string, template string, ctx TemplateContext, ext string) (string, error) {
	absRoot, err := filepath.Abs(rootPath)
	if err != nil {
		return "", fmt.Errorf("resolve root path: %w", err)
	}
	rel, err := RenderRelativePath(template, ctx, ext)
	if err != nil {
		return "", err
	}
	absTarget, err := filepath.Abs(filepath.Join(absRoot, rel))
	if err != nil {
		return "", fmt.Errorf("resolve target path: %w", err)
	}
	checkRel, err := filepath.Rel(absRoot, absTarget)
	if err != nil || checkRel == ".." || strings.HasPrefix(checkRel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("target path escapes library root")
	}
	return absTarget, nil
}

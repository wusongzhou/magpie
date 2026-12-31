package aggregate

import (
	"math"
	"sort"
	"strings"

	"magpie/internal/core/scraper"
	"magpie/internal/model"
)

const (
	FieldTitle         = "title"
	FieldOriginalTitle = "original_title"
	FieldReleaseDate   = "release_date"
	FieldRuntime       = "runtime"
	FieldPlot          = "plot"
	FieldStudio        = "studio"
	FieldPublisher     = "publisher"
	FieldSeries        = "series"
	FieldDirector      = "director"
	FieldActors        = "actors"
	FieldTags          = "tags"
	FieldPoster        = "poster"
	FieldThumb         = "thumb"
	FieldExtrafanart   = "extrafanart"
	FieldScore         = "score"
)

var AllLockableFields = []string{
	FieldTitle,
	FieldOriginalTitle,
	FieldReleaseDate,
	FieldRuntime,
	FieldPlot,
	FieldStudio,
	FieldPublisher,
	FieldSeries,
	FieldDirector,
	FieldActors,
	FieldTags,
	FieldPoster,
	FieldThumb,
	FieldExtrafanart,
	FieldScore,
}

type Result struct {
	Number        string
	Title         string
	OriginalTitle string
	ReleaseDate   string
	Runtime       int
	Plot          string
	Studio        string
	Publisher     string
	Series        string
	Director      string
	Actors        []string
	ActorGenders  map[string]string
	Tags          []string
	PosterURLs    []string
	ThumbURLs     []string
	Extrafanart   map[string][]string
	Scores        map[string]float64
	FieldSources  map[string]string
}

func resolveChain(field string, siteOrder []string, fieldPriority map[string][]string, available map[string]*scraper.RawMetadata) []string {
	seen := make(map[string]struct{}, len(available))
	out := make([]string, 0, len(available))
	appendList := func(list []string) {
		for _, s := range list {
			key := strings.ToLower(strings.TrimSpace(s))
			if key == "" {
				continue
			}
			if _, ok := available[key]; !ok {
				continue
			}
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, key)
		}
	}

	if fieldPriority != nil {
		appendList(fieldPriority[field])
	}
	appendList(siteOrder)

	// Append any remaining available sites deterministically.
	var rest []string
	for k := range available {
		if _, dup := seen[k]; !dup {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	out = append(out, rest...)
	return out
}

func dedupStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func normalizeScore(score float64, max float64) float64 {
	if max <= 0 {
		max = 10.0
	}
	norm := (score / max) * 10.0
	return math.Round(norm*100) / 100
}

// Aggregate merges raw per-site scrape results according to siteOrder and fieldPriority.
func Aggregate(
	number string,
	rawBySite map[string]*scraper.RawMetadata,
	siteOrder []string,
	fieldPriority map[string][]string,
) *Result {
	res := &Result{
		Number:       number,
		Actors:       []string{},
		ActorGenders: map[string]string{},
		Tags:         []string{},
		PosterURLs:   []string{},
		ThumbURLs:    []string{},
		Extrafanart:  map[string][]string{},
		Scores:       map[string]float64{},
		FieldSources: map[string]string{},
	}

	available := make(map[string]*scraper.RawMetadata, len(rawBySite))
	for k, v := range rawBySite {
		if v != nil {
			available[strings.ToLower(strings.TrimSpace(k))] = v
		}
	}
	if len(available) == 0 {
		return res
	}

	pickString := func(field string, getter func(*scraper.RawMetadata) string) string {
		for _, site := range resolveChain(field, siteOrder, fieldPriority, available) {
			if val := strings.TrimSpace(getter(available[site])); val != "" {
				res.FieldSources[field] = site
				return val
			}
		}
		return ""
	}

	res.Title = pickString(FieldTitle, func(r *scraper.RawMetadata) string { return r.Title })
	res.OriginalTitle = pickString(FieldOriginalTitle, func(r *scraper.RawMetadata) string { return r.OriginalTitle })
	res.ReleaseDate = pickString(FieldReleaseDate, func(r *scraper.RawMetadata) string { return r.ReleaseDate })
	res.Plot = pickString(FieldPlot, func(r *scraper.RawMetadata) string { return r.Plot })
	res.Studio = pickString(FieldStudio, func(r *scraper.RawMetadata) string { return r.Studio })
	res.Publisher = pickString(FieldPublisher, func(r *scraper.RawMetadata) string { return r.Publisher })
	res.Series = pickString(FieldSeries, func(r *scraper.RawMetadata) string { return r.Series })
	res.Director = pickString(FieldDirector, func(r *scraper.RawMetadata) string { return r.Director })

	for _, site := range resolveChain(FieldRuntime, siteOrder, fieldPriority, available) {
		if rt := available[site].Runtime; rt > 0 {
			res.Runtime = rt
			res.FieldSources[FieldRuntime] = site
			break
		}
	}

	for _, site := range resolveChain(FieldActors, siteOrder, fieldPriority, available) {
		rawActors := available[site].Actors
		if len(rawActors) == 0 {
			continue
		}
		names := make([]string, 0, len(rawActors))
		seenActor := make(map[string]struct{}, len(rawActors))
		genders := make(map[string]string, len(rawActors))
		for _, a := range rawActors {
			n := strings.TrimSpace(a.Name)
			if n == "" {
				continue
			}
			if _, dup := seenActor[n]; dup {
				continue
			}
			seenActor[n] = struct{}{}
			names = append(names, n)
			if g := strings.ToLower(strings.TrimSpace(a.Gender)); g != "" && g != "unknown" {
				genders[n] = g
			}
		}
		if len(names) > 0 {
			res.Actors = names
			res.ActorGenders = genders
			res.FieldSources[FieldActors] = site
			break
		}
	}

	for _, site := range resolveChain(FieldTags, siteOrder, fieldPriority, available) {
		tags := dedupStrings(available[site].Tags)
		if len(tags) > 0 {
			res.Tags = tags
			res.FieldSources[FieldTags] = site
			break
		}
	}

	// URL list fields concatenate across sites in chain order (deduplicated).
	var posters []string
	for _, site := range resolveChain(FieldPoster, siteOrder, fieldPriority, available) {
		posters = append(posters, available[site].PosterURLs...)
	}
	res.PosterURLs = dedupStrings(posters)

	var thumbs []string
	for _, site := range resolveChain(FieldThumb, siteOrder, fieldPriority, available) {
		thumbs = append(thumbs, available[site].ThumbURLs...)
	}
	res.ThumbURLs = dedupStrings(thumbs)

	for _, site := range resolveChain(FieldExtrafanart, siteOrder, fieldPriority, available) {
		stills := dedupStrings(available[site].Extrafanart)
		if len(stills) > 0 {
			res.Extrafanart[site] = stills
		}
	}

	for _, site := range resolveChain(FieldScore, siteOrder, fieldPriority, available) {
		raw := available[site]
		if raw.Score != nil {
			res.Scores[site] = normalizeScore(*raw.Score, raw.ScoreMax)
		}
	}

	return res
}

// ApplyAuto updates target with aggregated values in AUTO mode:
// - target.Raw always merges new site snapshots (preserving previously cached sites).
// - Locked fields keep their existing values and existing FieldSources.
func ApplyAuto(target *model.Metadata, agg *Result, rawBySite map[string]*scraper.RawMetadata) {
	if target.Raw == nil {
		target.Raw = map[string]map[string]any{}
	}
	for site, raw := range rawBySite {
		if raw == nil {
			continue
		}
		if m := scraper.RawMetadataToMap(raw); m != nil {
			target.Raw[strings.ToLower(strings.TrimSpace(site))] = m
		}
	}

	if target.FieldSources == nil {
		target.FieldSources = map[string]string{}
	}

	locked := make(map[string]struct{}, len(target.LockedFields))
	for _, f := range target.LockedFields {
		locked[f] = struct{}{}
	}
	isLocked := func(field string) bool {
		_, ok := locked[field]
		return ok
	}
	setSource := func(field string) {
		if src, ok := agg.FieldSources[field]; ok && src != "" {
			target.FieldSources[field] = src
		} else {
			delete(target.FieldSources, field)
		}
	}

	if !isLocked(FieldTitle) && agg.Title != "" {
		target.Title = agg.Title
		setSource(FieldTitle)
	}
	if !isLocked(FieldOriginalTitle) {
		target.OriginalTitle = agg.OriginalTitle
		setSource(FieldOriginalTitle)
	}
	if !isLocked(FieldReleaseDate) {
		target.ReleaseDate = agg.ReleaseDate
		setSource(FieldReleaseDate)
	}
	if !isLocked(FieldRuntime) {
		target.Runtime = agg.Runtime
		setSource(FieldRuntime)
	}
	if !isLocked(FieldPlot) {
		target.Plot = agg.Plot
		setSource(FieldPlot)
	}
	if !isLocked(FieldStudio) {
		target.Studio = agg.Studio
		setSource(FieldStudio)
	}
	if !isLocked(FieldPublisher) {
		target.Publisher = agg.Publisher
		setSource(FieldPublisher)
	}
	if !isLocked(FieldSeries) {
		target.Series = agg.Series
		setSource(FieldSeries)
	}
	if !isLocked(FieldDirector) {
		target.Director = agg.Director
		setSource(FieldDirector)
	}
	if !isLocked(FieldActors) {
		target.Actors = agg.Actors
		if len(agg.ActorGenders) > 0 {
			target.ActorGenders = agg.ActorGenders
		}
		setSource(FieldActors)
	}
	if !isLocked(FieldTags) {
		target.Tags = agg.Tags
		setSource(FieldTags)
	}
	if !isLocked(FieldPoster) {
		target.PosterURLs = agg.PosterURLs
	}
	if !isLocked(FieldThumb) {
		target.ThumbURLs = agg.ThumbURLs
	}
	if !isLocked(FieldExtrafanart) {
		target.Extrafanart = agg.Extrafanart
	}
	if !isLocked(FieldScore) {
		target.Scores = agg.Scores
	}
}

// ReaggregateFromRaw rebuilds unlocked fields on target purely from cached target.Raw snapshots.
func ReaggregateFromRaw(target *model.Metadata, siteOrder []string, fieldPriority map[string][]string) {
	if target == nil || len(target.Raw) == 0 {
		return
	}
	rawBySite := make(map[string]*scraper.RawMetadata, len(target.Raw))
	for site, rawMap := range target.Raw {
		if rm, err := scraper.RawMetadataFromMap(site, rawMap); err == nil && rm != nil {
			rawBySite[site] = rm
		}
	}
	agg := Aggregate(target.Number, rawBySite, siteOrder, fieldPriority)
	ApplyAuto(target, agg, nil)
}

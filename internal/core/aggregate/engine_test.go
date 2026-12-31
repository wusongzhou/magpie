package aggregate

import (
	"testing"

	"magpie/internal/core/scraper"
	"magpie/internal/model"
)

func floatPtr(v float64) *float64 { return &v }

func TestAggregateAndFieldLocks(t *testing.T) {
	rawBySite := map[string]*scraper.RawMetadata{
		"javdb": {
			Site:        "javdb",
			Number:      "SSIS-001",
			Title:       "中文标题",
			ReleaseDate: "2024-03-14",
			Studio:      "S1",
			Actors:      []scraper.RawActor{{Name: "Actor DB"}},
			Tags:        []string{"中文标签"},
			ThumbURLs:   []string{"https://jdb/thumb.jpg"},
			Score:       floatPtr(4.25),
			ScoreMax:    5.0,
		},
		"javbus": {
			Site:        "javbus",
			Number:      "SSIS-001",
			Title:       "日文标题",
			ReleaseDate: "2024-03-15",
			Runtime:     120,
			Studio:      "S1 NO.1 STYLE",
			Director:    "Director Bus",
			PosterURLs:  []string{"https://bus/poster.jpg"},
			ThumbURLs:   []string{"https://bus/thumb.jpg", "https://jdb/thumb.jpg"},
			Extrafanart: []string{"https://bus/s1.jpg"},
		},
	}

	agg := Aggregate(
		"SSIS-001",
		rawBySite,
		[]string{"javdb", "javbus"},
		map[string][]string{
			FieldStudio: {"javbus", "javdb"},
		},
	)

	if agg.Title != "中文标题" || agg.FieldSources[FieldTitle] != "javdb" {
		t.Fatalf("expected javdb title, got %q (%s)", agg.Title, agg.FieldSources[FieldTitle])
	}
	if agg.Studio != "S1 NO.1 STYLE" || agg.FieldSources[FieldStudio] != "javbus" {
		t.Fatalf("expected field priority override for studio, got %q (%s)", agg.Studio, agg.FieldSources[FieldStudio])
	}
	if agg.Runtime != 120 || agg.FieldSources[FieldRuntime] != "javbus" {
		t.Fatalf("expected fallback to javbus for runtime, got %d", agg.Runtime)
	}
	if len(agg.ThumbURLs) != 2 {
		t.Fatalf("expected deduplicated thumb urls, got %+v", agg.ThumbURLs)
	}
	if agg.Scores["javdb"] != 8.5 {
		t.Fatalf("expected normalized 10-point score 8.5, got %v", agg.Scores["javdb"])
	}

	// ApplyAuto respects LockedFields while still updating Raw.
	target := &model.Metadata{
		Number:       "SSIS-001",
		Title:        "用户自定义标题",
		FieldSources: map[string]string{FieldTitle: "manual"},
		LockedFields: []string{FieldTitle},
	}
	ApplyAuto(target, agg, rawBySite)

	if target.Title != "用户自定义标题" || target.FieldSources[FieldTitle] != "manual" {
		t.Fatalf("locked title should not be overwritten: title=%q src=%q", target.Title, target.FieldSources[FieldTitle])
	}
	if target.Studio != "S1 NO.1 STYLE" || len(target.Raw) != 2 {
		t.Fatalf("unlocked fields and raw should be updated: studio=%q rawLen=%d", target.Studio, len(target.Raw))
	}

	// Offline ReaggregateFromRaw changes studio when priority flips, still preserving locked title.
	ReaggregateFromRaw(target, []string{"javdb", "javbus"}, nil)
	if target.Studio != "S1" || target.Title != "用户自定义标题" {
		t.Fatalf("reaggregate failed: studio=%q title=%q", target.Studio, target.Title)
	}
}

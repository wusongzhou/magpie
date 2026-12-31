package library

import (
	"testing"

	"magpie/internal/model"
)

func TestPickUniqueMetadataForFile(t *testing.T) {
	cands := []model.Metadata{
		{ID: 1, Number: "010124_001", ContentType: "censored", Studio: "S1"},
		{ID: 2, Number: "010124_001", ContentType: "uncensored", Studio: "1Pondo"},
	}

	// Disambiguate by studio name in file path
	if got := pickUniqueMetadataForFile(cands, `D:\Videos\1Pondo\010124_001.mp4`, ""); got == nil || got.ID != 2 {
		t.Fatalf("expected studio match ID=2, got %+v", got)
	}

	// Disambiguate by mosaic marker vs contentType
	if got := pickUniqueMetadataForFile(cands, `D:\Videos\010124_001-U.mp4`, "uncensored"); got == nil || got.ID != 2 {
		t.Fatalf("expected mosaic match ID=2, got %+v", got)
	}

	// Ambiguous file without studio or mosaic -> must return nil (never link blindly)
	if got := pickUniqueMetadataForFile(cands, `D:\Videos\010124_001.mp4`, ""); got != nil {
		t.Fatalf("expected nil on ambiguous collision, got %+v", got)
	}
}

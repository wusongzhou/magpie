package parsing

import "testing"

func TestFoldNumber(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"SSIS-001", "ssis001"},
		{"ssis 001", "ssis001"},
		{"010115_001", "010115_001"},
		{"010115-001", "010115001"},
	}
	for _, tc := range cases {
		if got := FoldNumber(tc.in); got != tc.want {
			t.Errorf("FoldNumber(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	if FoldNumber("010115_001") == FoldNumber("010115-001") {
		t.Fatalf("underscore and hyphen date codes must remain distinct")
	}
}

func TestNumberVariantsAndSelect(t *testing.T) {
	variants := NumberVariants("390JAC-079")
	if len(variants) != 2 || variants[0] != "390JAC-079" || variants[1] != "JAC-079" {
		t.Fatalf("unexpected variants: %+v", variants)
	}

	cands := []string{"ABP-123", "JAC-079", "SSIS-001"}
	if idx := SelectNumberIndex(cands, "ssis-001"); idx != 2 {
		t.Fatalf("exact match failed: got %d, want 2", idx)
	}
	if idx := SelectNumberIndex(cands, "390JAC-079"); idx != 1 {
		t.Fatalf("variant match failed: got %d, want 1", idx)
	}
	if idx := SelectNumberIndex(cands, "NONEXIST-999"); idx != -1 {
		t.Fatalf("expected -1 for miss, got %d", idx)
	}
}

func TestGuessContentTypeAndExtract(t *testing.T) {
	cases := []struct {
		input      string
		wantNum    string
		wantType   string
	}{
		{"[Thz.la]ssis-001-C.mp4", "SSIS-001", "censored"},
		{"FC2-PPV-1234567.mkv", "FC2-PPV-1234567", "fc2"},
		{"heyzo_1234.mp4", "HEYZO-1234", "uncensored"},
		{"010115_001.mp4", "010115_001", "uncensored"},
		{"300MIUM-123.mp4", "300MIUM-123", "amateur"},
		{"KIN8-0001.mp4", "KIN8-0001", "uncensored"},
		{"kin8tengoku_42.mkv", "KIN8-0042", "uncensored"},
		{"H4610-ki221218.mp4", "H4610-ki221218", "uncensored"},
		{"MD-0100.mp4", "MD-0100", "chinese"},
		{"Blacked.26.03.29.mp4", "Blacked.26.03.29", "western"},
		{"GETCHU-12345.mp4", "GETCHU-12345", "hentai"},
	}
	for _, tc := range cases {
		num := ExtractNumberFromText(tc.input)
		if num != tc.wantNum {
			t.Errorf("ExtractNumberFromText(%q) = %q, want %q", tc.input, num, tc.wantNum)
		}
		if ct := GuessContentType(num); ct != tc.wantType {
			t.Errorf("GuessContentType(%q) = %q, want %q", num, ct, tc.wantType)
		}
	}
}

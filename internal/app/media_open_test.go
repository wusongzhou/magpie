package app

import "testing"

func TestEmbedBasicAuthURL(t *testing.T) {
	raw := "https://nas.local:5244/dav/movies/ABP-123.mp4"

	if got := embedBasicAuthURL(raw, "", "secret"); got != raw {
		t.Fatalf("empty username should leave URL unchanged, got %q", got)
	}

	got := embedBasicAuthURL(raw, "alice", "p@ss:w/ord#1")
	want := "https://alice:p%40ss%3Aw%2Ford%231@nas.local:5244/dav/movies/ABP-123.mp4"
	if got != want {
		t.Fatalf("embedBasicAuthURL = %q, want %q", got, want)
	}

	already := "https://bob:pw@nas.local:5244/dav/a.mp4"
	if got := embedBasicAuthURL(already, "alice", "other"); got != already {
		t.Fatalf("existing userinfo should not be overwritten, got %q", got)
	}
}

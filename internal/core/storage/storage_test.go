package storage

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// newMockWebDAVServer creates an in-memory HTTP WebDAV server supporting
// Basic Auth, PROPFIND (Depth 0 & 1), MKCOL, PUT, GET, and MOVE.
func newMockWebDAVServer(t *testing.T, user, pass string, initialFiles map[string][]byte) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	dirs := map[string]bool{
		"/":    true,
		"/dav": true,
	}
	files := make(map[string][]byte)
	for p, data := range initialFiles {
		clean := path.Clean("/" + strings.TrimLeft(p, "/"))
		files[clean] = append([]byte(nil), data...)
		for d := path.Dir(clean); d != "/" && d != "."; d = path.Dir(d) {
			dirs[d] = true
		}
	}

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user != "" || pass != "" {
			u, p, ok := r.BasicAuth()
			if !ok || u != user || p != pass {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
		}

		reqPath := path.Clean("/" + strings.TrimLeft(r.URL.Path, "/"))

		mu.Lock()
		defer mu.Unlock()

		switch r.Method {
		case "PROPFIND":
			depth := r.Header.Get("Depth")
			isDir := dirs[reqPath]
			_, isFile := files[reqPath]
			if !isDir && !isFile {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			var sb strings.Builder
			sb.WriteString(`<?xml version="1.0" encoding="utf-8"?><d:multistatus xmlns:d="DAV:">`)
			writeResp := func(p string, dir bool, sz int) {
				href := encodePathSegments(p)
				if dir && !strings.HasSuffix(href, "/") {
					href += "/"
				}
				rt := ""
				if dir {
					rt = "<d:collection/>"
				}
				fmt.Fprintf(&sb,
					`<d:response><d:href>%s</d:href><d:propstat><d:prop><d:resourcetype>%s</d:resourcetype><d:getcontentlength>%d</d:getcontentlength></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`,
					href, rt, sz,
				)
			}

			if isFile {
				writeResp(reqPath, false, len(files[reqPath]))
			} else {
				writeResp(reqPath, true, 0)
				if depth == "1" {
					for d := range dirs {
						if d != reqPath && path.Dir(d) == reqPath {
							writeResp(d, true, 0)
						}
					}
					for f, content := range files {
						if path.Dir(f) == reqPath {
							writeResp(f, false, len(content))
						}
					}
				}
			}
			sb.WriteString(`</d:multistatus>`)
			w.Header().Set("Content-Type", "application/xml; charset=utf-8")
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = io.WriteString(w, sb.String())

		case "MKCOL":
			if dirs[reqPath] {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			dirs[reqPath] = true
			w.WriteHeader(http.StatusCreated)

		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			files[reqPath] = body
			for d := path.Dir(reqPath); d != "/" && d != "."; d = path.Dir(d) {
				dirs[d] = true
			}
			w.WriteHeader(http.StatusCreated)

		case http.MethodGet:
			data, ok := files[reqPath]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)

		case "MOVE":
			destHeader := r.Header.Get("Destination")
			du, err := url.Parse(destHeader)
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			dstPath := path.Clean("/" + strings.TrimLeft(du.Path, "/"))
			data, ok := files[reqPath]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			delete(files, reqPath)
			files[dstPath] = data
			w.WriteHeader(http.StatusCreated)

		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
}

func TestWebDAVFSWalkMoveAndWrite(t *testing.T) {
	srv := newMockWebDAVServer(t, "alice", "secret", map[string][]byte{
		"/dav/movies/SSIS-001.mp4":             []byte("video-bytes-1"),
		"/dav/movies/中文目录/ABP-123-C.mkv":       []byte("video-bytes-2"),
		"/dav/movies/.hidden/IGNORED-999.mp4":  []byte("ignored"),
		"/dav/movies/extrafanart/STILL-01.jpg": []byte("still"),
	})
	defer srv.Close()

	// Auth failure check.
	badFS, err := NewWebDAVFS(WebDAVConfig{
		Endpoint: srv.URL + "/dav",
		RootPath: "/movies",
		Username: "alice",
		Password: "wrong",
		Client:   srv.Client(),
	})
	if err != nil {
		t.Fatalf("NewWebDAVFS: %v", err)
	}
	if err := badFS.TestConnection(context.Background()); err == nil {
		t.Fatalf("expected auth failure with wrong password")
	}

	// Valid connection.
	wfs, err := NewWebDAVFS(WebDAVConfig{
		Endpoint: srv.URL + "/dav",
		RootPath: "/movies",
		Username: "alice",
		Password: "secret",
		Client:   srv.Client(),
	})
	if err != nil {
		t.Fatalf("NewWebDAVFS: %v", err)
	}
	defer wfs.Close()

	ctx := context.Background()
	if err := wfs.TestConnection(ctx); err != nil {
		t.Fatalf("TestConnection failed: %v", err)
	}

	var found []FileEntry
	err = wfs.Walk(ctx, func(name string) bool {
		return strings.HasPrefix(name, ".") || strings.EqualFold(name, "extrafanart")
	}, func(entry FileEntry) error {
		found = append(found, entry)
		return nil
	})
	if err != nil {
		t.Fatalf("Walk failed: %v", err)
	}
	if len(found) != 2 {
		t.Fatalf("expected 2 files, got %d: %+v", len(found), found)
	}

	// ResolveTargetPath + Move + WriteFile + Exists.
	dstAbs, err := wfs.ResolveTargetPath("S1/SSIS-001/SSIS-001.mp4")
	if err != nil {
		t.Fatalf("ResolveTargetPath: %v", err)
	}
	srcAbs := srv.URL + "/dav/movies/SSIS-001.mp4"
	if err := wfs.Move(ctx, srcAbs, dstAbs); err != nil {
		t.Fatalf("Move failed: %v", err)
	}

	existsOld, err := wfs.Exists(ctx, srcAbs)
	if err != nil || existsOld {
		t.Fatalf("expected old file removed, exists=%v err=%v", existsOld, err)
	}
	existsNew, err := wfs.Exists(ctx, dstAbs)
	if err != nil || !existsNew {
		t.Fatalf("expected new file exists, exists=%v err=%v", existsNew, err)
	}

	nfoAbs, err := wfs.ResolveTargetPath("S1/SSIS-001/SSIS-001.nfo")
	if err != nil {
		t.Fatalf("ResolveTargetPath nfo: %v", err)
	}
	if err := wfs.WriteFile(ctx, nfoAbs, []byte("<movie/>")); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}
	gotNFO, err := wfs.ReadFile(ctx, nfoAbs)
	if err != nil || string(gotNFO) != "<movie/>" {
		t.Fatalf("ReadFile mismatch: %q err=%v", string(gotNFO), err)
	}

	// PlaybackURL must percent-encode non-ASCII segments.
	playURL := wfs.PlaybackURL(srv.URL + "/dav/movies/中文目录/ABP-123-C.mkv")
	if !strings.Contains(playURL, "%E4%B8%AD%E6%96%87") {
		t.Fatalf("expected percent-encoded playback URL, got %q", playURL)
	}
}

func TestLocalFSAndSMBFSPathResolution(t *testing.T) {
	tmp := t.TempDir()
	sample := filepath.Join(tmp, "SSIS-001.mp4")
	if err := os.WriteFile(sample, []byte("abc"), 0o644); err != nil {
		t.Fatalf("write sample: %v", err)
	}

	lfs, err := NewLocalFS(tmp)
	if err != nil {
		t.Fatalf("NewLocalFS: %v", err)
	}
	if err := lfs.TestConnection(context.Background()); err != nil {
		t.Fatalf("LocalFS TestConnection: %v", err)
	}
	var count int
	if err := lfs.Walk(context.Background(), nil, func(entry FileEntry) error {
		count++
		return nil
	}); err != nil {
		t.Fatalf("LocalFS Walk: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 local file, got %d", count)
	}

	// SMB config & UNC path resolution (offline).
	sfs, err := NewSMBFS(SMBConfig{
		Endpoint:  "192.168.1.10",
		ShareName: "media",
		RootPath:  "/videos",
		Username:  `WORKGROUP\nasuser`,
		Password:  "pass",
	})
	if err != nil {
		t.Fatalf("NewSMBFS: %v", err)
	}
	if sfs.domain != "WORKGROUP" || sfs.username != "nasuser" || sfs.addr != "192.168.1.10:445" {
		t.Fatalf("unexpected SMB parsed config: %+v", sfs)
	}
	unc, err := sfs.ResolveTargetPath("S1/SSIS-001/SSIS-001.mp4")
	if err != nil {
		t.Fatalf("SMBFS ResolveTargetPath: %v", err)
	}
	wantUNC := `\\192.168.1.10\media\videos\S1\SSIS-001\SSIS-001.mp4`
	if unc != wantUNC {
		t.Fatalf("want %q, got %q", wantUNC, unc)
	}
}

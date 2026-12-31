package library_test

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

	"magpie/internal/core/config"
	"magpie/internal/core/db"
	"magpie/internal/core/library"
	"magpie/internal/core/organize"
	"magpie/internal/model"
)

func startMockWebDAV(t *testing.T, initial map[string][]byte) (*httptest.Server, func(p string) bool) {
	t.Helper()
	var mu sync.Mutex
	dirs := map[string]bool{"/": true, "/dav": true}
	files := make(map[string][]byte)
	for p, b := range initial {
		clean := path.Clean("/" + strings.TrimLeft(p, "/"))
		files[clean] = append([]byte(nil), b...)
		for d := path.Dir(clean); d != "/" && d != "."; d = path.Dir(d) {
			dirs[d] = true
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
			writeItem := func(p string, dir bool, sz int) {
				rt := ""
				href := p
				if dir {
					rt = "<d:collection/>"
					if !strings.HasSuffix(href, "/") {
						href += "/"
					}
				}
				fmt.Fprintf(&sb,
					`<d:response><d:href>%s</d:href><d:propstat><d:prop><d:resourcetype>%s</d:resourcetype><d:getcontentlength>%d</d:getcontentlength></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`,
					href, rt, sz)
			}
			if isFile {
				writeItem(reqPath, false, len(files[reqPath]))
			} else {
				writeItem(reqPath, true, 0)
				if depth == "1" {
					for d := range dirs {
						if d != reqPath && path.Dir(d) == reqPath {
							writeItem(d, true, 0)
						}
					}
					for f, b := range files {
						if path.Dir(f) == reqPath {
							writeItem(f, false, len(b))
						}
					}
				}
			}
			sb.WriteString(`</d:multistatus>`)
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = io.WriteString(w, sb.String())
		case "MKCOL":
			dirs[reqPath] = true
			w.WriteHeader(http.StatusCreated)
		case http.MethodPut:
			b, _ := io.ReadAll(r.Body)
			files[reqPath] = b
			w.WriteHeader(http.StatusCreated)
		case "MOVE":
			du, _ := url.Parse(r.Header.Get("Destination"))
			dst := path.Clean("/" + strings.TrimLeft(du.Path, "/"))
			files[dst] = files[reqPath]
			delete(files, reqPath)
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	hasFile := func(p string) bool {
		mu.Lock()
		defer mu.Unlock()
		_, ok := files[p]
		return ok
	}
	return srv, hasFile
}

func TestWebDAVScanAndOrganize(t *testing.T) {
	srv, hasFile := startMockWebDAV(t, map[string][]byte{
		"/dav/incoming/SSIS-001.mp4": []byte("fake-video"),
	})
	defer srv.Close()

	tmp := t.TempDir()
	gormDB, err := db.Open(filepath.Join(tmp, "test.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer db.Close(gormDB)

	meta := model.Metadata{
		Number:      "SSIS-001",
		Title:       "Test Title",
		Studio:      "S1",
		ContentType: "censored",
	}
	if err := gormDB.Create(&meta).Error; err != nil {
		t.Fatalf("create meta: %v", err)
	}

	lib := model.Library{
		Name:          "NAS WebDAV",
		SourceType:    "webdav",
		Endpoint:      srv.URL + "/dav",
		RootPath:      "/incoming",
		Automation:    "watch",
		MoveMode:      "move",
		VideoTemplate: "{studio}/{number}/{number}",
		WriteNFO:      true,
	}
	if err := gormDB.Create(&lib).Error; err != nil {
		t.Fatalf("create lib: %v", err)
	}

	scanner := library.NewScanner(gormDB, nil, nil, nil)
	scanRes, err := scanner.ScanLibrary(context.Background(), lib)
	if err != nil {
		t.Fatalf("ScanLibrary: %v", err)
	}
	if scanRes.Added != 1 || scanRes.Linked != 1 {
		t.Fatalf("unexpected scan result: %+v", scanRes)
	}

	var mf model.MediaFile
	if err := gormDB.First(&mf).Error; err != nil {
		t.Fatalf("find media file: %v", err)
	}

	org := organize.NewOrganizer(gormDB, nil, tmp)
	orgRes, err := org.OrganizeFile(context.Background(), &mf, &meta, &lib, config.DefaultConfig())
	if err != nil {
		t.Fatalf("OrganizeFile (remote move): %v", err)
	}
	if !hasFile("/dav/incoming/S1/SSIS-001/SSIS-001.mp4") {
		t.Fatalf("expected moved remote video, target=%s", orgRes.TargetPath)
	}
	if !hasFile("/dav/incoming/S1/SSIS-001/SSIS-001.nfo") {
		t.Fatalf("expected uploaded remote NFO, nfo=%s", orgRes.NFOPath)
	}

	// Test local STRM generation from the remote file.
	strmDir := filepath.Join(tmp, "strm_out")
	lib.MoveMode = "strm"
	lib.StrmOutputDir = strmDir
	strmRes, err := org.OrganizeFile(context.Background(), &mf, &meta, &lib, config.DefaultConfig())
	if err != nil {
		t.Fatalf("OrganizeFile (remote strm): %v", err)
	}
	content, err := os.ReadFile(strmRes.TargetPath)
	if err != nil {
		t.Fatalf("read strm: %v", err)
	}
	if !strings.Contains(string(content), "/dav/incoming/S1/SSIS-001/SSIS-001.mp4") {
		t.Fatalf("unexpected strm content: %q", string(content))
	}
}

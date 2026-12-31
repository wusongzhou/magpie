package storage

import (
	"context"
	"fmt"
	"path"
	"strings"

	"magpie/internal/model"
)

const (
	SourceLocal  = "local"
	SourceWebDAV = "webdav"
	SourceSMB    = "smb"
)

// FileEntry represents a single discovered file inside a storage backend.
type FileEntry struct {
	RelPath string // POSIX relative path from the library root, e.g. "sub/SSIS-001.mp4"
	AbsPath string // Canonical path stored in MediaFile.Path (local path, WebDAV URL, or SMB UNC path)
	Size    int64
	IsDir   bool
}

// FS abstracts local, WebDAV, and SMB media library backends behind a pure-Go interface.
type FS interface {
	Kind() string
	TestConnection(ctx context.Context) error
	Walk(ctx context.Context, shouldSkipDir func(name string) bool, fn func(entry FileEntry) error) error
	Exists(ctx context.Context, absPath string) (bool, error)
	MkdirAll(ctx context.Context, absDir string) error
	Move(ctx context.Context, srcAbs, dstAbs string) error
	WriteFile(ctx context.Context, absPath string, data []byte) error
	ReadFile(ctx context.Context, absPath string) ([]byte, error)
	ResolveTargetPath(relPosix string) (string, error)
	PlaybackURL(absPath string) string
	Close() error
}

// NormalizeSourceType returns a canonical source type ("local", "webdav", or "smb").
func NormalizeSourceType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case SourceWebDAV:
		return SourceWebDAV
	case SourceSMB:
		return SourceSMB
	default:
		return SourceLocal
	}
}

// IsRemote returns true when the library uses WebDAV or SMB rather than the local filesystem.
func IsRemote(lib model.Library) bool {
	st := NormalizeSourceType(lib.SourceType)
	return st == SourceWebDAV || st == SourceSMB
}

// NormalizeRemoteSubPath cleans a remote sub-path to a leading-slash POSIX path ("/" or "/a/b").
func NormalizeRemoteSubPath(raw string) string {
	p := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	if p == "" || p == "." {
		return "/"
	}
	cleaned := path.Clean("/" + p)
	if cleaned == "." || cleaned == "" {
		return "/"
	}
	return cleaned
}

// OpenForLibrary creates a storage backend handle for the given library.
// Callers must defer Close() on the returned FS.
func OpenForLibrary(lib model.Library) (FS, error) {
	switch NormalizeSourceType(lib.SourceType) {
	case SourceLocal:
		return NewLocalFS(lib.RootPath)
	case SourceWebDAV:
		return NewWebDAVFS(WebDAVConfig{
			Endpoint: lib.Endpoint,
			RootPath: lib.RootPath,
			Username: lib.Username,
			Password: lib.Password,
		})
	case SourceSMB:
		return NewSMBFS(SMBConfig{
			Endpoint:  lib.Endpoint,
			ShareName: lib.ShareName,
			RootPath:  lib.RootPath,
			Username:  lib.Username,
			Password:  lib.Password,
		})
	default:
		return nil, fmt.Errorf("不支持的媒体库来源类型: %s", lib.SourceType)
	}
}

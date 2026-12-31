package storage

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// LocalFS implements FS for the local OS filesystem.
type LocalFS struct {
	root string
}

func NewLocalFS(rootPath string) (*LocalFS, error) {
	absRoot, err := filepath.Abs(strings.TrimSpace(rootPath))
	if err != nil {
		return nil, fmt.Errorf("解析本地目录失败: %w", err)
	}
	return &LocalFS{root: absRoot}, nil
}

func (l *LocalFS) Kind() string { return SourceLocal }

func (l *LocalFS) TestConnection(_ context.Context) error {
	info, err := os.Stat(l.root)
	if err != nil {
		return fmt.Errorf("本地目录不可访问: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("路径不是目录: %s", l.root)
	}
	return nil
}

func (l *LocalFS) Walk(ctx context.Context, shouldSkipDir func(name string) bool, fn func(entry FileEntry) error) error {
	if err := l.TestConnection(ctx); err != nil {
		return err
	}
	return filepath.WalkDir(l.root, func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != l.root && shouldSkipDir != nil && shouldSkipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		info, statErr := d.Info()
		if statErr != nil {
			return nil
		}
		absFile, _ := filepath.Abs(p)
		rel, _ := filepath.Rel(l.root, absFile)
		return fn(FileEntry{
			RelPath: filepath.ToSlash(rel),
			AbsPath: absFile,
			Size:    info.Size(),
			IsDir:   false,
		})
	})
}

func (l *LocalFS) Exists(_ context.Context, absPath string) (bool, error) {
	_, err := os.Stat(absPath)
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, err
}

func (l *LocalFS) MkdirAll(_ context.Context, absDir string) error {
	return os.MkdirAll(absDir, 0o755)
}

func (l *LocalFS) Move(_ context.Context, srcAbs, dstAbs string) error {
	if strings.EqualFold(filepath.Clean(srcAbs), filepath.Clean(dstAbs)) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dstAbs), 0o755); err != nil {
		return err
	}
	if err := os.Rename(srcAbs, dstAbs); err == nil {
		return nil
	}
	in, err := os.Open(srcAbs)
	if err != nil {
		return err
	}
	out, err := os.Create(dstAbs)
	if err != nil {
		_ = in.Close()
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = in.Close()
		return err
	}
	if err := out.Close(); err != nil {
		_ = in.Close()
		return err
	}
	_ = in.Close()
	return os.Remove(srcAbs)
}

func (l *LocalFS) WriteFile(_ context.Context, absPath string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(absPath, data, 0o644)
}

func (l *LocalFS) ReadFile(_ context.Context, absPath string) ([]byte, error) {
	return os.ReadFile(absPath)
}

func (l *LocalFS) ResolveTargetPath(relPosix string) (string, error) {
	cleanRel := filepath.FromSlash(strings.TrimPrefix(relPosix, "/"))
	absTarget, err := filepath.Abs(filepath.Join(l.root, cleanRel))
	if err != nil {
		return "", err
	}
	checkRel, err := filepath.Rel(l.root, absTarget)
	if err != nil || checkRel == ".." || strings.HasPrefix(checkRel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("target path escapes library root")
	}
	return absTarget, nil
}

func (l *LocalFS) PlaybackURL(absPath string) string {
	return absPath
}

func (l *LocalFS) Close() error { return nil }

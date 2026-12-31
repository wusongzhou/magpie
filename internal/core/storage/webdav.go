package storage

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

type WebDAVConfig struct {
	Endpoint string
	RootPath string
	Username string
	Password string
	Client   *http.Client
}

// WebDAVFS implements FS over pure-Go WebDAV (PROPFIND/MKCOL/PUT/MOVE/GET).
type WebDAVFS struct {
	baseURL   *url.URL // parsed Endpoint without trailing slash
	basePath  string   // unescaped base path from Endpoint, e.g. "/dav" or ""
	rootPath  string   // normalized sub-path under Endpoint, e.g. "/movies" or "/"
	username  string
	password  string
	client    *http.Client
	fullRoot  string // combined server path: basePath + rootPath (e.g. "/dav/movies")
	urlPrefix string // scheme://host (e.g. "https://nas.local:5244")
}

const propfindBody = `<?xml version="1.0" encoding="utf-8"?>
<d:propfind xmlns:d="DAV:">
  <d:prop>
    <d:resourcetype/>
    <d:getcontentlength/>
  </d:prop>
</d:propfind>`

func NewWebDAVFS(cfg WebDAVConfig) (*WebDAVFS, error) {
	rawEndpoint := strings.TrimSpace(cfg.Endpoint)
	if rawEndpoint == "" {
		return nil, fmt.Errorf("WebDAV 地址不能为空")
	}
	if !strings.HasPrefix(strings.ToLower(rawEndpoint), "http://") &&
		!strings.HasPrefix(strings.ToLower(rawEndpoint), "https://") {
		rawEndpoint = "http://" + rawEndpoint
	}
	u, err := url.Parse(rawEndpoint)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("无效的 WebDAV 地址: %s", cfg.Endpoint)
	}
	u.RawQuery = ""
	u.Fragment = ""

	basePath := strings.TrimRight(u.Path, "/")
	rootSub := NormalizeRemoteSubPath(cfg.RootPath)
	fullRoot := joinPosix(basePath, rootSub)

	client := cfg.Client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}

	return &WebDAVFS{
		baseURL:   u,
		basePath:  basePath,
		rootPath:  rootSub,
		username:  strings.TrimSpace(cfg.Username),
		password:  cfg.Password,
		client:    client,
		fullRoot:  fullRoot,
		urlPrefix: u.Scheme + "://" + u.Host,
	}, nil
}

func (w *WebDAVFS) Kind() string { return SourceWebDAV }

func joinPosix(a, b string) string {
	joined := path.Clean("/" + strings.TrimLeft(a, "/") + "/" + strings.TrimLeft(b, "/"))
	if joined == "." || joined == "" {
		return "/"
	}
	return joined
}

// encodePathSegments percent-encodes each path segment individually while preserving "/".
func encodePathSegments(p string) string {
	if p == "" || p == "/" {
		return "/"
	}
	parts := strings.Split(strings.TrimPrefix(p, "/"), "/")
	for i, seg := range parts {
		parts[i] = url.PathEscape(seg)
	}
	return "/" + strings.Join(parts, "/")
}

func (w *WebDAVFS) requestURL(serverPath string, isDir bool) string {
	enc := encodePathSegments(serverPath)
	if isDir && !strings.HasSuffix(enc, "/") {
		enc += "/"
	}
	return w.urlPrefix + enc
}

// displayAbsPath returns the canonical human-readable URL stored in MediaFile.Path.
func (w *WebDAVFS) displayAbsPath(serverPath string) string {
	return w.urlPrefix + serverPath
}

// serverPathFromAbs extracts the unescaped server path from a canonical displayAbsPath or encoded URL.
func (w *WebDAVFS) serverPathFromAbs(absPath string) (string, error) {
	trimmed := strings.TrimSpace(absPath)
	if strings.HasPrefix(trimmed, w.urlPrefix) {
		rest := strings.TrimPrefix(trimmed, w.urlPrefix)
		if rest == "" {
			return "/", nil
		}
		return path.Clean("/" + strings.TrimLeft(rest, "/")), nil
	}
	u, err := url.Parse(trimmed)
	if err == nil && u.Scheme != "" && u.Host != "" {
		return path.Clean("/" + strings.TrimLeft(u.Path, "/")), nil
	}
	return "", fmt.Errorf("路径不属于当前 WebDAV 服务器: %s", absPath)
}

func (w *WebDAVFS) doReq(ctx context.Context, method, targetURL string, headers map[string]string, body []byte) (*http.Response, error) {
	var bodyReader io.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, targetURL, bodyReader)
	if err != nil {
		return nil, err
	}
	if w.username != "" || w.password != "" {
		req.SetBasicAuth(w.username, w.password)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	return w.client.Do(req)
}

type davMultistatus struct {
	Responses []davResponse `xml:"response"`
}

type davResponse struct {
	Href      string        `xml:"href"`
	Propstats []davPropstat `xml:"propstat"`
}

type davPropstat struct {
	Status string  `xml:"status"`
	Prop   davProp `xml:"prop"`
}

type davProp struct {
	ResourceType  davResourceType `xml:"resourcetype"`
	ContentLength string          `xml:"getcontentlength"`
}

type davResourceType struct {
	Collection *struct{} `xml:"collection"`
}

type davItem struct {
	ServerPath string
	Name       string
	IsDir      bool
	Size       int64
}

func (w *WebDAVFS) propfind(ctx context.Context, serverPath string, depth string) ([]davItem, error) {
	targetURL := w.requestURL(serverPath, depth == "1")
	resp, err := w.doReq(ctx, "PROPFIND", targetURL, map[string]string{
		"Depth":        depth,
		"Content-Type": "application/xml; charset=utf-8",
	}, []byte(propfindBody))
	if err != nil {
		return nil, fmt.Errorf("WebDAV 连接失败: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusMultiStatus, http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, fmt.Errorf("WebDAV 认证失败 (HTTP %d)，请检查用户名和密码", resp.StatusCode)
	case http.StatusNotFound:
		return nil, fmt.Errorf("WebDAV 目录不存在 (HTTP 404): %s", serverPath)
	default:
		return nil, fmt.Errorf("WebDAV 请求失败 (HTTP %d)", resp.StatusCode)
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, fmt.Errorf("读取 WebDAV 响应失败: %w", err)
	}
	var ms davMultistatus
	if err := xml.Unmarshal(raw, &ms); err != nil {
		return nil, fmt.Errorf("解析 WebDAV XML 失败: %w", err)
	}

	items := make([]davItem, 0, len(ms.Responses))
	for _, r := range ms.Responses {
		hrefPath := parseHrefPath(r.Href)
		if hrefPath == "" {
			continue
		}
		var isDir bool
		var size int64
		for _, ps := range r.Propstats {
			if !strings.Contains(ps.Status, " 200") {
				continue
			}
			if ps.Prop.ResourceType.Collection != nil {
				isDir = true
			}
			if sz, pErr := strconv.ParseInt(strings.TrimSpace(ps.Prop.ContentLength), 10, 64); pErr == nil && sz > 0 {
				size = sz
			}
		}
		if strings.HasSuffix(r.Href, "/") {
			isDir = true
		}
		items = append(items, davItem{
			ServerPath: hrefPath,
			Name:       path.Base(hrefPath),
			IsDir:      isDir,
			Size:       size,
		})
	}
	return items, nil
}

func parseHrefPath(href string) string {
	href = strings.TrimSpace(href)
	if href == "" {
		return ""
	}
	u, err := url.Parse(href)
	if err != nil {
		return ""
	}
	p := u.Path
	if p == "" {
		p = "/"
	}
	return path.Clean("/" + strings.TrimLeft(p, "/"))
}

func (w *WebDAVFS) TestConnection(ctx context.Context) error {
	items, err := w.propfind(ctx, w.fullRoot, "0")
	if err != nil {
		return err
	}
	if len(items) == 0 {
		return fmt.Errorf("WebDAV 服务器未返回目录属性")
	}
	return nil
}

func (w *WebDAVFS) Walk(ctx context.Context, shouldSkipDir func(name string) bool, fn func(entry FileEntry) error) error {
	visited := make(map[string]struct{})
	var walkDir func(dirPath string) error
	walkDir = func(dirPath string) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		normDir := path.Clean("/" + strings.TrimLeft(dirPath, "/"))
		if _, seen := visited[normDir]; seen {
			return nil
		}
		visited[normDir] = struct{}{}

		items, err := w.propfind(ctx, normDir, "1")
		if err != nil {
			if normDir == w.fullRoot {
				return err
			}
			return nil
		}

		for _, it := range items {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			// Skip self entry returned by PROPFIND Depth: 1.
			if it.ServerPath == normDir {
				continue
			}
			if it.IsDir {
				if shouldSkipDir != nil && shouldSkipDir(it.Name) {
					continue
				}
				if err := walkDir(it.ServerPath); err != nil {
					return err
				}
				continue
			}
			rel := strings.TrimPrefix(it.ServerPath, w.fullRoot)
			rel = strings.TrimPrefix(rel, "/")
			if err := fn(FileEntry{
				RelPath: rel,
				AbsPath: w.displayAbsPath(it.ServerPath),
				Size:    it.Size,
				IsDir:   false,
			}); err != nil {
				return err
			}
		}
		return nil
	}
	return walkDir(w.fullRoot)
}

func (w *WebDAVFS) Exists(ctx context.Context, absPath string) (bool, error) {
	sp, err := w.serverPathFromAbs(absPath)
	if err != nil {
		return false, err
	}
	resp, err := w.doReq(ctx, "PROPFIND", w.requestURL(sp, false), map[string]string{
		"Depth":        "0",
		"Content-Type": "application/xml; charset=utf-8",
	}, []byte(propfindBody))
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode == http.StatusNotFound {
		return false, nil
	}
	if resp.StatusCode == http.StatusMultiStatus || resp.StatusCode == http.StatusOK {
		return true, nil
	}
	return false, fmt.Errorf("WebDAV 检查存在性失败 (HTTP %d)", resp.StatusCode)
}

func (w *WebDAVFS) MkdirAll(ctx context.Context, absDir string) error {
	sp, err := w.serverPathFromAbs(absDir)
	if err != nil {
		return err
	}
	if sp == "/" || sp == w.fullRoot {
		return nil
	}

	// Only create segments strictly below w.fullRoot (or basePath if outside).
	prefix := strings.TrimRight(w.fullRoot, "/")
	rel := strings.TrimPrefix(sp, prefix)
	rel = strings.Trim(rel, "/")
	if rel == "" {
		return nil
	}

	cur := prefix
	for _, seg := range strings.Split(rel, "/") {
		if seg == "" {
			continue
		}
		cur = cur + "/" + seg
		resp, err := w.doReq(ctx, "MKCOL", w.requestURL(cur, true), nil, nil)
		if err != nil {
			return fmt.Errorf("WebDAV 创建目录失败 (%s): %w", cur, err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		switch resp.StatusCode {
		case http.StatusCreated, http.StatusOK, http.StatusNoContent,
			http.StatusMethodNotAllowed, http.StatusMovedPermanently, http.StatusFound:
			// Created or already exists.
		default:
			return fmt.Errorf("WebDAV MKCOL 失败 (%s, HTTP %d)", cur, resp.StatusCode)
		}
	}
	return nil
}

func (w *WebDAVFS) Move(ctx context.Context, srcAbs, dstAbs string) error {
	srcPath, err := w.serverPathFromAbs(srcAbs)
	if err != nil {
		return err
	}
	dstPath, err := w.serverPathFromAbs(dstAbs)
	if err != nil {
		return err
	}
	if srcPath == dstPath {
		return nil
	}
	parentDir := path.Dir(dstPath)
	if err := w.MkdirAll(ctx, w.displayAbsPath(parentDir)); err != nil {
		return err
	}

	resp, err := w.doReq(ctx, "MOVE", w.requestURL(srcPath, false), map[string]string{
		"Destination": w.requestURL(dstPath, false),
		"Overwrite":   "T",
	}, nil)
	if err != nil {
		return fmt.Errorf("WebDAV MOVE 失败: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("WebDAV MOVE 失败 (HTTP %d)", resp.StatusCode)
	}
	return nil
}

func (w *WebDAVFS) WriteFile(ctx context.Context, absPath string, data []byte) error {
	sp, err := w.serverPathFromAbs(absPath)
	if err != nil {
		return err
	}
	parentDir := path.Dir(sp)
	if err := w.MkdirAll(ctx, w.displayAbsPath(parentDir)); err != nil {
		return err
	}
	resp, err := w.doReq(ctx, http.MethodPut, w.requestURL(sp, false), map[string]string{
		"Content-Type": "application/octet-stream",
	}, data)
	if err != nil {
		return fmt.Errorf("WebDAV PUT 失败: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("WebDAV PUT 失败 (HTTP %d)", resp.StatusCode)
	}
	return nil
}

func (w *WebDAVFS) ReadFile(ctx context.Context, absPath string) ([]byte, error) {
	sp, err := w.serverPathFromAbs(absPath)
	if err != nil {
		return nil, err
	}
	resp, err := w.doReq(ctx, http.MethodGet, w.requestURL(sp, false), nil, nil)
	if err != nil {
		return nil, fmt.Errorf("WebDAV GET 失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("WebDAV GET 失败 (HTTP %d)", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func (w *WebDAVFS) ResolveTargetPath(relPosix string) (string, error) {
	cleanRel := strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(relPosix, "\\", "/")), "/")
	if cleanRel == "" || cleanRel == "." || strings.HasPrefix(cleanRel, "..") {
		return "", fmt.Errorf("target path escapes library root")
	}
	targetServerPath := joinPosix(w.fullRoot, cleanRel)
	return w.displayAbsPath(targetServerPath), nil
}

func (w *WebDAVFS) PlaybackURL(absPath string) string {
	sp, err := w.serverPathFromAbs(absPath)
	if err != nil {
		return absPath
	}
	return w.requestURL(sp, false)
}

func (w *WebDAVFS) Close() error { return nil }

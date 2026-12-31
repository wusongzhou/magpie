package storage

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/hirochachacha/go-smb2"
)

type SMBConfig struct {
	Endpoint  string // host or host:port (default 445)
	ShareName string
	RootPath  string // sub-path inside share, e.g. "/" or "/movies"
	Username  string
	Password  string
}

// SMBFS implements FS over pure-Go SMB2/SMB3 (zero CGO).
type SMBFS struct {
	host      string // hostname/IP without port (for Windows UNC display)
	addr      string // host:port for TCP dial
	shareName string
	rootSub   string // normalized sub-path inside share without leading slash ("" or "movies")
	domain    string
	username  string
	password  string

	mu      sync.Mutex
	conn    net.Conn
	session *smb2.Session
	share   *smb2.Share
}

func NewSMBFS(cfg SMBConfig) (*SMBFS, error) {
	raw := strings.TrimSpace(cfg.Endpoint)
	raw = strings.TrimPrefix(raw, "smb://")
	raw = strings.TrimPrefix(raw, "SMB://")
	raw = strings.TrimLeft(raw, `\/`)
	raw = strings.TrimRight(raw, `\/`)
	if raw == "" {
		return nil, fmt.Errorf("SMB 服务器地址不能为空")
	}

	host := raw
	addr := raw
	if h, p, err := net.SplitHostPort(raw); err == nil {
		host = h
		addr = net.JoinHostPort(h, p)
	} else {
		addr = net.JoinHostPort(raw, "445")
	}

	shareName := strings.Trim(strings.TrimSpace(cfg.ShareName), `\/`)
	if shareName == "" {
		return nil, fmt.Errorf("SMB 共享名不能为空")
	}

	rootNorm := NormalizeRemoteSubPath(cfg.RootPath)
	rootSub := strings.TrimPrefix(rootNorm, "/")

	domain := ""
	user := strings.TrimSpace(cfg.Username)
	if idx := strings.Index(user, `\`); idx > 0 {
		domain = user[:idx]
		user = user[idx+1:]
	}

	return &SMBFS{
		host:      host,
		addr:      addr,
		shareName: shareName,
		rootSub:   rootSub,
		domain:    domain,
		username:  user,
		password:  cfg.Password,
	}, nil
}

func (s *SMBFS) Kind() string { return SourceSMB }

func (s *SMBFS) ensureMounted(ctx context.Context) (*smb2.Share, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.share != nil {
		return s.share, nil
	}

	dialer := &net.Dialer{Timeout: 10 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", s.addr)
	if err != nil {
		return nil, fmt.Errorf("无法连接 SMB 服务器 %s: %w", s.addr, err)
	}

	d := &smb2.Dialer{
		Initiator: &smb2.NTLMInitiator{
			User:     s.username,
			Password: s.password,
			Domain:   s.domain,
		},
	}
	session, err := d.DialContext(ctx, conn)
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("SMB 认证失败: %w", err)
	}

	share, err := session.Mount(s.shareName)
	if err != nil {
		_ = session.Logoff()
		_ = conn.Close()
		return nil, fmt.Errorf("SMB 挂载共享 %q 失败: %w", s.shareName, err)
	}

	s.conn = conn
	s.session = session
	s.share = share
	return share, nil
}

// uncPath returns a Windows UNC path (\\host\share\rel\path) for a share-relative POSIX path.
func (s *SMBFS) uncPath(shareRel string) string {
	clean := strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(shareRel, "\\", "/")), "/")
	if clean == "" || clean == "." {
		return fmt.Sprintf(`\\%s\%s`, s.host, s.shareName)
	}
	return fmt.Sprintf(`\\%s\%s\%s`, s.host, s.shareName, strings.ReplaceAll(clean, "/", `\`))
}

// shareRelFromAbs converts a UNC path (\\host\share\...) back to a share-relative POSIX path.
func (s *SMBFS) shareRelFromAbs(absPath string) (string, error) {
	prefix := fmt.Sprintf(`\\%s\%s`, s.host, s.shareName)
	normAbs := strings.ReplaceAll(strings.TrimSpace(absPath), "/", `\`)
	if !strings.HasPrefix(strings.ToLower(normAbs), strings.ToLower(prefix)) {
		return "", fmt.Errorf("路径不属于当前 SMB 共享: %s", absPath)
	}
	rest := strings.TrimPrefix(normAbs[len(prefix):], `\`)
	return strings.ReplaceAll(rest, `\`, "/"), nil
}

func (s *SMBFS) smbDirArg(shareRel string) string {
	clean := strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(shareRel, "\\", "/")), "/")
	if clean == "" || clean == "." {
		return "."
	}
	return clean
}

func (s *SMBFS) TestConnection(ctx context.Context) error {
	share, err := s.ensureMounted(ctx)
	if err != nil {
		return err
	}
	dir := s.smbDirArg(s.rootSub)
	info, err := share.Stat(dir)
	if err != nil {
		return fmt.Errorf("SMB 目录不存在或无权访问 (%s): %w", dir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("SMB 路径不是目录: %s", dir)
	}
	return nil
}

func (s *SMBFS) Walk(ctx context.Context, shouldSkipDir func(name string) bool, fn func(entry FileEntry) error) error {
	share, err := s.ensureMounted(ctx)
	if err != nil {
		return err
	}
	var walkDir func(shareRel string) error
	walkDir = func(shareRel string) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		entries, err := share.ReadDir(s.smbDirArg(shareRel))
		if err != nil {
			if shareRel == s.rootSub {
				return fmt.Errorf("读取 SMB 目录失败: %w", err)
			}
			return nil
		}
		for _, e := range entries {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			name := e.Name()
			if name == "." || name == ".." {
				continue
			}
			childShareRel := name
			if shareRel != "" {
				childShareRel = shareRel + "/" + name
			}
			if e.IsDir() {
				if shouldSkipDir != nil && shouldSkipDir(name) {
					continue
				}
				if err := walkDir(childShareRel); err != nil {
					return err
				}
				continue
			}
			relFromRoot := childShareRel
			if s.rootSub != "" {
				relFromRoot = strings.TrimPrefix(childShareRel, s.rootSub+"/")
			}
			if err := fn(FileEntry{
				RelPath: relFromRoot,
				AbsPath: s.uncPath(childShareRel),
				Size:    e.Size(),
				IsDir:   false,
			}); err != nil {
				return err
			}
		}
		return nil
	}
	return walkDir(s.rootSub)
}

func (s *SMBFS) Exists(ctx context.Context, absPath string) (bool, error) {
	share, err := s.ensureMounted(ctx)
	if err != nil {
		return false, err
	}
	rel, err := s.shareRelFromAbs(absPath)
	if err != nil {
		return false, err
	}
	_, err = share.Stat(s.smbDirArg(rel))
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

func (s *SMBFS) MkdirAll(ctx context.Context, absDir string) error {
	share, err := s.ensureMounted(ctx)
	if err != nil {
		return err
	}
	rel, err := s.shareRelFromAbs(absDir)
	if err != nil {
		return err
	}
	if rel == "" || rel == "." {
		return nil
	}
	return share.MkdirAll(rel, 0o755)
}

func (s *SMBFS) Move(ctx context.Context, srcAbs, dstAbs string) error {
	share, err := s.ensureMounted(ctx)
	if err != nil {
		return err
	}
	srcRel, err := s.shareRelFromAbs(srcAbs)
	if err != nil {
		return err
	}
	dstRel, err := s.shareRelFromAbs(dstAbs)
	if err != nil {
		return err
	}
	if strings.EqualFold(srcRel, dstRel) {
		return nil
	}
	parent := path.Dir(dstRel)
	if parent != "." && parent != "" {
		if err := share.MkdirAll(parent, 0o755); err != nil {
			return err
		}
	}
	return share.Rename(srcRel, dstRel)
}

func (s *SMBFS) WriteFile(ctx context.Context, absPath string, data []byte) error {
	share, err := s.ensureMounted(ctx)
	if err != nil {
		return err
	}
	rel, err := s.shareRelFromAbs(absPath)
	if err != nil {
		return err
	}
	parent := path.Dir(rel)
	if parent != "." && parent != "" {
		if err := share.MkdirAll(parent, 0o755); err != nil {
			return err
		}
	}
	return share.WriteFile(rel, data, 0o644)
}

func (s *SMBFS) ReadFile(ctx context.Context, absPath string) ([]byte, error) {
	share, err := s.ensureMounted(ctx)
	if err != nil {
		return nil, err
	}
	rel, err := s.shareRelFromAbs(absPath)
	if err != nil {
		return nil, err
	}
	return share.ReadFile(rel)
}

func (s *SMBFS) ResolveTargetPath(relPosix string) (string, error) {
	cleanRel := strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(relPosix, "\\", "/")), "/")
	if cleanRel == "" || cleanRel == "." || strings.HasPrefix(cleanRel, "..") {
		return "", fmt.Errorf("target path escapes library root")
	}
	shareRel := cleanRel
	if s.rootSub != "" {
		shareRel = s.rootSub + "/" + cleanRel
	}
	return s.uncPath(shareRel), nil
}

func (s *SMBFS) PlaybackURL(absPath string) string {
	return absPath
}

func (s *SMBFS) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.share != nil {
		_ = s.share.Umount()
		s.share = nil
	}
	if s.session != nil {
		_ = s.session.Logoff()
		s.session = nil
	}
	if s.conn != nil {
		_ = s.conn.Close()
		s.conn = nil
	}
	return nil
}

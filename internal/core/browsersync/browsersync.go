package browsersync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// SessionInfo describes an active visible browser session opened for manual login/verification.
type SessionInfo struct {
	Site    string `json:"site"`
	URL     string `json:"url"`
	Browser string `json:"browser"`
}

// SessionResult holds the User-Agent and matching domain cookies read from the browser session.
type SessionResult struct {
	Site        string `json:"site"`
	URL         string `json:"url"`
	UserAgent   string `json:"userAgent"`
	Cookie      string `json:"cookie"`
	CookieCount int    `json:"cookieCount"`
}

type activeSession struct {
	cmd         *exec.Cmd
	port        int
	siteName    string
	targetURL   string
	browserPath string
}

// Manager manages at most one visible Chrome/Edge session for manual cookie synchronization.
type Manager struct {
	dataDir string

	mu     sync.Mutex
	active *activeSession
}

func NewManager(dataDir string) *Manager {
	return &Manager{dataDir: dataDir}
}

func newLocalHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy: nil,
		},
	}
}

// FindBrowserBinary locates an installed Chrome or Edge executable on the host.
func FindBrowserBinary() (string, error) {
	candidates := make([]string, 0, 8)
	for _, envName := range []string{"PROGRAMFILES", "PROGRAMFILES(X86)", "LOCALAPPDATA"} {
		root := strings.TrimSpace(os.Getenv(envName))
		if root == "" {
			continue
		}
		candidates = append(candidates,
			filepath.Join(root, "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(root, "Microsoft", "Edge", "Application", "msedge.exe"),
		)
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	for _, bin := range []string{"chrome", "msedge", "chromium", "google-chrome", "microsoft-edge"} {
		if p, err := exec.LookPath(bin); err == nil && p != "" {
			return p, nil
		}
	}
	return "", errors.New("未在本机找到 Chrome 或 Edge 浏览器")
}

func reserveLoopbackPort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("分配调试端口失败: %w", err)
	}
	defer ln.Close()
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		return 0, errors.New("无法解析分配的本地端口")
	}
	return addr.Port, nil
}

// Start launches a visible Chrome/Edge window pointed at targetURL with a dedicated profile directory.
func (m *Manager) Start(siteName, targetURL, proxyURL string) (*SessionInfo, error) {
	_ = m.Cancel()

	browserPath, err := FindBrowserBinary()
	if err != nil {
		return nil, err
	}
	port, err := reserveLoopbackPort()
	if err != nil {
		return nil, err
	}
	profileDir := filepath.Join(m.dataDir, "browser-profile")
	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建浏览器配置目录失败: %w", err)
	}

	args := []string{
		fmt.Sprintf("--remote-debugging-port=%d", port),
		"--user-data-dir=" + profileDir,
		"--no-first-run",
		"--no-default-browser-check",
		"--new-window",
	}
	if trimmedProxy := strings.TrimSpace(proxyURL); trimmedProxy != "" {
		args = append(args, "--proxy-server="+trimmedProxy)
	}
	args = append(args, targetURL)

	cmd := exec.Command(browserPath, args...)
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("启动浏览器失败: %w", err)
	}

	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	if err := waitForCDPEndpoint(baseURL, 10*time.Second); err != nil {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		return nil, err
	}

	m.mu.Lock()
	m.active = &activeSession{
		cmd:         cmd,
		port:        port,
		siteName:    siteName,
		targetURL:   targetURL,
		browserPath: browserPath,
	}
	m.mu.Unlock()

	return &SessionInfo{
		Site:    siteName,
		URL:     targetURL,
		Browser: filepath.Base(browserPath),
	}, nil
}

// SyncAndClose reads matching cookies (including HttpOnly) and User-Agent from the active browser via CDP and closes it.
func (m *Manager) SyncAndClose(ctx context.Context) (*SessionResult, error) {
	m.mu.Lock()
	sess := m.active
	m.active = nil
	m.mu.Unlock()
	if sess == nil {
		return nil, errors.New("当前没有打开的会话同步窗口")
	}

	baseURL := fmt.Sprintf("http://127.0.0.1:%d", sess.port)
	res, err := fetchSessionFromCDP(ctx, baseURL, sess.targetURL, true)
	terminateProcess(sess.cmd, 1500*time.Millisecond)
	if err != nil {
		return nil, err
	}
	res.Site = sess.siteName
	res.URL = sess.targetURL
	return res, nil
}

// Cancel closes any active session sync browser window without returning cookies.
func (m *Manager) Cancel() error {
	m.mu.Lock()
	sess := m.active
	m.active = nil
	m.mu.Unlock()
	if sess == nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	closeBrowserViaCDP(ctx, fmt.Sprintf("http://127.0.0.1:%d", sess.port))
	terminateProcess(sess.cmd, 1000*time.Millisecond)
	return nil
}

func terminateProcess(cmd *exec.Cmd, wait time.Duration) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	done := make(chan struct{})
	go func() {
		_, _ = cmd.Process.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(wait):
		_ = cmd.Process.Kill()
		<-done
	}
}

type cdpVersion struct {
	UserAgent            string `json:"User-Agent"`
	WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
}

type cdpCookie struct {
	Name    string  `json:"name"`
	Value   string  `json:"value"`
	Domain  string  `json:"domain"`
	Expires float64 `json:"expires"`
}

type cdpMessage struct {
	ID     int             `json:"id"`
	Method string          `json:"method,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type cdpGetCookiesResult struct {
	Cookies []cdpCookie `json:"cookies"`
}

func fetchCDPVersion(ctx context.Context, baseURL string) (*cdpVersion, error) {
	client := newLocalHTTPClient(3 * time.Second)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/json/version", nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("CDP /json/version HTTP %d", resp.StatusCode)
	}
	var ver cdpVersion
	if err := json.NewDecoder(resp.Body).Decode(&ver); err != nil {
		return nil, err
	}
	if strings.TrimSpace(ver.WebSocketDebuggerURL) == "" {
		return nil, errors.New("CDP 响应缺少 webSocketDebuggerUrl")
	}
	return &ver, nil
}

func waitForCDPEndpoint(baseURL string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		_, err := fetchCDPVersion(ctx, baseURL)
		cancel()
		if err == nil {
			return nil
		}
		lastErr = err
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("等待浏览器调试端口就绪超时: %w", lastErr)
}

func closeBrowserViaCDP(ctx context.Context, baseURL string) {
	ver, err := fetchCDPVersion(ctx, baseURL)
	if err != nil {
		return
	}
	conn, _, err := websocket.Dial(ctx, ver.WebSocketDebuggerURL, &websocket.DialOptions{
		HTTPClient: newLocalHTTPClient(3 * time.Second),
	})
	if err != nil {
		return
	}
	defer conn.Close(websocket.StatusNormalClosure, "")
	_ = conn.Write(ctx, websocket.MessageText, []byte(`{"id":1,"method":"Browser.close","params":{}}`))
}

func fetchSessionFromCDP(ctx context.Context, baseURL, targetURL string, closeAfter bool) (*SessionResult, error) {
	ver, err := fetchCDPVersion(ctx, baseURL)
	if err != nil {
		return nil, fmt.Errorf("连接浏览器调试接口失败: %w", err)
	}

	conn, _, err := websocket.Dial(ctx, ver.WebSocketDebuggerURL, &websocket.DialOptions{
		HTTPClient: newLocalHTTPClient(5 * time.Second),
	})
	if err != nil {
		return nil, fmt.Errorf("建立 CDP WebSocket 失败: %w", err)
	}
	defer conn.Close(websocket.StatusNormalClosure, "")
	conn.SetReadLimit(16 * 1024 * 1024)

	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"id":1,"method":"Storage.getCookies","params":{}}`)); err != nil {
		return nil, fmt.Errorf("发送 Storage.getCookies 失败: %w", err)
	}

	var rawResult json.RawMessage
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return nil, fmt.Errorf("读取 CDP 响应失败: %w", err)
		}
		var msg cdpMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			continue
		}
		if msg.ID != 1 {
			continue
		}
		if msg.Error != nil {
			return nil, fmt.Errorf("CDP 错误 (%d): %s", msg.Error.Code, msg.Error.Message)
		}
		rawResult = msg.Result
		break
	}

	var parsed cdpGetCookiesResult
	if err := json.Unmarshal(rawResult, &parsed); err != nil {
		return nil, fmt.Errorf("解析 Cookie 列表失败: %w", err)
	}

	cookieStr, count := formatMatchingCookies(parsed.Cookies, targetURL, time.Now())

	if closeAfter {
		_ = conn.Write(ctx, websocket.MessageText, []byte(`{"id":2,"method":"Browser.close","params":{}}`))
	}

	return &SessionResult{
		UserAgent:   strings.TrimSpace(ver.UserAgent),
		Cookie:      cookieStr,
		CookieCount: count,
	}, nil
}

func domainMatches(cookieDomain, host string) bool {
	d := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(cookieDomain)), ".")
	if d == "" || host == "" {
		return false
	}
	return host == d || strings.HasSuffix(host, "."+d)
}

func formatMatchingCookies(cookies []cdpCookie, targetURL string, now time.Time) (string, int) {
	u, err := url.Parse(targetURL)
	if err != nil {
		return "", 0
	}
	host := strings.ToLower(u.Hostname())
	nowUnix := float64(now.Unix())

	byName := make(map[string]string)
	for _, c := range cookies {
		name := strings.TrimSpace(c.Name)
		if name == "" {
			continue
		}
		if c.Expires > 0 && c.Expires < nowUnix {
			continue
		}
		if !domainMatches(c.Domain, host) {
			continue
		}
		byName[name] = c.Value
	}
	if len(byName) == 0 {
		return "", 0
	}
	names := make([]string, 0, len(byName))
	for k := range byName {
		names = append(names, k)
	}
	sort.Strings(names)

	parts := make([]string, 0, len(names))
	for _, name := range names {
		parts = append(parts, name+"="+byName[name])
	}
	return strings.Join(parts, "; "), len(parts)
}

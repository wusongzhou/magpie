package app

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"

	"magpie/internal/core/acp"
	"magpie/internal/core/applog"
	"magpie/internal/core/config"
	"magpie/internal/core/mcpserver"
)

type ACPPreset struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Command      string   `json:"command"`
	Args         []string `json:"args"`
	Installed    bool     `json:"installed"`
	ResolvedPath string   `json:"resolvedPath"`
}

type ACPStatus struct {
	Connected bool   `json:"connected"`
	Busy      bool   `json:"busy"`
	Preset    string `json:"preset"`
	Command   string `json:"command"`
	SessionID string `json:"sessionId"`
	MCPURL    string `json:"mcpUrl"`
	LastError string `json:"lastError"`
}

type AcpService struct {
	getConfig func() config.Config
	mcpSrv    *mcpserver.Server
	dataDir   string
	emit      func(event acp.Event)

	mu        sync.Mutex
	client    *acp.Client
	busy      bool
	lastError string
}

func NewAcpService(getConfig func() config.Config, mcpSrv *mcpserver.Server, dataDir string) *AcpService {
	return &AcpService{
		getConfig: getConfig,
		mcpSrv:    mcpSrv,
		dataDir:   dataDir,
	}
}

// SetAcpServiceEmitter sets the Wails event callback without exporting a func parameter on the service.
func SetAcpServiceEmitter(s *AcpService, fn func(event acp.Event)) {
	if s != nil {
		s.emit = fn
	}
}

func (s *AcpService) ListPresets() []ACPPreset {
	defs := []ACPPreset{
		{ID: "codebuddy", Name: "CodeBuddy", Command: "codebuddy", Args: []string{"--acp"}},
		{ID: "codex", Name: "Codex", Command: "npx", Args: []string{"-y", "@zed-industries/codex-acp"}},
		{ID: "gemini", Name: "Gemini CLI", Command: "gemini", Args: []string{"--acp"}},
		{ID: "custom", Name: "自定义", Command: "", Args: []string{}},
	}
	for i := range defs {
		if defs[i].Command != "" {
			if p, err := exec.LookPath(defs[i].Command); err == nil {
				defs[i].Installed = true
				defs[i].ResolvedPath = p
			}
		}
	}
	return defs
}

func (s *AcpService) GetStatus() ACPStatus {
	cfg := s.getConfig()
	s.mu.Lock()
	defer s.mu.Unlock()
	st := ACPStatus{
		Connected: s.client != nil,
		Busy:      s.busy,
		Preset:    cfg.ACP.Preset,
		Command:   cfg.ACP.Command,
		LastError: s.lastError,
	}
	if s.client != nil {
		st.SessionID = s.client.SessionID()
	}
	if s.mcpSrv != nil {
		st.MCPURL = s.mcpSrv.URL()
	}
	return st
}

func (s *AcpService) Connect() (ACPStatus, error) {
	cfg := s.getConfig()
	cmd := strings.TrimSpace(cfg.ACP.Command)
	if cmd == "" {
		return s.GetStatus(), fmt.Errorf("请先在设置中配置 ACP 命令")
	}

	var mcpSpecs []acp.MCPServerSpec
	if s.mcpSrv != nil {
		mcpURL, token, err := s.mcpSrv.Start()
		if err != nil {
			return s.GetStatus(), fmt.Errorf("启动内置 MCP 服务失败: %w", err)
		}
		mcpSpecs = append(mcpSpecs, acp.MCPServerSpec{
			Type: "http",
			Name: "magpie",
			URL:  mcpURL,
			Headers: []acp.MCPHeaderSpec{
				{Name: "Authorization", Value: "Bearer " + token},
			},
		})
	}

	// Close any existing session cleanly before starting a new one.
	_ = s.Disconnect()

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	client, err := acp.StartSubprocess(ctx, acp.LaunchOptions{
		Command:    cmd,
		Args:       cfg.ACP.Args,
		Cwd:        s.dataDir,
		Env:        cfg.ACP.Env,
		MCPServers: mcpSpecs,
	}, func(ev acp.Event) {
		if ev.Kind == "disconnected" {
			s.mu.Lock()
			s.client = nil
			s.busy = false
			s.mu.Unlock()
		}
		if s.emit != nil {
			s.emit(ev)
		}
	})
	if err != nil {
		s.mu.Lock()
		s.lastError = err.Error()
		s.mu.Unlock()
		applog.Error("acp", "连接 %s 失败: %v", cmd, err)
		return s.GetStatus(), err
	}

	s.mu.Lock()
	s.client = client
	s.busy = false
	s.lastError = ""
	s.mu.Unlock()

	applog.Info("acp", "已连接 %s (session=%s)", cmd, client.SessionID())
	return s.GetStatus(), nil
}

func (s *AcpService) Disconnect() error {
	s.mu.Lock()
	c := s.client
	s.client = nil
	s.busy = false
	s.mu.Unlock()
	if c != nil {
		return c.Close()
	}
	return nil
}

func (s *AcpService) SendPrompt(text string) error {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return fmt.Errorf("消息内容不能为空")
	}

	s.mu.Lock()
	c := s.client
	if s.busy {
		s.mu.Unlock()
		return fmt.Errorf("当前有正在进行的对话，请稍候或先中断")
	}
	s.mu.Unlock()

	if c == nil {
		if _, err := s.Connect(); err != nil {
			return err
		}
		s.mu.Lock()
		c = s.client
		s.mu.Unlock()
		if c == nil {
			return fmt.Errorf("ACP 未连接")
		}
	}

	s.mu.Lock()
	s.busy = true
	s.mu.Unlock()

	go func() {
		defer func() {
			s.mu.Lock()
			s.busy = false
			s.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		if err := c.Prompt(ctx, trimmed); err != nil {
			s.mu.Lock()
			s.lastError = err.Error()
			s.mu.Unlock()
			if s.emit != nil {
				s.emit(acp.Event{
					Kind:      "error",
					SessionID: c.SessionID(),
					Text:      err.Error(),
				})
			}
		}
	}()

	return nil
}

func (s *AcpService) CancelPrompt() error {
	s.mu.Lock()
	c := s.client
	s.mu.Unlock()
	if c == nil {
		return nil
	}
	return c.Cancel()
}

func (s *AcpService) RespondPermission(requestID string, optionID string, cancelled bool) error {
	s.mu.Lock()
	c := s.client
	s.mu.Unlock()
	if c == nil {
		return fmt.Errorf("ACP 未连接")
	}
	return c.RespondPermission(requestID, optionID, cancelled)
}

func (s *AcpService) Shutdown() {
	_ = s.Disconnect()
	if s.mcpSrv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = s.mcpSrv.Stop(ctx)
	}
}

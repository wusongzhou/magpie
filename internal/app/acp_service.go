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
	Model     string `json:"model"`
	SessionID string `json:"sessionId"`
	MCPURL    string `json:"mcpUrl"`
	LastError string `json:"lastError"`
}

type ACPConfigOptionValue struct {
	Value       string `json:"value"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

type ACPConfigOption struct {
	ID           string                 `json:"id"`
	Name         string                 `json:"name"`
	Description  string                 `json:"description,omitempty"`
	Category     string                 `json:"category,omitempty"`
	Type         string                 `json:"type,omitempty"`
	CurrentValue string                 `json:"currentValue"`
	Options      []ACPConfigOptionValue `json:"options"`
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
		st.Model = currentModelLabel(s.client.ConfigOptions())
	}
	if s.mcpSrv != nil {
		st.MCPURL = s.mcpSrv.URL()
	}
	return st
}

// currentModelLabel returns the display value of the session's current model, if exposed.
func currentModelLabel(opts []acp.ConfigOption) string {
	for _, o := range opts {
		if !isModelOption(o) {
			continue
		}
		if v := o.CurrentValueString(); v != "" {
			for _, val := range o.Options {
				if val.Value == v {
					return val.Name
				}
			}
			return v
		}
	}
	return ""
}

func isModelOption(o acp.ConfigOption) bool {
	return strings.EqualFold(o.Category, "model") || strings.EqualFold(o.OptionID(), "model")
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
		Env:        buildLaunchEnv(cfg),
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

	s.applyDefaultModel(client, cfg)
	applog.Info("acp", "已连接 %s (session=%s)", cmd, client.SessionID())
	return s.GetStatus(), nil
}

// buildLaunchEnv copies configured ACP env vars and inherits Network.ProxyURL
// as HTTP_PROXY/HTTPS_PROXY when not already explicitly set.
func buildLaunchEnv(cfg config.Config) map[string]string {
	env := make(map[string]string, len(cfg.ACP.Env)+2)
	hasHTTP := false
	hasHTTPS := false
	for k, v := range cfg.ACP.Env {
		env[k] = v
		if strings.EqualFold(k, "HTTP_PROXY") {
			hasHTTP = true
		}
		if strings.EqualFold(k, "HTTPS_PROXY") {
			hasHTTPS = true
		}
	}
	if proxy := strings.TrimSpace(cfg.Network.ProxyURL); proxy != "" {
		if !hasHTTP {
			env["HTTP_PROXY"] = proxy
		}
		if !hasHTTPS {
			env["HTTPS_PROXY"] = proxy
		}
	}
	return env
}

// applyDefaultModel selects the configured default model on a fresh ACP session
// when the agent exposes a model config option (ACP session config options).
func (s *AcpService) applyDefaultModel(client *acp.Client, cfg config.Config) {
	model := strings.TrimSpace(cfg.ACP.Model)
	if model == "" || client == nil {
		return
	}
	optionID := ""
	for _, o := range client.ConfigOptions() {
		if isModelOption(o) {
			optionID = o.OptionID()
			break
		}
	}
	if optionID == "" {
		applog.Warn("acp", "代理未提供模型配置项，跳过默认模型 %s", model)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := client.SetConfigOption(ctx, optionID, model); err != nil {
		applog.Warn("acp", "设置默认模型 %s 失败: %v", model, err)
		return
	}
	applog.Info("acp", "已选择默认模型 %s", model)
}

// ListConfigOptions returns the ACP session's selectable config options (models, modes, ...).
func (s *AcpService) ListConfigOptions() ([]ACPConfigOption, error) {
	s.mu.Lock()
	c := s.client
	s.mu.Unlock()
	if c == nil {
		return nil, fmt.Errorf("ACP 未连接")
	}
	return toACPConfigOptions(c.ConfigOptions()), nil
}

// SetConfigOption selects a value for an ACP session config option and returns the refreshed state.
func (s *AcpService) SetConfigOption(configID string, value string) ([]ACPConfigOption, error) {
	s.mu.Lock()
	c := s.client
	s.mu.Unlock()
	if c == nil {
		return nil, fmt.Errorf("ACP 未连接")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := c.SetConfigOption(ctx, strings.TrimSpace(configID), strings.TrimSpace(value)); err != nil {
		return nil, err
	}
	applog.Info("acp", "已切换会话配置 %s = %s", configID, value)
	return toACPConfigOptions(c.ConfigOptions()), nil
}

func toACPConfigOptions(opts []acp.ConfigOption) []ACPConfigOption {
	out := make([]ACPConfigOption, 0, len(opts))
	for _, o := range opts {
		if o.Type != "" && o.Type != "select" {
			continue
		}
		item := ACPConfigOption{
			ID:           o.OptionID(),
			Name:         o.Name,
			Description:  o.Description,
			Category:     o.Category,
			Type:         o.Type,
			CurrentValue: o.CurrentValueString(),
			Options:      make([]ACPConfigOptionValue, 0, len(o.Options)),
		}
		for _, v := range o.Options {
			item.Options = append(item.Options, ACPConfigOptionValue{
				Value:       v.Value,
				Name:        v.Name,
				Description: v.Description,
			})
		}
		out = append(out, item)
	}
	return out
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

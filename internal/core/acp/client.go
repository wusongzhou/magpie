package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
)

// PermissionOption represents one selectable choice in an ACP session/request_permission call.
type PermissionOption struct {
	OptionID string `json:"optionId"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
}

// Event is emitted by Client to stream agent output, tool updates, permission requests, and lifecycle changes.
type Event struct {
	Kind       string             `json:"kind"` // "chunk" | "thought" | "tool_call" | "permission_request" | "prompt_done" | "error" | "disconnected"
	SessionID  string             `json:"sessionId,omitempty"`
	Text       string             `json:"text,omitempty"`
	ToolCallID string             `json:"toolCallId,omitempty"`
	ToolTitle  string             `json:"toolTitle,omitempty"`
	ToolStatus string             `json:"toolStatus,omitempty"`
	RequestID  string             `json:"requestId,omitempty"`
	Options    []PermissionOption `json:"options,omitempty"`
}

// MCPServerSpec is passed in session/new mcpServers so the ACP agent can invoke Magpie tools.
type MCPServerSpec struct {
	Type    string          `json:"type"`
	Name    string          `json:"name"`
	URL     string          `json:"url"`
	Headers []MCPHeaderSpec `json:"headers,omitempty"`
}

type MCPHeaderSpec struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// ConfigOptionValue is one selectable value of a session config option.
type ConfigOptionValue struct {
	Value       string `json:"value"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// ConfigOption mirrors an ACP session config option (model, mode, etc.).
// Both ACP v1 (`id`) and v2 (`configId`) field spellings are accepted.
type ConfigOption struct {
	ID           string              `json:"id"`
	ConfigID     string              `json:"configId,omitempty"`
	Name         string              `json:"name"`
	Description  string              `json:"description,omitempty"`
	Category     string              `json:"category,omitempty"`
	Type         string              `json:"type,omitempty"`
	CurrentValue json.RawMessage     `json:"currentValue,omitempty"`
	Options      []ConfigOptionValue `json:"options,omitempty"`
}

// OptionID returns the identifier used with session/set_config_option.
func (o ConfigOption) OptionID() string {
	if o.ConfigID != "" {
		return o.ConfigID
	}
	return o.ID
}

// CurrentValueString renders the current value as a plain string (select options).
func (o ConfigOption) CurrentValueString() string {
	s := strings.TrimSpace(string(o.CurrentValue))
	return strings.Trim(s, `"`)
}

// LaunchOptions configures how an ACP subprocess is spawned.
type LaunchOptions struct {
	Command    string
	Args       []string
	Cwd        string
	Env        map[string]string
	MCPServers []MCPServerSpec
}

type rpcEnvelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcErr         `json:"error,omitempty"`
}

type rpcErr struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type permissionReply struct {
	OptionID  string
	Cancelled bool
}

// Client manages a single ACP stdio JSON-RPC 2.0 session.
type Client struct {
	stdin   io.WriteCloser
	stdout  io.ReadCloser
	cmd     *exec.Cmd
	onEvent func(Event)

	writeMu sync.Mutex
	nextID  atomic.Int64

	pendingMu sync.Mutex
	pending   map[string]chan rpcEnvelope

	permMu sync.Mutex
	perms  map[string]chan permissionReply

	optsMu        sync.Mutex
	configOptions []ConfigOption

	sessionID string
	closed    atomic.Bool
	doneCh    chan struct{}
}

// StartSubprocess spawns an ACP agent binary over stdio and performs initialize + session/new.
func StartSubprocess(ctx context.Context, opts LaunchOptions, onEvent func(Event)) (*Client, error) {
	if strings.TrimSpace(opts.Command) == "" {
		return nil, errors.New("ACP 命令不能为空")
	}
	cmd := exec.Command(opts.Command, opts.Args...)
	if opts.Cwd != "" {
		cmd.Dir = opts.Cwd
	}
	configureCmd(cmd)

	env := os.Environ()
	for k, v := range opts.Env {
		if strings.TrimSpace(k) != "" {
			env = append(env, k+"="+v)
		}
	}
	cmd.Env = env

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("acp stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("acp stdout pipe: %w", err)
	}
	cmd.Stderr = io.Discard

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("启动 ACP 进程 (%s) 失败: %w", opts.Command, err)
	}

	c := newClientWithStreams(stdin, stdout, cmd, onEvent)
	if err := c.handshake(ctx, opts.Cwd, opts.MCPServers); err != nil {
		_ = c.Close()
		return nil, err
	}
	return c, nil
}

// newClientWithStreams constructs a Client over arbitrary streams (used by both StartSubprocess and offline tests).
func newClientWithStreams(stdin io.WriteCloser, stdout io.ReadCloser, cmd *exec.Cmd, onEvent func(Event)) *Client {
	c := &Client{
		stdin:   stdin,
		stdout:  stdout,
		cmd:     cmd,
		onEvent: onEvent,
		pending: make(map[string]chan rpcEnvelope),
		perms:   make(map[string]chan permissionReply),
		doneCh:  make(chan struct{}),
	}
	go c.readLoop()
	return c
}

func (c *Client) SessionID() string {
	return c.sessionID
}

func (c *Client) emit(ev Event) {
	if c.onEvent != nil {
		c.onEvent(ev)
	}
}

func (c *Client) handshake(ctx context.Context, cwd string, mcpServers []MCPServerSpec) error {
	initParams := map[string]any{
		"protocolVersion": 1,
		"clientCapabilities": map[string]any{
			"fs": map[string]any{
				"readTextFile":  false,
				"writeTextFile": false,
			},
			"terminal": false,
		},
		"clientInfo": map[string]any{
			"name":    "Magpie",
			"version": "0.1.0",
		},
	}
	if _, err := c.call(ctx, "initialize", initParams); err != nil {
		return fmt.Errorf("ACP initialize 失败: %w", err)
	}

	if mcpServers == nil {
		mcpServers = []MCPServerSpec{}
	}
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	sessRes, err := c.call(ctx, "session/new", map[string]any{
		"cwd":        cwd,
		"mcpServers": mcpServers,
	})
	if err != nil {
		return fmt.Errorf("ACP session/new 失败: %w", err)
	}
	var parsed struct {
		SessionID     string          `json:"sessionId"`
		ConfigOptions json.RawMessage `json:"configOptions"`
	}
	if err := json.Unmarshal(sessRes, &parsed); err != nil || strings.TrimSpace(parsed.SessionID) == "" {
		return fmt.Errorf("ACP session/new 未返回有效 sessionId")
	}
	c.sessionID = parsed.SessionID
	c.storeConfigOptions(parseConfigOptions(parsed.ConfigOptions))
	return nil
}

// parseConfigOptions decodes the configOptions payload returned by ACP agents
// (v1 uses `id`, v2 uses `configId`).
func parseConfigOptions(raw json.RawMessage) []ConfigOption {
	if len(raw) == 0 {
		return nil
	}
	var opts []ConfigOption
	if err := json.Unmarshal(raw, &opts); err != nil {
		return nil
	}
	return opts
}

func (c *Client) storeConfigOptions(opts []ConfigOption) {
	c.optsMu.Lock()
	c.configOptions = opts
	c.optsMu.Unlock()
}

// ConfigOptions returns the latest known session config options (models, modes, ...).
func (c *Client) ConfigOptions() []ConfigOption {
	c.optsMu.Lock()
	defer c.optsMu.Unlock()
	out := make([]ConfigOption, len(c.configOptions))
	copy(out, c.configOptions)
	return out
}

// SetConfigOption sets a session config option (e.g. the model) and refreshes
// the local state from the agent's full configOptions response.
func (c *Client) SetConfigOption(ctx context.Context, configID string, value any) error {
	if c.closed.Load() {
		return errors.New("ACP 会话已断开")
	}
	if c.sessionID == "" {
		return errors.New("ACP 会话未初始化")
	}
	res, err := c.call(ctx, "session/set_config_option", map[string]any{
		"sessionId": c.sessionID,
		"configId":  configID,
		"value":     value,
	})
	if err != nil {
		return err
	}
	var parsed struct {
		ConfigOptions json.RawMessage `json:"configOptions"`
	}
	if json.Unmarshal(res, &parsed) == nil {
		if opts := parseConfigOptions(parsed.ConfigOptions); len(opts) > 0 {
			c.storeConfigOptions(opts)
		}
	}
	return nil
}

// Prompt sends a user text prompt to the active ACP session and blocks until the turn finishes.
func (c *Client) Prompt(ctx context.Context, text string) error {
	if c.closed.Load() {
		return errors.New("ACP 会话已断开")
	}
	if c.sessionID == "" {
		return errors.New("ACP 会话未初始化")
	}
	_, err := c.call(ctx, "session/prompt", map[string]any{
		"sessionId": c.sessionID,
		"prompt": []map[string]any{
			{"type": "text", "text": text},
		},
	})
	if err != nil {
		return err
	}
	c.emit(Event{Kind: "prompt_done", SessionID: c.sessionID})
	return nil
}

// Cancel sends a session/cancel notification to abort the current turn.
func (c *Client) Cancel() error {
	if c.closed.Load() || c.sessionID == "" {
		return nil
	}
	return c.sendJSON(map[string]any{
		"jsonrpc": "2.0",
		"method":  "session/cancel",
		"params": map[string]any{
			"sessionId": c.sessionID,
		},
	})
}

// RespondPermission resolves a pending session/request_permission prompt from the agent.
func (c *Client) RespondPermission(requestID, optionID string, cancelled bool) error {
	c.permMu.Lock()
	ch, ok := c.perms[requestID]
	if ok {
		delete(c.perms, requestID)
	}
	c.permMu.Unlock()
	if !ok {
		return fmt.Errorf("未找到待确认的权限请求: %s", requestID)
	}
	ch <- permissionReply{OptionID: optionID, Cancelled: cancelled}
	return nil
}

// Close terminates the ACP subprocess and unblocks all pending calls.
func (c *Client) Close() error {
	if !c.closed.CompareAndSwap(false, true) {
		return nil
	}
	_ = c.stdin.Close()
	if c.cmd != nil && c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
		_, _ = c.cmd.Process.Wait()
	}
	_ = c.stdout.Close()
	c.failAllPending()
	return nil
}

func (c *Client) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	id := c.nextID.Add(1)
	idKey := fmt.Sprintf("%d", id)
	ch := make(chan rpcEnvelope, 1)

	c.pendingMu.Lock()
	if c.closed.Load() {
		c.pendingMu.Unlock()
		return nil, errors.New("ACP 客户端已关闭")
	}
	c.pending[idKey] = ch
	c.pendingMu.Unlock()

	defer func() {
		c.pendingMu.Lock()
		delete(c.pending, idKey)
		c.pendingMu.Unlock()
	}()

	if err := c.sendJSON(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	}); err != nil {
		return nil, err
	}

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.doneCh:
		return nil, errors.New("ACP 进程已退出")
	case resp := <-ch:
		if resp.Error != nil {
			return nil, fmt.Errorf("ACP 错误 (%d): %s", resp.Error.Code, resp.Error.Message)
		}
		return resp.Result, nil
	}
}

func (c *Client) sendJSON(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_, err = c.stdin.Write(b)
	return err
}

func (c *Client) readLoop() {
	defer func() {
		close(c.doneCh)
		c.failAllPending()
		if !c.closed.Load() {
			c.closed.Store(true)
			c.emit(Event{Kind: "disconnected", SessionID: c.sessionID})
		}
	}()

	scanner := bufio.NewScanner(c.stdout)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || !strings.HasPrefix(line, "{") {
			continue
		}
		var env rpcEnvelope
		if err := json.Unmarshal([]byte(line), &env); err != nil {
			continue
		}

		// Response to a client request (no Method, has ID)
		if env.Method == "" && len(env.ID) > 0 {
			idKey := normalizeIDKey(env.ID)
			c.pendingMu.Lock()
			ch, ok := c.pending[idKey]
			c.pendingMu.Unlock()
			if ok {
				ch <- env
			}
			continue
		}

		// Server notification (has Method, no ID)
		if env.Method != "" && len(env.ID) == 0 {
			c.handleNotification(env.Method, env.Params)
			continue
		}

		// Server-initiated request (has Method and ID)
		if env.Method != "" && len(env.ID) > 0 {
			go c.handleServerRequest(env.ID, env.Method, env.Params)
		}
	}
}

func (c *Client) handleNotification(method string, params json.RawMessage) {
	if method != "session/update" {
		return
	}
	var p struct {
		SessionID string `json:"sessionId"`
		Update    struct {
			SessionUpdate string `json:"sessionUpdate"`
			Content       *struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
			ToolCallID    string          `json:"toolCallId"`
			Title         string          `json:"title"`
			Status        string          `json:"status"`
			ConfigOptions json.RawMessage `json:"configOptions"`
		} `json:"update"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return
	}
	sid := p.SessionID
	if sid == "" {
		sid = c.sessionID
	}
	switch p.Update.SessionUpdate {
	case "agent_message_chunk":
		if p.Update.Content != nil && p.Update.Content.Text != "" {
			c.emit(Event{Kind: "chunk", SessionID: sid, Text: p.Update.Content.Text})
		}
	case "agent_thought_chunk":
		if p.Update.Content != nil && p.Update.Content.Text != "" {
			c.emit(Event{Kind: "thought", SessionID: sid, Text: p.Update.Content.Text})
		}
	case "tool_call", "tool_call_update":
		c.emit(Event{
			Kind:       "tool_call",
			SessionID:  sid,
			ToolCallID: p.Update.ToolCallID,
			ToolTitle:  p.Update.Title,
			ToolStatus: p.Update.Status,
		})
	case "config_option_update":
		if opts := parseConfigOptions(p.Update.ConfigOptions); len(opts) > 0 {
			c.storeConfigOptions(opts)
		}
	}
}

func (c *Client) handleServerRequest(rawID json.RawMessage, method string, params json.RawMessage) {
	if method != "session/request_permission" {
		_ = c.sendJSON(map[string]any{
			"jsonrpc": "2.0",
			"id":      json.RawMessage(rawID),
			"error": map[string]any{
				"code":    -32601,
				"message": "method not supported by Magpie client: " + method,
			},
		})
		return
	}

	var p struct {
		SessionID string `json:"sessionId"`
		ToolCall  struct {
			ToolCallID string `json:"toolCallId"`
			Title      string `json:"title"`
		} `json:"toolCall"`
		Options []PermissionOption `json:"options"`
	}
	_ = json.Unmarshal(params, &p)

	reqKey := normalizeIDKey(rawID)
	ch := make(chan permissionReply, 1)
	c.permMu.Lock()
	c.perms[reqKey] = ch
	c.permMu.Unlock()

	c.emit(Event{
		Kind:       "permission_request",
		SessionID:  p.SessionID,
		RequestID:  reqKey,
		ToolCallID: p.ToolCall.ToolCallID,
		ToolTitle:  p.ToolCall.Title,
		Options:    p.Options,
	})

	var reply permissionReply
	select {
	case reply = <-ch:
	case <-c.doneCh:
		reply = permissionReply{Cancelled: true}
	}

	var outcome map[string]any
	if reply.Cancelled || reply.OptionID == "" {
		outcome = map[string]any{"outcome": "cancelled"}
	} else {
		outcome = map[string]any{"outcome": "selected", "optionId": reply.OptionID}
	}
	_ = c.sendJSON(map[string]any{
		"jsonrpc": "2.0",
		"id":      json.RawMessage(rawID),
		"result":  map[string]any{"outcome": outcome},
	})
}

func (c *Client) failAllPending() {
	c.permMu.Lock()
	for k, ch := range c.perms {
		select {
		case ch <- permissionReply{Cancelled: true}:
		default:
		}
		delete(c.perms, k)
	}
	c.permMu.Unlock()
}

func normalizeIDKey(raw json.RawMessage) string {
	s := strings.TrimSpace(string(raw))
	return strings.Trim(s, `"`)
}

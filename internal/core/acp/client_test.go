package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"testing"
	"time"
)

func TestACPClientHandshakeStreamAndPermission(t *testing.T) {
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()

	var events []Event
	permReady := make(chan Event, 1)

	client := newClientWithStreams(c2sW, s2cR, nil, func(ev Event) {
		events = append(events, ev)
		if ev.Kind == "permission_request" {
			permReady <- ev
		}
	})
	t.Cleanup(func() { _ = client.Close() })

	// Fake ACP agent server goroutine
	go func() {
		defer s2cW.Close()
		sc := bufio.NewScanner(c2sR)
		write := func(v any) {
			b, _ := json.Marshal(v)
			_, _ = s2cW.Write(append(b, '\n'))
		}
		for sc.Scan() {
			var req rpcEnvelope
			if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
				continue
			}
			switch req.Method {
			case "initialize":
				write(map[string]any{
					"jsonrpc": "2.0",
					"id":      req.ID,
					"result":  map[string]any{"protocolVersion": 1},
				})
			case "session/new":
				write(map[string]any{
					"jsonrpc": "2.0",
					"id":      req.ID,
					"result":  map[string]any{"sessionId": "sess-001"},
				})
			case "session/prompt":
				// 1. Stream a chunk
				write(map[string]any{
					"jsonrpc": "2.0",
					"method":  "session/update",
					"params": map[string]any{
						"sessionId": "sess-001",
						"update": map[string]any{
							"sessionUpdate": "agent_message_chunk",
							"content":       map[string]any{"type": "text", "text": "正在查询片库..."},
						},
					},
				})
				// 2. Request permission
				write(map[string]any{
					"jsonrpc": "2.0",
					"id":      "perm-1",
					"method":  "session/request_permission",
					"params": map[string]any{
						"sessionId": "sess-001",
						"toolCall":  map[string]any{"toolCallId": "tc-1", "title": "enqueue_scrape"},
						"options":   []map[string]any{{"optionId": "allow_once", "name": "允许一次", "kind": "allow_once"}},
					},
				})
				// Wait for permission response on next scan
				if sc.Scan() {
					var permResp rpcEnvelope
					_ = json.Unmarshal(sc.Bytes(), &permResp)
				}
				// 3. Complete prompt
				write(map[string]any{
					"jsonrpc": "2.0",
					"id":      req.ID,
					"result":  map[string]any{"stopReason": "end_turn"},
				})
			}
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := client.handshake(ctx, ".", nil); err != nil {
		t.Fatalf("handshake failed: %v", err)
	}
	if client.SessionID() != "sess-001" {
		t.Fatalf("unexpected sessionId: %s", client.SessionID())
	}

	// Approve permission in background when requested
	go func() {
		ev := <-permReady
		_ = client.RespondPermission(ev.RequestID, "allow_once", false)
	}()

	if err := client.Prompt(ctx, "帮我刮削 SSIS-001"); err != nil {
		t.Fatalf("Prompt failed: %v", err)
	}

	gotChunk, gotPerm, gotDone := false, false, false
	for _, ev := range events {
		switch ev.Kind {
		case "chunk":
			if ev.Text == "正在查询片库..." {
				gotChunk = true
			}
		case "permission_request":
			if ev.ToolTitle == "enqueue_scrape" {
				gotPerm = true
			}
		case "prompt_done":
			gotDone = true
		}
	}
	if !gotChunk || !gotPerm || !gotDone {
		t.Fatalf("missing expected events: chunk=%v perm=%v done=%v (all=%+v)", gotChunk, gotPerm, gotDone, events)
	}
}

func TestACPClientConfigOptions(t *testing.T) {
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()

	client := newClientWithStreams(c2sW, s2cR, nil, nil)
	t.Cleanup(func() { _ = client.Close() })

	go func() {
		defer s2cW.Close()
		sc := bufio.NewScanner(c2sR)
		write := func(v any) {
			b, _ := json.Marshal(v)
			_, _ = s2cW.Write(append(b, '\n'))
		}
		modelOpts := func(current string) []map[string]any {
			return []map[string]any{
				{
					"id":           "model",
					"name":         "Model",
					"category":     "model",
					"type":         "select",
					"currentValue": current,
					"options": []map[string]any{
						{"value": "model-1", "name": "Model 1"},
						{"value": "model-2", "name": "Model 2"},
					},
				},
			}
		}
		for sc.Scan() {
			var req rpcEnvelope
			if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
				continue
			}
			switch req.Method {
			case "initialize":
				write(map[string]any{
					"jsonrpc": "2.0",
					"id":      req.ID,
					"result":  map[string]any{"protocolVersion": 1},
				})
			case "session/new":
				write(map[string]any{
					"jsonrpc": "2.0",
					"id":      req.ID,
					"result": map[string]any{
						"sessionId":     "sess-002",
						"configOptions": modelOpts("model-1"),
					},
				})
			case "session/set_config_option":
				write(map[string]any{
					"jsonrpc": "2.0",
					"id":      req.ID,
					"result":  map[string]any{"configOptions": modelOpts("model-2")},
				})
			}
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := client.handshake(ctx, ".", nil); err != nil {
		t.Fatalf("handshake failed: %v", err)
	}
	opts := client.ConfigOptions()
	if len(opts) != 1 || opts[0].OptionID() != "model" || opts[0].CurrentValueString() != "model-1" || len(opts[0].Options) != 2 {
		t.Fatalf("unexpected config options: %+v", opts)
	}

	if err := client.SetConfigOption(ctx, "model", "model-2"); err != nil {
		t.Fatalf("SetConfigOption failed: %v", err)
	}
	opts = client.ConfigOptions()
	if len(opts) != 1 || opts[0].CurrentValueString() != "model-2" {
		t.Fatalf("unexpected refreshed config options: %+v", opts)
	}
}

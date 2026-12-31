package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"

	"magpie/internal/core/db"
	"magpie/internal/model"
)

func TestMCPServerInitializeListAndCall(t *testing.T) {
	tmpDir := t.TempDir()
	gormDB, err := db.Open(filepath.Join(tmpDir, "mcp.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close(gormDB) })

	gormDB.Create(&model.Metadata{
		Number:      "SSIS-001",
		ContentType: "censored",
		Title:       "MCP Sample",
		Studio:      "S1",
	})

	srv := NewServer(Backend{DB: gormDB})
	url, token, err := srv.Start()
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = srv.Stop(context.Background()) })

	post := func(payload any, auth string) *http.Response {
		b, _ := json.Marshal(payload)
		req, _ := http.NewRequest(http.MethodPost, url, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("http post: %v", err)
		}
		return resp
	}

	// Unauthorized without bearer token
	unauth := post(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize"}, "")
	unauth.Body.Close()
	if unauth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", unauth.StatusCode)
	}

	// Authorized tools/list
	listResp := post(map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"}, "Bearer "+token)
	defer listResp.Body.Close()
	var listEnv struct {
		Result struct {
			Tools []map[string]any `json:"tools"`
		} `json:"result"`
	}
	if err := json.NewDecoder(listResp.Body).Decode(&listEnv); err != nil {
		t.Fatalf("decode tools/list: %v", err)
	}
	if len(listEnv.Result.Tools) < 6 {
		t.Fatalf("expected >= 6 tools, got %d", len(listEnv.Result.Tools))
	}

	// Call search_metadata
	callResp := post(map[string]any{
		"jsonrpc": "2.0",
		"id":      3,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "search_metadata",
			"arguments": map[string]any{"keyword": "SSIS-001"},
		},
	}, "Bearer "+token)
	defer callResp.Body.Close()
	var callEnv struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.NewDecoder(callResp.Body).Decode(&callEnv); err != nil {
		t.Fatalf("decode tools/call: %v", err)
	}
	if callEnv.Result.IsError || len(callEnv.Result.Content) == 0 || !bytes.Contains([]byte(callEnv.Result.Content[0].Text), []byte("MCP Sample")) {
		t.Fatalf("unexpected search_metadata result: %+v", callEnv.Result)
	}
}

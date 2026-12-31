package mcpserver

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	"magpie/internal/core/actor"
	"magpie/internal/model"
)

// Backend supplies the core Magpie operations exposed as MCP tools.
type Backend struct {
	DB            *gorm.DB
	EnqueueScrape func(number string, sites []string, forceRefetch bool) (*model.Task, error)
	EnqueueScan   func(libraryID uint) (*model.Task, error)
	EmitEvent     func(eventName string, payload any)
}

// Server is a lightweight loopback-only MCP Streamable HTTP JSON-RPC 2.0 server.
type Server struct {
	backend Backend
	token   string

	mu       sync.Mutex
	listener net.Listener
	httpSrv  *http.Server
	url      string
}

func NewServer(backend Backend) *Server {
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	return &Server{
		backend: backend,
		token:   hex.EncodeToString(buf),
	}
}

func (s *Server) Start() (string, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.httpSrv != nil && s.url != "" {
		return s.url, s.token, nil
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", "", fmt.Errorf("listen loopback mcp: %w", err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", s.handleMCP)

	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	s.listener = ln
	s.httpSrv = srv
	s.url = fmt.Sprintf("http://%s/mcp", ln.Addr().String())

	go func() {
		_ = srv.Serve(ln)
	}()
	return s.url, s.token, nil
}

func (s *Server) Stop(ctx context.Context) error {
	s.mu.Lock()
	srv := s.httpSrv
	s.httpSrv = nil
	s.listener = nil
	s.url = ""
	s.mu.Unlock()
	if srv != nil {
		return srv.Shutdown(ctx)
	}
	return nil
}

func (s *Server) URL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.url
}

func (s *Server) Token() string {
	return s.token
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      any       `json:"id,omitempty"`
	Result  any       `json:"result,omitempty"`
	Error   *rpcError `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	if s.token != "" {
		auth := strings.TrimSpace(r.Header.Get("Authorization"))
		if auth != "Bearer "+s.token {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req rpcRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeRPC(w, rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: -32700, Message: "invalid json"},
		})
		return
	}

	if strings.HasPrefix(req.Method, "notifications/") {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	switch req.Method {
	case "initialize":
		writeRPC(w, rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities": map[string]any{
					"tools": map[string]any{},
				},
				"serverInfo": map[string]any{
					"name":    "magpie",
					"version": "0.1.0",
				},
			},
		})
	case "ping":
		writeRPC(w, rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{},
		})
	case "tools/list":
		writeRPC(w, rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"tools": s.toolDefinitions(),
			},
		})
	case "tools/call":
		var params struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			writeRPC(w, rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: "invalid tool params"},
			})
			return
		}
		text, isErr := s.callTool(params.Name, params.Arguments)
		writeRPC(w, rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": []map[string]any{
					{"type": "text", "text": text},
				},
				"isError": isErr,
			},
		})
	default:
		writeRPC(w, rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: "method not found: " + req.Method},
		})
	}
}

func writeRPC(w http.ResponseWriter, resp rpcResponse) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) toolDefinitions() []map[string]any {
	return []map[string]any{
		{
			"name":        "get_library_stats",
			"description": "获取 Magpie 片库总览统计（元数据总数、本地视频文件数、未关联文件数、媒体库数、任务数）",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":        "search_metadata",
			"description": "按关键词、内容类型或收藏状态检索 Magpie 片库中的影片元数据",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"keyword":       map[string]any{"type": "string", "description": "番号、片名、片商或演员关键词"},
					"content_type":  map[string]any{"type": "string", "description": "censored / uncensored / fc2 / amateur / chinese / western / hentai"},
					"only_favorite": map[string]any{"type": "boolean"},
					"limit":         map[string]any{"type": "integer", "description": "返回条数上限，默认 20"},
				},
			},
		},
		{
			"name":        "get_metadata",
			"description": "按番号（number）或数字 ID 获取单部影片的完整元数据及关联本地文件",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"number": map[string]any{"type": "string", "description": "影片番号，如 SSIS-001"},
					"id":     map[string]any{"type": "integer", "description": "数据库 ID"},
				},
			},
		},
		{
			"name":        "list_actors",
			"description": "列出片库中的演员列表及作品数量",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"keyword": map[string]any{"type": "string"},
					"limit":   map[string]any{"type": "integer"},
				},
			},
		},
		{
			"name":        "list_tasks",
			"description": "查看最近的刮削、扫描与整理后台任务状态",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"status": map[string]any{"type": "string", "description": "可选：pending / running / succeeded / failed"},
					"limit":  map[string]any{"type": "integer"},
				},
			},
		},
		{
			"name":        "enqueue_scrape",
			"description": "将一个或多个番号加入 Magpie 刮削队列",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"numbers":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "番号列表"},
					"sites":         map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "可选：指定站点名，留空自动按内容类型路由"},
					"force_refetch": map[string]any{"type": "boolean"},
				},
				"required": []string{"numbers"},
			},
		},
		{
			"name":        "update_metadata",
			"description": "更新指定影片的标题、简介、片商、系列、导演、演员或标签（修改字段会自动锁定）",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"number":   map[string]any{"type": "string", "description": "影片番号"},
					"title":    map[string]any{"type": "string"},
					"plot":     map[string]any{"type": "string"},
					"studio":   map[string]any{"type": "string"},
					"series":   map[string]any{"type": "string"},
					"director": map[string]any{"type": "string"},
					"actors":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"tags":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				},
				"required": []string{"number"},
			},
		},
		{
			"name":        "scan_library",
			"description": "触发指定媒体库（或全部媒体库）扫描",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"library_id": map[string]any{"type": "integer", "description": "可选：留空则扫描全部媒体库"},
				},
			},
		},
	}
}

func (s *Server) callTool(name string, args map[string]any) (string, bool) {
	if s.backend.DB == nil {
		return "database not initialized", true
	}
	if args == nil {
		args = map[string]any{}
	}

	switch name {
	case "get_library_stats":
		var metaCnt, fileCnt, unlinkedCnt, libCnt, taskCnt int64
		s.backend.DB.Model(&model.Metadata{}).Count(&metaCnt)
		s.backend.DB.Model(&model.MediaFile{}).Count(&fileCnt)
		s.backend.DB.Model(&model.MediaFile{}).Where("metadata_id IS NULL").Count(&unlinkedCnt)
		s.backend.DB.Model(&model.Library{}).Count(&libCnt)
		s.backend.DB.Model(&model.Task{}).Count(&taskCnt)
		return mustJSON(map[string]any{
			"metadataCount":  metaCnt,
			"mediaFileCount": fileCnt,
			"unlinkedFiles":  unlinkedCnt,
			"libraryCount":   libCnt,
			"taskCount":      taskCnt,
		}), false

	case "search_metadata":
		kw := strArg(args, "keyword")
		ct := strArg(args, "content_type")
		fav := boolArg(args, "only_favorite")
		limit := intArg(args, "limit", 20)
		if limit <= 0 || limit > 100 {
			limit = 20
		}
		q := s.backend.DB.Model(&model.Metadata{})
		if kw != "" {
			like := "%" + kw + "%"
			q = q.Where("number LIKE ? OR title LIKE ? OR studio LIKE ? OR actors LIKE ?", like, like, like, like)
		}
		if ct != "" {
			q = q.Where("content_type = ?", ct)
		}
		if fav {
			q = q.Joins("JOIN metadata_user_tags mut ON mut.metadata_id = metadata.id").
				Joins("JOIN user_tags ut ON ut.id = mut.user_tag_id AND ut.name = ?", "收藏")
		}
		var rows []model.Metadata
		if err := q.Order("id DESC").Limit(limit).Find(&rows).Error; err != nil {
			return err.Error(), true
		}
		out := make([]map[string]any, 0, len(rows))
		for _, r := range rows {
			out = append(out, map[string]any{
				"id":          r.ID,
				"number":      r.Number,
				"contentType": r.ContentType,
				"title":       r.Title,
				"releaseDate": r.ReleaseDate,
				"studio":      r.Studio,
				"actors":      r.Actors,
			})
		}
		return mustJSON(map[string]any{"count": len(out), "items": out}), false

	case "get_metadata":
		if id := intArg(args, "id", 0); id > 0 {
			var row model.Metadata
			if err := s.backend.DB.First(&row, id).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return "未找到该影片", true
				}
				return err.Error(), true
			}
			var files []model.MediaFile
			s.backend.DB.Where("metadata_id = ?", row.ID).Find(&files)
			return mustJSON(map[string]any{"metadata": row, "files": files}), false
		}
		num := strArg(args, "number")
		if num == "" {
			return "请提供 number 或 id", true
		}
		var rows []model.Metadata
		if err := s.backend.DB.Where("number = ? COLLATE NOCASE", num).Order("id ASC").Find(&rows).Error; err != nil {
			return err.Error(), true
		}
		if len(rows) == 0 {
			return "未找到该影片", true
		}
		if len(rows) == 1 {
			var files []model.MediaFile
			s.backend.DB.Where("metadata_id = ?", rows[0].ID).Find(&files)
			return mustJSON(map[string]any{"metadata": rows[0], "files": files}), false
		}
		return mustJSON(map[string]any{
			"multiple": true,
			"count":    len(rows),
			"items":    rows,
		}), false

	case "list_actors":
		kw := strArg(args, "keyword")
		limit := intArg(args, "limit", 30)
		if limit <= 0 || limit > 100 {
			limit = 30
		}
		q := s.backend.DB.Model(&model.Actor{})
		if kw != "" {
			q = q.Where("name LIKE ?", "%"+kw+"%")
		}
		var rows []model.Actor
		if err := q.Order("id DESC").Limit(limit).Find(&rows).Error; err != nil {
			return err.Error(), true
		}
		return mustJSON(map[string]any{"count": len(rows), "actors": rows}), false

	case "list_tasks":
		status := strArg(args, "status")
		limit := intArg(args, "limit", 20)
		if limit <= 0 || limit > 100 {
			limit = 20
		}
		q := s.backend.DB.Model(&model.Task{})
		if status != "" {
			q = q.Where("status = ?", status)
		}
		var rows []model.Task
		if err := q.Order("id DESC").Limit(limit).Find(&rows).Error; err != nil {
			return err.Error(), true
		}
		return mustJSON(map[string]any{"count": len(rows), "tasks": rows}), false

	case "enqueue_scrape":
		if s.backend.EnqueueScrape == nil {
			return "scrape queue unavailable", true
		}
		nums := strSliceArg(args, "numbers")
		if len(nums) == 0 {
			return "numbers 不能为空", true
		}
		sites := strSliceArg(args, "sites")
		force := boolArg(args, "force_refetch")
		var created []uint
		for _, num := range nums {
			t, err := s.backend.EnqueueScrape(num, sites, force)
			if err != nil {
				return fmt.Sprintf("入队 %s 失败: %v", num, err), true
			}
			created = append(created, t.ID)
		}
		return mustJSON(map[string]any{"queued": len(created), "taskIds": created}), false

	case "update_metadata":
		var row model.Metadata
		if id := intArg(args, "id", 0); id > 0 {
			if err := s.backend.DB.First(&row, id).Error; err != nil {
				return fmt.Sprintf("未找到 ID=%d 的影片", id), true
			}
		} else {
			num := strArg(args, "number")
			if num == "" {
				return "id 或 number 不能同时为空", true
			}
			if err := s.backend.DB.Where("number = ? COLLATE NOCASE", num).First(&row).Error; err != nil {
				return fmt.Sprintf("未找到番号 %s", num), true
			}
		}
		locked := map[string]bool{}
		for _, f := range row.LockedFields {
			locked[f] = true
		}
		if v, ok := args["title"].(string); ok {
			row.Title = strings.TrimSpace(v)
			locked["title"] = true
		}
		if v, ok := args["plot"].(string); ok {
			row.Plot = strings.TrimSpace(v)
			locked["plot"] = true
		}
		if v, ok := args["studio"].(string); ok {
			row.Studio = strings.TrimSpace(v)
			locked["studio"] = true
		}
		if v, ok := args["series"].(string); ok {
			row.Series = strings.TrimSpace(v)
			locked["series"] = true
		}
		if v, ok := args["director"].(string); ok {
			row.Director = strings.TrimSpace(v)
			locked["director"] = true
		}
		if _, exists := args["actors"]; exists {
			row.Actors = strSliceArg(args, "actors")
			if synced, syncErr := actor.SyncFromNames(s.backend.DB, row.Actors, row.ActorGenders); syncErr == nil {
				row.Actors = synced
			}
			locked["actors"] = true
		}
		if _, exists := args["tags"]; exists {
			row.Tags = strSliceArg(args, "tags")
			locked["tags"] = true
		}
		row.LockedFields = make([]string, 0, len(locked))
		for k := range locked {
			row.LockedFields = append(row.LockedFields, k)
		}
		if err := s.backend.DB.Save(&row).Error; err != nil {
			return err.Error(), true
		}
		if s.backend.EmitEvent != nil {
			s.backend.EmitEvent("metadata:updated", row.ID)
		}
		return mustJSON(map[string]any{"updated": row.Number, "id": row.ID}), false

	case "scan_library":
		if s.backend.EnqueueScan == nil {
			return "scan queue unavailable", true
		}
		libID := intArg(args, "library_id", 0)
		if libID > 0 {
			t, err := s.backend.EnqueueScan(uint(libID))
			if err != nil {
				return err.Error(), true
			}
			return mustJSON(map[string]any{"queued": 1, "taskIds": []uint{t.ID}}), false
		}
		var libs []model.Library
		s.backend.DB.Find(&libs)
		var ids []uint
		for _, l := range libs {
			if t, err := s.backend.EnqueueScan(l.ID); err == nil {
				ids = append(ids, t.ID)
			}
		}
		return mustJSON(map[string]any{"queued": len(ids), "taskIds": ids}), false

	default:
		return "unknown tool: " + name, true
	}
}

func mustJSON(v any) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}

func strArg(m map[string]any, key string) string {
	v, _ := m[key].(string)
	return strings.TrimSpace(v)
}

func boolArg(m map[string]any, key string) bool {
	v, _ := m[key].(bool)
	return v
}

func intArg(m map[string]any, key string, def int) int {
	switch v := m[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	default:
		return def
	}
}

func strSliceArg(m map[string]any, key string) []string {
	raw, ok := m[key]
	if !ok || raw == nil {
		return nil
	}
	switch arr := raw.(type) {
	case []string:
		return arr
	case []any:
		out := make([]string, 0, len(arr))
		for _, it := range arr {
			if s, ok := it.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out
	}
	return nil
}

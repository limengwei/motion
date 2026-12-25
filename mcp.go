package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

type SearchInput struct {
	Orientation string `json:"orientation,omitempty"`
	Query       string `json:"query,omitempty"`
	Category    string `json:"category,omitempty"`
	Tag         string `json:"tag,omitempty"`
	Transparent *bool  `json:"transparent,omitempty"`
	Favorite    *bool  `json:"favorite,omitempty"`
	// Semantic 为语义检索预留入参：当前退化为与 query 合并的关键词匹配，语义检索待后续接入。
	Semantic string `json:"semantic,omitempty"`
}
type TaskInput struct {
	ID string `json:"id"`
}

type MCPToolInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// MCPTools 通过本机服务读取客户端实际可见的工具，不调用任何工具。
func (s *Studio) MCPTools() ([]MCPToolInfo, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "motion-desktop", Version: "0.1.0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: s.Endpoint}, nil)
	if err != nil {
		return nil, err
	}
	defer session.Close()
	tools := []MCPToolInfo{}
	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			return nil, err
		}
		tools = append(tools, MCPToolInfo{tool.Name, tool.Description})
	}
	return tools, nil
}

func registerTool[I, O any](server *mcp.Server, name, description string, call func(I) (O, error)) {
	mcp.AddTool(server, &mcp.Tool{Name: name, Description: description}, func(ctx context.Context, req *mcp.CallToolRequest, input I) (*mcp.CallToolResult, O, error) {
		out, err := call(input)
		return nil, out, err
	})
}
func (s *Studio) serve(ctx context.Context) error {
	listener, err := net.Listen("tcp4", "127.0.0.1:19428")
	if err != nil {
		return err
	}
	if err := s.recoverQueue(ctx); err != nil {
		listener.Close()
		return err
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "motion", Version: "0.1.0"}, nil)
	registerTool(server, "get_motion_authoring_spec", "获取素材包 v1 的制作要求、JSON Schema 和参考元数据", func(struct{}) (map[string]any, error) { return authoringSpec() })
	registerTool(server, "register_motion", "从本机绝对路径校验并复制新素材包，重复提交相同内容返回原版本", func(p PackInput) (PackReceipt, error) { return s.RegisterPack(p.Directory) })
	registerTool(server, "propose_motion_update", "提交已有素材的更新，等待桌面审批", func(p PackInput) (PackReceipt, error) { return s.importPack(p.Directory, true) })
	registerTool(server, "get_motion_manifest", "读取已入库 v1 素材的元数据及参数定义", func(p TaskInput) (map[string]any, error) { return s.Manifest(p.ID) })
	registerTool(server, "get_motion_presets", "按名称列出模板的内置风格预设和覆盖值", func(p TaskInput) (map[string]map[string]any, error) { return s.Presets(p.ID) })
	registerTool(server, "search_motion", "搜索可用的本地动效及指定画幅已就绪的封面与拼图路径；favorite=true 只返回用户收藏项；semantic 为语义检索预留入参，当前与关键词合并匹配", func(p SearchInput) (map[string][]SearchResult, error) {
		if p.Orientation == "" {
			p.Orientation = "landscape"
		}
		if p.Orientation != "landscape" && p.Orientation != "portrait" {
			return nil, errors.New("未知画幅")
		}
		return map[string][]SearchResult{"items": s.searchMCP(p)}, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "preview_motion", Description: "获取指定动效的 WebP 封面或六帧拼图，可传预设和临时参数。kind 默认 sheet，可选 cover。"}, s.previewMotion)
	registerTool(server, "preview_motion_video", "按需生成 MP4 动态预览并返回任务 ID，供 get_render_task 查询。相同版本、画幅和参数复用缓存文件。", s.SubmitVideoPreview)
	registerTool(server, "get_motion_source", "生成可编辑的源码副本，返回 directory 和持久化的 workspaceId", s.createWorkspace)
	registerTool(server, "render_workspace", "保存当前工作副本的源码快照并提交异步渲染", s.submitWorkspace)
	registerTool(server, "render_motion", "提交异步渲染并立即返回任务 ID", func(o RenderOptions) (Task, error) { return s.submit(o, "mcp") })
	registerTool(server, "get_render_task", "查询状态、成品绝对路径和错误", func(p TaskInput) (Task, error) { return s.Status(p.ID) })
	registerTool(server, "get_render_queue", "查看渲染并发上限、已占用名额和等待任务数", func(struct{}) (QueueOverview, error) { return s.RenderQueue() })
	registerTool(server, "render_batch", "整批校验并异步提交多个渲染任务", func(b BatchInput) (Batch, error) { return s.enqueue(b, true, "mcp") })
	registerTool(server, "get_render_batch", "按输入顺序查询批次内各项状态与成品", func(p TaskInput) (Batch, error) { return s.BatchStatus(p.ID) })
	registerTool(server, "cancel_render_batch", "取消批次内尚未完成的任务", func(p TaskInput) (Batch, error) { return s.CancelBatch(p.ID) })
	registerTool(server, "cancel_render_task", "取消单个未完成的任务", func(p TaskInput) (Task, error) { return s.CancelTask(p.ID) })
	registerTool(server, "retry_render_task", "重新提交已失败的任务", func(p TaskInput) (Task, error) { return s.RetryTask(p.ID) })
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil)
	mux := http.NewServeMux()
	mux.HandleFunc("/stills/", func(w http.ResponseWriter, r *http.Request) {
		if r.Host != listener.Addr().String() {
			http.Error(w, "local only", 403)
			return
		}
		s.serveStill(w, r)
	})
	mux.HandleFunc("/preview/", func(w http.ResponseWriter, r *http.Request) {
		if r.Host != listener.Addr().String() {
			http.Error(w, "local only", 403)
			return
		}
		s.previewPack(w, r)
	})
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "" || r.Host != listener.Addr().String() {
			http.Error(w, "local MCP clients only", http.StatusForbidden)
			return
		}
		handler.ServeHTTP(w, r)
	})
	httpServer := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	s.Endpoint = fmt.Sprintf("http://%s/mcp", listener.Addr())
	go func() { <-ctx.Done(); httpServer.Close() }()
	go httpServer.Serve(listener)
	return nil
}

func (s *Studio) previewMotion(ctx context.Context, req *mcp.CallToolRequest, p PreviewInput) (*mcp.CallToolResult, any, error) {
	if p.Kind == "" {
		p.Kind = "sheet"
	}
	if p.Kind != "cover" && p.Kind != "sheet" {
		return nil, nil, errors.New("kind 应为 cover 或 sheet")
	}
	paths, err := s.ensureStills(ctx, p, p.Kind)
	if err != nil {
		return nil, nil, err
	}
	path := paths.Sheet
	if p.Kind == "cover" {
		path = paths.Cover
	}
	if err := checkWebP(path); err != nil {
		return nil, nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.ImageContent{Data: data, MIMEType: "image/webp"}}}, nil, nil
}

func (s *Studio) serveStill(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/stills/"), "/")
	if len(parts) != 4 || (parts[2] != "portrait" && parts[2] != "landscape") || (parts[3] != "cover.webp" && parts[3] != "sheet.webp") {
		http.NotFound(w, r)
		return
	}
	id, rev := parts[0], parts[1]
	if builtinSlots[id] != "" && rev == "builtin" {
		rev = ""
	} else if p, ok := s.installed(id); !ok || rev != p.state.Active {
		http.NotFound(w, r)
		return
	}
	paths := s.stillPaths(id, rev, parts[2], "default")
	path := paths.Cover
	if parts[3] == "sheet.webp" {
		path = paths.Sheet
	}
	if path == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/webp")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFile(w, r, path)
}

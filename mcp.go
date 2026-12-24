package main

import (
	"context"
	"fmt"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"net"
	"net/http"
	"time"
)

type SearchInput struct {
	Query string `json:"query,omitempty"`
}
type TaskInput struct {
	ID string `json:"id"`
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
	registerTool(server, "search_motion", "搜索可用的本地动效", func(p SearchInput) (map[string][]Template, error) {
		return map[string][]Template{"items": s.Search(p.Query)}, nil
	})
	registerTool(server, "get_motion_source", "生成独立的可编辑源码工作副本", func(p RenderOptions) (map[string]string, error) {
		dir, err := s.ExportSource(p)
		return map[string]string{"directory": dir}, err
	})
	registerTool(server, "render_motion", "提交异步渲染并立即返回任务 ID", func(o RenderOptions) (Task, error) { return s.submit(o, "mcp") })
	registerTool(server, "get_render_task", "查询状态、成品绝对路径和错误", func(p TaskInput) (Task, error) { return s.Status(p.ID) })
	registerTool(server, "render_batch", "整批校验并异步提交多个渲染任务", func(b BatchInput) (Batch, error) { return s.enqueue(b, true, "mcp") })
	registerTool(server, "get_render_batch", "按输入顺序查询批次内各项状态与成品", func(p TaskInput) (Batch, error) { return s.BatchStatus(p.ID) })
	registerTool(server, "cancel_render_batch", "取消批次内尚未完成的任务", func(p TaskInput) (Batch, error) { return s.CancelBatch(p.ID) })
	registerTool(server, "cancel_render_task", "取消单个未完成的任务", func(p TaskInput) (Task, error) { return s.CancelTask(p.ID) })
	registerTool(server, "retry_render_task", "重新提交已失败的任务", func(p TaskInput) (Task, error) { return s.RetryTask(p.ID) })
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil)
	mux := http.NewServeMux()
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

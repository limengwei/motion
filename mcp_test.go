package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPToolsListsAllPagesWithoutCallingTools(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, &mcp.ServerOptions{PageSize: 1})
	for _, name := range []string{"first", "second"} {
		registerTool(server, name, "说明 "+name, func(struct{}) (struct{}, error) {
			t.Error("listing tools must not execute them")
			return struct{}{}, nil
		})
	}
	host := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil))
	defer host.Close()
	s := Studio{Endpoint: host.URL}
	tools, err := s.MCPTools()
	if err != nil {
		t.Fatal(err)
	}
	if len(tools) != 2 || tools[0] != (MCPToolInfo{"first", "说明 first"}) || tools[1] != (MCPToolInfo{"second", "说明 second"}) {
		t.Fatalf("unexpected tools: %+v", tools)
	}
}

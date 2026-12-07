package mcpserver

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kiwifs/kiwifs/internal/bootstrap"
	"github.com/kiwifs/kiwifs/internal/config"
	"github.com/mark3labs/mcp-go/mcp"
)

func TestServedImportToolsStayInsideRoot(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.csv")
	if err := os.WriteFile(outside, []byte("key,value\nAWS_SECRET,hunter2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "inside.csv"), []byte("key,value\na,b\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{
		Search:     config.SearchConfig{Engine: "grep"},
		Versioning: config.VersioningConfig{Strategy: "none"},
	}
	stack, err := bootstrap.Build("default", root, cfg)
	if err != nil {
		t.Fatalf("bootstrap.Build: %v", err)
	}
	defer stack.Close()
	served := NewStackBackend(stack)

	call := func(h func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error), args map[string]any) *mcp.CallToolResult {
		t.Helper()
		res, err := h(context.Background(), callToolReq("tool", args))
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	text := func(r *mcp.CallToolResult) string {
		if len(r.Content) == 0 {
			return ""
		}
		return r.Content[0].(mcp.TextContent).Text
	}

	for _, args := range []map[string]any{
		{"from": "csv", "file": outside, "dry_run": true},
		{"from": "json", "file": "/etc/passwd", "dry_run": true},
		{"from": "sqlite", "db": outside, "query": "SELECT 1", "dry_run": true},
	} {
		res := call(handleImport(served, Options{}), args)
		if !res.IsError || !strings.Contains(text(res), "inside the knowledge base") {
			t.Errorf("served import %v: %s", args, text(res))
		}
	}
	res := call(handleIngest(served), map[string]any{"file": filepath.Join(filepath.Dir(outside), "report.pdf")})
	if !res.IsError || !strings.Contains(text(res), "inside the knowledge base") {
		t.Errorf("served ingest outside root: %s", text(res))
	}

	if res := call(handleImport(served, Options{}), map[string]any{"from": "csv", "file": "inside.csv", "dry_run": true}); res.IsError {
		t.Errorf("served import of a file inside the root failed: %s", text(res))
	}

	local := NewLocalBackend(root)
	defer local.Close()
	if res := call(handleImport(local, Options{}), map[string]any{"from": "csv", "file": outside, "dry_run": true}); res.IsError {
		t.Errorf("stdio MCP must still import local files: %s", text(res))
	}
}

package mcp

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMCPStdioLifecycleAndDryRun(t *testing.T) {
	dir := t.TempDir()
	img := filepath.Join(dir, "01.jpg")
	_ = os.WriteFile(img, []byte("jpg"), 0o644)

	reqs := []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_platforms","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"publish_content","arguments":{"platform":"xiaohongshu,douyin","images":["` + filepath.ToSlash(img) + `"],"title":"MCP测试图文","mode":"draft","dry_run":true}}}`,
	}

	var out bytes.Buffer
	if err := ServeStdio(strings.NewReader(strings.Join(reqs, "\n")+"\n"), &out); err != nil {
		t.Fatalf("ServeStdio failed: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 4 {
		t.Fatalf("expected 4 JSON-RPC responses, got %d:\n%s", len(lines), out.String())
	}

	var last map[string]any
	if err := json.Unmarshal([]byte(lines[3]), &last); err != nil {
		t.Fatalf("unmarshal response 4 failed: %v", err)
	}
	res := last["result"].(map[string]any)
	if res["isError"] != false {
		t.Fatalf("expected dry_run publish_content to succeed, got: %v", res)
	}

	// Also verify wechat + Markdown article dry_run via MCP.
	mdPath := filepath.Join(dir, "wechat-note.md")
	_ = os.WriteFile(mdPath, []byte("---\ntitle: MCP公众号测试\nauthor: 测试作者\n---\n\n正文内容\n"), 0o644)
	wxReq := `{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"publish_content","arguments":{"platform":"wechat","file":"` + filepath.ToSlash(mdPath) + `","mode":"draft","dry_run":true}}}`
	var wxOut bytes.Buffer
	if err := ServeStdio(strings.NewReader(wxReq+"\n"), &wxOut); err != nil {
		t.Fatalf("ServeStdio wechat failed: %v", err)
	}
	var wxResp map[string]any
	if err := json.Unmarshal(wxOut.Bytes(), &wxResp); err != nil {
		t.Fatalf("unmarshal wechat resp failed: %v", err)
	}
	wxRes := wxResp["result"].(map[string]any)
	if wxRes["isError"] != false {
		t.Fatalf("expected wechat dry_run publish_content to succeed, got: %v", wxRes)
	}
}

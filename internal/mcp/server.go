package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"

	"pubcast/internal/app"
)

const ProtocolVersion = "2024-11-05"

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

type toolCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// ServeStdio runs a line-delimited JSON-RPC 2.0 MCP server over r/w.
func ServeStdio(r io.Reader, w io.Writer) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 10*1024*1024)
	enc := json.NewEncoder(w)

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			_ = enc.Encode(rpcResponse{
				JSONRPC: "2.0",
				Error:   &rpcError{Code: -32700, Message: "parse error: " + err.Error()},
			})
			continue
		}
		resp := handle(req)
		if resp == nil {
			continue
		}
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func handle(req rpcRequest) *rpcResponse {
	switch req.Method {
	case "initialize":
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": ProtocolVersion,
				"capabilities": map[string]any{
					"tools": map[string]any{},
				},
				"serverInfo": map[string]any{
					"name":    "pubcast",
					"version": "0.2.0",
				},
			},
		}
	case "notifications/initialized", "notifications/cancelled":
		return nil
	case "ping":
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}
	case "tools/list":
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"tools": toolDefinitions(),
			},
		}
	case "tools/call":
		var params toolCallParams
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return &rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: "invalid params: " + err.Error()},
			}
		}
		res, isErr := dispatchTool(params.Name, params.Arguments)
		raw, _ := json.MarshalIndent(res, "", "  ")
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": []map[string]any{{
					"type": "text",
					"text": string(raw),
				}},
				"isError": isErr,
			},
		}
	default:
		if req.ID == nil {
			return nil
		}
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: fmt.Sprintf("method not found: %s", req.Method)},
		}
	}
}

func toolDefinitions() []map[string]any {
	return []map[string]any{
		{
			"name":        "list_platforms",
			"description": "列出当前支持自动发布的内容平台（B站、小红书、抖音、微信公众号、微信视频号）及能力说明",
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			"name":        "check_auth",
			"description": "检查指定平台账号的登录态是否有效（支持 bilibili, xiaohongshu, douyin, wechat, channels 或 all）",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"platform": map[string]any{"type": "string", "description": "平台名或逗号分隔列表，如 xiaohongshu,douyin,wechat,channels 或 all"},
					"account":  map[string]any{"type": "string", "description": "账号别名，默认 default"},
					"cdp_url":  map[string]any{"type": "string", "description": "可选：已开启远程调试的本机 Chrome CDP 地址"},
				},
			},
		},
		{
			"name":        "preview_batch",
			"description": "预览待发布的视频、图文或文章(.md/.html)批次及匹配到的封面和标题，不执行上传",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"platform":   map[string]any{"type": "string"},
					"dir":        map[string]any{"type": "string", "description": "素材目录路径"},
					"file":       map[string]any{"type": "string", "description": "单个视频、图片或文章文件路径(.md/.html)"},
					"media_type": map[string]any{"type": "string", "enum": []string{"video", "images", "article"}},
					"title":      map[string]any{"type": "string"},
				},
			},
		},
		{
			"name":        "publish_content",
			"description": "发布视频、图文或长文到 B 站、小红书、抖音、微信公众号、微信视频号（支持草稿、定时发表、直接发表、Markdown 自动排版与本地图片转存）",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"platform":        map[string]any{"type": "string", "description": "单个或多个平台，如 xiaohongshu,douyin,channels 或 wechat"},
					"account":         map[string]any{"type": "string", "description": "账号别名，默认 default"},
					"dir":             map[string]any{"type": "string", "description": "素材目录"},
					"file":            map[string]any{"type": "string", "description": "单个视频、图片或文章文件(.md/.html)"},
					"images":          map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "图文模式图片绝对路径列表"},
					"media_type":      map[string]any{"type": "string", "enum": []string{"video", "images", "article"}},
					"content":         map[string]any{"type": "string", "description": "内联 Markdown 正文（公众号文章模式可选，不传 file 时使用）"},
					"content_html":    map[string]any{"type": "string", "description": "预渲染的公众号富文本 HTML（可选）"},
					"cover":           map[string]any{"type": "string", "description": "封面图片路径"},
					"title":           map[string]any{"type": "string", "description": "标题（小红书<=20字，抖音<=30字，公众号文章<=64字，公众号贴图<=20字）"},
					"author":          map[string]any{"type": "string", "description": "公众号文章作者（<=16字）"},
					"digest":          map[string]any{"type": "string", "description": "公众号文章摘要（<=120字）"},
					"theme":           map[string]any{"type": "string", "enum": []string{"default", "tech", "warm"}, "description": "Markdown 排版主题"},
					"source":          map[string]any{"type": "string", "description": "原文链接或转载来源"},
					"desc":            map[string]any{"type": "string", "description": "正文描述"},
					"tag":             map[string]any{"type": "string", "description": "逗号分隔的话题标签"},
					"mode":            map[string]any{"type": "string", "enum": []string{"publish", "schedule", "draft"}, "description": "发布模式：publish/schedule/draft"},
					"schedule_time":   map[string]any{"type": "string", "description": "定时发布时间，如 2026-12-05 18:00"},
					"visibility":      map[string]any{"type": "string", "enum": []string{"public", "private", "friends"}},
					"ai_generated":    map[string]any{"type": "boolean", "description": "是否勾选 AI 生成声明"},
					"original":        map[string]any{"type": "boolean", "description": "是否声明原创"},
					"poi":             map[string]any{"type": "string", "description": "地点打卡 POI"},
					"collection_name": map[string]any{"type": "string", "description": "合集名称"},
					"cdp_url":         map[string]any{"type": "string", "description": "可选：本机 Chrome CDP 调试地址"},
					"headless":        map[string]any{"type": "boolean", "description": "是否无头运行浏览器"},
					"dry_run":         map[string]any{"type": "boolean", "description": "仅校验不真正上传"},
				},
			},
		},
	}
}

func dispatchTool(name string, raw json.RawMessage) (any, bool) {
	switch name {
	case "list_platforms":
		return map[string]any{
			"ok":        true,
			"platforms": app.SupportedPlatforms(),
			"modes":     []string{"publish", "schedule", "draft"},
			"media":     []string{"video", "images", "article"},
		}, false
	case "check_auth":
		var args struct {
			Platform string `json:"platform"`
			Account  string `json:"account"`
			CDPURL   string `json:"cdp_url"`
		}
		_ = json.Unmarshal(raw, &args)
		resp := app.CheckAuth(args.Platform, args.Account, "", args.CDPURL, "")
		return resp, !resp.OK
	case "preview_batch":
		var req app.UploadRequest
		if err := json.Unmarshal(raw, &req); err != nil {
			return map[string]any{"ok": false, "error": err.Error()}, true
		}
		resp := app.Preview(req)
		return resp, !resp.OK
	case "publish_content":
		var req app.UploadRequest
		if err := json.Unmarshal(raw, &req); err != nil {
			return map[string]any{"ok": false, "error": err.Error()}, true
		}
		resp := app.Upload(req)
		return resp, !resp.OK
	default:
		return map[string]any{"ok": false, "error": "unknown tool: " + name}, true
	}
}

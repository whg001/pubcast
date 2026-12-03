# pubcast

纯 Go 单二进制多平台内容自动发布工具，目前支持 **B 站（视频）**、**小红书（视频/图文）**、**抖音（视频/图文）**。

## 特性

- **一稿多发**：`--platform bilibili,xiaohongshu,douyin` 一次分发，支持按平台在 `upload.json` 中独立覆盖标题、文案、POI、合集与模式。
- **全场景发布**：支持视频与图文、自定义封面、`#话题` 联想绑定、定时发布、**存草稿箱（`--mode draft`）**、AI 生成内容声明、原创声明、可见性设置。
- **双模式防风控浏览器驱动**（纯 Go `go-rod`）：
  - 默认按 `~/.config/pubcast/profiles/<platform>/<account>/` 持久化隔离 Chrome Profile，扫码一次长期有效。
  - 支持 `--cdp http://127.0.0.1:9222` 直接接管本机已登录的 Chrome 或指纹浏览器。
  - 任意步骤失败自动保存现场截图与 HTML 快照到 `~/.config/pubcast/debug/`。
- **一核三端**：CLI 命令行 + 本机 HTTP API (`pubcast serve`) + stdio MCP Server (`pubcast mcp`)。

## 快速开始

```bash
# 1. 登录各平台（B 站终端扫码，小红书/抖音打开浏览器扫码）
go run ./cmd/pubcast login --platform bilibili
go run ./cmd/pubcast login --platform xiaohongshu
go run ./cmd/pubcast login --platform douyin

# 2. 预检登录态
go run ./cmd/pubcast check --platform all

# 3. 预览素材批次
go run ./cmd/pubcast preview --dir /path/to/videos

# 4. 发布（强烈建议先用 --mode draft 存草稿验证）
go run ./cmd/pubcast upload --dir /path/to/videos --platform xiaohongshu,douyin --mode draft
go run ./cmd/pubcast upload --dir /path/to/videos --platform bilibili --collection-id 123

# 5. 本机 HTTP API（仅监听 127.0.0.1:8787）
go run ./cmd/pubcast serve

# 6. 启动 MCP Server（供 Cursor / Claude Code / Antigravity 调用）
go run ./cmd/pubcast mcp
```

## MCP 客户端配置示例

```json
{
  "mcpServers": {
    "pubcast": {
      "command": "/path/to/pubcast",
      "args": ["mcp"]
    }
  }
}
```

配置示例见 `upload.example.json`。账号与浏览器 Profile 默认存放在 `~/.config/pubcast/`，可通过 `PUBCAST_CONFIG_DIR`、`PUBCAST_COOKIE`、`PUBCAST_CDP_URL`、`PUBCAST_PROXY`、`PUBCAST_NOTIFY_WEBHOOK` 覆盖。

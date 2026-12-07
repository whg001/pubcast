# pubcast

纯 Go 单二进制多平台内容自动发布工具，目前支持 **B 站（视频）**、**小红书（视频/图文）**、**抖音（视频/图文）**、**微信公众号（Markdown/HTML 长文 & 贴图图片消息，适配个人订阅号）**、**微信视频号（视频）**。

## 特性

- **一稿多发**：`--platform bilibili,xiaohongshu,douyin,channels` 一次分发，支持按平台在 `upload.json` 中独立覆盖标题、文案、POI、合集与模式。
- **全场景发布**：支持视频、图文与公众号长文（`.md`/`.html`），自定义封面、`#话题` 联想绑定、定时发布、**存草稿箱（`--mode draft`）**、AI 生成内容声明、原创声明、可见性设置。
- **微信公众号（个人订阅号）原生兼容**：
  - 自动解析 Obsidian / Web Clipper 风格 YAML Frontmatter（`title`、`author`、`digest`/`summary`、`cover`、`source`、`tags`、`original`）。
  - 内置 Markdown → 微信兼容内联 CSS 排版渲染（支持 `default` / `tech` / `warm` 主题，兼容代码块、表格、Callout 引用、Obsidian `![[...]]` 图片）。
  - 自动将本地相对路径图片上传转存至微信图床（`mmbiz.qpic.cn`），并将文内非微信外链转为文末「参考链接」脚注。
  - 支持**贴图（图片消息 / 小绿书）**：支持 1～20 张图片批量上传（推荐 3:4 竖图）、标题（选填，≤ 20 字）、纯文本多段描述（≤ 1000 字，自动保留换行并追加 `#标签`），支持通过 `--source` 绑定底部「内容链接」（传已发表文章标题关键词自动搜索选中，或传公众号文章 URL 直接填入）。
  - 支持 `draft`（草稿箱）、`schedule`（定时发表，5 分钟 ~ 7 天）与 `publish`（直接发表），遇到微信扫码确认时自动挂起等待人工扫码后继续。
- **微信视频号（`channels`）视频发布支持**：
  - 平台别名支持 `channels` / `shipinhao` / `sph` / `wxvideo` / `视频号` / `微信视频号`，通过视频号助手（`channels.weixin.qq.com`）微信扫码一次持久化登录。
  - 原生穿透 `<wujie-app>` 微前端 Shadow DOM，支持视频上传与转码等待、视频描述（≤ 1000 字）与 `#话题` 联想绑定、短标题自动规范化（6~16 字清理与截断）、自定义封面、位置 POI、合集、原创声明（`--original`）、扩展链接（`--source`）。
  - 支持 `draft`（保存草稿）、`schedule`（定时发表，1 小时 ~ 30 天）与 `publish`（直接发表），并支持 `pubcast posts --platform channels` 查询作品列表。
- **双模式防风控浏览器驱动**（纯 Go `go-rod`）：
  - 默认按 `~/.config/pubcast/profiles/<platform>/<account>/` 持久化隔离 Chrome Profile，扫码一次长期有效。
  - 支持 `--cdp http://127.0.0.1:9222` 直接接管本机已登录的 Chrome 或指纹浏览器。
  - 任意步骤失败自动保存现场截图与 HTML 快照到 `~/.config/pubcast/debug/`。
- **一核三端**：CLI 命令行 + 本机 HTTP API (`pubcast serve`) + stdio MCP Server (`pubcast mcp`)。

## 快速开始

```bash
# 1. 登录各平台（B 站终端扫码，小红书/抖音/公众号/视频号打开浏览器扫码）
go run ./cmd/pubcast login --platform bilibili
go run ./cmd/pubcast login --platform xiaohongshu
go run ./cmd/pubcast login --platform douyin
go run ./cmd/pubcast login --platform wechat
go run ./cmd/pubcast login --platform channels

# 2. 预检登录态
go run ./cmd/pubcast check --platform all

# 3. 预览素材批次 / Markdown 文章
go run ./cmd/pubcast preview --dir /path/to/videos
go run ./cmd/pubcast preview --file /path/to/article.md --platform wechat

# 4. 发布（强烈建议先用 --mode draft 存草稿验证）
go run ./cmd/pubcast upload --dir /path/to/videos --platform xiaohongshu,douyin,channels --mode draft
go run ./cmd/pubcast upload --file /path/to/video.mp4 --platform channels --title "视频号短标题示例" --desc "视频描述文案" --tag "AI工具,效率" --mode draft
go run ./cmd/pubcast upload --dir /path/to/videos --platform bilibili --collection-id 123

# 微信视频号视频发布示例（草稿 / 定时发表 / 原创声明 + 合集）
go run ./cmd/pubcast upload \
  --platform channels \
  --file /path/to/video.mp4 \
  --title "视频号短标题示例" \
  --desc "视频描述文案" \
  --tag "AI工具,效率" \
  --original \
  --mode draft \
  --headless

go run ./cmd/pubcast upload \
  --platform channels \
  --file /path/to/video.mp4 \
  --title "视频号定时发表示例" \
  --desc "视频描述文案" \
  --mode schedule \
  --schedule-time "2026-12-08 18:00" \
  --headless

# 微信公众号长文发布示例（草稿 / 定时发表 / 直接发表）
go run ./cmd/pubcast upload --file /path/to/article.md --platform wechat --mode draft --theme tech
go run ./cmd/pubcast upload --file /path/to/article.md --platform wechat --mode schedule --schedule-time "2026-12-06 08:30"
go run ./cmd/pubcast upload --file /path/to/article.md --platform wechat --mode publish

# 微信公众号贴图（图片消息）推草稿示例
# 方式 1：指定多张图片
go run ./cmd/pubcast upload \
  --platform wechat \
  --images "/path/to/01.png,/path/to/02.png" \
  --title "不超过20字标题" \
  --desc "贴图纯文本描述" \
  --tag "AI,工程笔记" \
  --mode draft \
  --headless

# 方式 2：指定图片目录（按文件名排序）+ 绑定底部「内容链接」（支持本号已发表文章标题关键词或文章 URL）
go run ./cmd/pubcast upload \
  --platform wechat \
  --dir "/path/to/slides_dir" \
  --media-type images \
  --title "不超过20字标题" \
  --desc "第一段文案\n\n第二段文案" \
  --source "已发表长文标题关键词" \
  --mode draft \
  --headless

# 也可以传公众号文章链接作为内容链接：--source "https://mp.weixin.qq.com/s/xxxx"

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

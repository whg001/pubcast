# ADR 0002: 多平台浏览器适配器与 MCP 入口

## 背景

B 站支持通过原生 HTTP 分片接口高速投稿，但小红书与抖音不对个人开发者开放官方发布 API。为保持单二进制零外部运行时依赖的开源体验，同时覆盖真实创作者的多平台发布场景，需要引入统一的平台抽象与浏览器驱动层。

## 决策

1. **平台插件接口 (`internal/platform`)**：统一 `Login` / `CheckAuth` / `Validate` / `Publish` 生命周期与 `Draft` 领域模型，B 站、小红书、抖音作为平级适配器注册。
2. **纯 Go 浏览器引擎 (`internal/browser`)**：选用 `go-rod/rod` + `go-rod/stealth`，支持独立持久化 Chrome Profile（按平台与账号隔离）以及 `--cdp` 接管本机 Chrome / 指纹浏览器；失败自动保存现场截图与 HTML 快照，遇到登录失效或验证码支持人工介入挂起（HITL）。
3. **选择器解耦**：小红书与抖音页面选择器集中放在各自 `selectors.go` 中，平台前端改版时社区可低成本提交 PR 修复。
4. **一核三端**：同一套 `internal/app` 内核同时提供 CLI、本机 HTTP API (`serve`) 与 stdio MCP Server (`mcp`)，兼顾脚本流水线、低代码编排与 AI Agent 直接调用。

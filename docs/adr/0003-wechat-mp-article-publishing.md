# ADR 0003: 微信公众号（个人订阅号）文章发布适配器

## 背景

个人订阅号通常不具备微信官方草稿/群发 API 的全部发布权限，且官方接口强依赖固定的服务端公网 IP 白名单，不适合个人本机 CLI 与 MCP Agent 场景。同时，个人知识库（Obsidian / Web Clipper 剪藏与学习笔记）多为包含 YAML Frontmatter、相对路径本地图片及外部文章链接的 Markdown 文件。

## 决策

1. **基于 `go-rod` 操作 `mp.weixin.qq.com`（`internal/wechat`）**：复用现有持久化 Chrome Profile 与 `--cdp` 接管模式，一次扫码长期保持登录态；覆盖 `draft`（保存为草稿）、`schedule`（定时发表，5 分钟至 7 天窗口）与 `publish`（直接发表）三种模式。
2. **人工扫码二次确认（HITL）**：个人订阅号在真实点击定时或群发发表时往往需要管理员微信扫码验证；`wechat.Adapter` 检测到扫码弹窗后通过 `browser.WaitHumanIntervention` 挂起等待人工扫码完成再继续（在 `--headless` 且无 `--cdp` 时立即报错提示，避免无效阻塞）。
3. **纯 Go Markdown 渲染与本地图片转存（`internal/article`）**：
   - 微信公众号编辑器会剥离外置 `<style>` 与 class，因此渲染器全部输出内联 `style`（内置 `default`、`tech`、`warm` 三套主题）。
   - 解析 Obsidian/Web Clipper 的 YAML Frontmatter 与 `![[...]]` / `![alt](...)` 本地图片，在已登录页面上下文通过 `fetch(..., { credentials: 'include' })` 将本地图片上传至微信图床并回填 `cdn_url`。
   - 个人订阅号正文禁止直接跳出外链，渲染器自动将非微信外链转换为文末「参考链接」脚注（并保留 Frontmatter 中的 `source` 原文出处），确保剪藏与读后感发布时完整保留出处。

package article

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseFileFrontmatterAndAssets(t *testing.T) {
	dir := t.TempDir()
	assetsDir := filepath.Join(dir, "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	img1 := filepath.Join(assetsDir, "a.png")
	img2 := filepath.Join(assetsDir, "b.png")
	cover := filepath.Join(assetsDir, "cover.jpg")
	_ = os.WriteFile(img1, []byte("png1"), 0o644)
	_ = os.WriteFile(img2, []byte("png2"), 0o644)
	_ = os.WriteFile(cover, []byte("jpg"), 0o644)

	mdPath := filepath.Join(dir, "clip.md")
	content := `---
title: "读 Anthropic Agent 设计指南"
source: https://example.com/agent-post
author: [测试作者]
tags:
  - AI与Agent
  - 学习笔记
cover: ./assets/cover.jpg
original: true
---

# 读 Anthropic Agent 设计指南

### 自我总结

这篇文章讲清楚了 **Workflow** 和 ` + "`Agent`" + ` 的边界，详见[官方原文](https://example.com/agent-post)和[补充资料](https://docs.example.com/guide)。

![示意图](./assets/a.png)

![[assets/b.png|架构图]]
`
	if err := os.WriteFile(mdPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	art, err := ParseFile(mdPath)
	if err != nil {
		t.Fatalf("ParseFile failed: %v", err)
	}
	if art.Meta.Title != "读 Anthropic Agent 设计指南" {
		t.Fatalf("unexpected title: %q", art.Meta.Title)
	}
	if art.Meta.Author != "测试作者" {
		t.Fatalf("unexpected author: %q", art.Meta.Author)
	}
	if art.Meta.Source != "https://example.com/agent-post" {
		t.Fatalf("unexpected source: %q", art.Meta.Source)
	}
	if art.Meta.Cover != cover {
		t.Fatalf("unexpected cover: got %q want %q", art.Meta.Cover, cover)
	}
	if !art.Meta.Original || len(art.Meta.Tags) != 2 {
		t.Fatalf("unexpected original/tags: %+v", art.Meta)
	}
	// Duplicate H1 matching title should be stripped from body HTML.
	if strings.Contains(art.HTML, "<h1 ") {
		t.Fatalf("expected duplicate H1 stripped, got HTML: %s", art.HTML)
	}
	if len(art.LocalImages) != 2 || art.LocalImages[0] != img1 || art.LocalImages[1] != img2 {
		t.Fatalf("unexpected local images: %+v", art.LocalImages)
	}
	if !strings.Contains(art.HTML, "参考链接") || !strings.Contains(art.HTML, "https://docs.example.com/guide") {
		t.Fatalf("expected external link footnotes, got HTML: %s", art.HTML)
	}

	replaced := ReplaceLocalImages(art.HTML, map[string]string{
		img1: "https://mmbiz.qpic.cn/mmbiz_png/demo1/0",
		img2: "https://mmbiz.qpic.cn/mmbiz_png/demo2/0",
	})
	if strings.Contains(replaced, "data-local-src") {
		t.Fatalf("expected data-local-src removed after replacement: %s", replaced)
	}
	if !strings.Contains(replaced, "https://mmbiz.qpic.cn/mmbiz_png/demo1/0") ||
		!strings.Contains(replaced, "https://mmbiz.qpic.cn/mmbiz_png/demo2/0") {
		t.Fatalf("expected CDN URLs in replaced HTML: %s", replaced)
	}
}

func TestParseFileFallbackH1DigestAndRichBlocks(t *testing.T) {
	dir := t.TempDir()
	mdPath := filepath.Join(dir, "note.md")
	longPara := strings.Repeat("这是很长的中文学习笔记内容用于测试自动摘要截断是否不会截断UTF8字符。", 4)
	md := "# 从零理解 Go 调度器\n\n" + longPara + "\n\n" +
		"> [!TIP] 核心结论\n> GMP 模型减少了锁竞争。\n\n" +
		"```go\nfunc main() {\n\tfmt.Println(\"<hello & world>\")\n}\n```\n\n" +
		"| 组件 | 作用 |\n| --- | --- |\n| G | Goroutine |\n| M | 系统线程 |\n\n" +
		"- 要点一\n- 要点二\n\n" +
		"1. 第一步\n2. 第二步\n\n---\n"
	if err := os.WriteFile(mdPath, []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}

	art, err := ParseFile(mdPath)
	if err != nil {
		t.Fatalf("ParseFile failed: %v", err)
	}
	if art.Meta.Title != "从零理解 Go 调度器" {
		t.Fatalf("expected fallback H1 title, got %q", art.Meta.Title)
	}
	if runes := len([]rune(art.Meta.Digest)); runes == 0 || runes > 120 {
		t.Fatalf("digest rune length out of bounds: %d (%q)", runes, art.Meta.Digest)
	}
	for _, theme := range []string{"default", "tech", "warm"} {
		rendered, _, _ := RenderMarkdown(md, dir, theme, "https://example.com/src")
		if !strings.Contains(rendered, "&lt;hello &amp; world&gt;") {
			t.Fatalf("theme %s: expected escaped code block, got %s", theme, rendered)
		}
		if strings.Contains(rendered, "<blockquote") {
			t.Fatalf("theme %s: should use <section> instead of <blockquote> to avoid WeChat 300-char quote limit", theme)
		}
		if !strings.Contains(rendered, "<table") || !strings.Contains(rendered, "border-left:4px solid") ||
			!strings.Contains(rendered, "<ul") || !strings.Contains(rendered, "<ol") ||
			!strings.Contains(rendered, `<li style="margin:6px 0;line-height:1.7;text-align:left;"><p style="margin:0;text-align:left;">`) ||
			!strings.Contains(rendered, "原文出处") {
			t.Fatalf("theme %s: missing expected blocks in %s", theme, rendered)
		}
	}
}

func TestWeChatMobileInvariants(t *testing.T) {
	md := `1. 第一步
  - 子项 A
  - 子项 B
2. 第二步
` + "```ts\nconst x = 1;\n```" + `
3. 第三步

> 超过三百字的引用不会触发微信原生 blockquote 限制。
`
	rendered, _, _ := RenderMarkdown(md, t.TempDir(), "tech", "非URL的中文备注")
	if strings.Contains(rendered, "<blockquote") {
		t.Fatal("must not emit <blockquote>")
	}
	if !strings.Contains(rendered, `<ol start="2"`) || !strings.Contains(rendered, `<ol start="3"`) {
		t.Fatalf("expected <ol start=\"2\"> and <ol start=\"3\">, got: %s", rendered)
	}
	if !strings.Contains(rendered, `margin:0 0 12px 18px`) || !strings.Contains(rendered, `list-style-type:circle`) {
		t.Fatalf("expected indented nested ul, got: %s", rendered)
	}
	if !strings.Contains(rendered, `white-space:pre;word-wrap:normal;text-align:left;`) {
		t.Fatalf("expected left-aligned pre with horizontal scroll, got: %s", rendered)
	}
	if strings.Contains(rendered, "#0f172a") || !strings.Contains(rendered, "background:#f8fafc") {
		t.Fatalf("expected light code block background for tech theme, got: %s", rendered)
	}
	if strings.Contains(rendered, "非URL的中文备注") {
		t.Fatalf("non-URL source should not appear in references, got: %s", rendered)
	}

	replaced := ReplaceLocalImages(`<img src="/tmp/a.png" data-local-src="/tmp/a.png"/>`, map[string]string{
		"/tmp/a.png": "http://mmbiz.qpic.cn/mmbiz_png/abc/0",
	})
	if !strings.Contains(replaced, `src="https://mmbiz.qpic.cn/mmbiz_png/abc/0"`) ||
		!strings.Contains(replaced, `data-src="https://mmbiz.qpic.cn/mmbiz_png/abc/0"`) {
		t.Fatalf("expected https src and data-src, got: %s", replaced)
	}

	preview := RenderMobilePreviewHTML("测试标题", rendered)
	if !strings.Contains(preview, "width: 390px") || !strings.Contains(preview, "rich_media_content") {
		t.Fatalf("expected 390px WeChat mobile preview shell, got: %s", preview)
	}
}

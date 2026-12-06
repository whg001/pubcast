package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanDirMatchesCoverAndCustomTitles(t *testing.T) {
	dir := t.TempDir()
	coverDir := filepath.Join(dir, "covers")
	if err := os.Mkdir(coverDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(dir, "01.mp4"), []byte("video"))
	mustWrite(t, filepath.Join(dir, "02.mkv"), []byte("video"))
	mustWrite(t, filepath.Join(dir, "readme.txt"), []byte("nope"))
	mustWrite(t, filepath.Join(coverDir, "01.jpg"), []byte("img"))

	cfg := DirConfig{
		Titles:           map[string]string{"01": "第一段"},
		CollectionTitles: map[string]string{"01": "合集·第一段"},
	}
	jobs, err := Scan(UploadRequest{Dir: dir, CoverDir: coverDir, Title: "{{name}} 精剪"}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 2 {
		t.Fatalf("jobs=%d %+v", len(jobs), jobs)
	}
	if jobs[0].Title != "第一段" || jobs[0].CollectionTitle != "合集·第一段" {
		t.Fatalf("job0=%+v", jobs[0])
	}
	if jobs[0].Cover == "" {
		t.Fatal("expected cover for 01")
	}
	if jobs[1].Title != "02 精剪" {
		t.Fatalf("job1 title=%s", jobs[1].Title)
	}
}

func TestScanSingleFileUsesTitle(t *testing.T) {
	dir := t.TempDir()
	video := filepath.Join(dir, "clip.mp4")
	mustWrite(t, video, []byte("video"))
	jobs, err := Scan(UploadRequest{File: video, Title: "单独标题"}, DirConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || jobs[0].Title != "单独标题" || jobs[0].CollectionTitle != "单独标题" {
		t.Fatalf("%+v", jobs)
	}
}

func TestLoadDirConfig(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "upload.json"), []byte(`{"tid":21,"tag":"日常","collection_id":9}`))
	cfg, err := LoadDirConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Tid != 21 || cfg.Tag != "日常" || cfg.CollectionID != 9 {
		t.Fatalf("%+v", cfg)
	}
}

func mustWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScanImagesDirAndMultiPlatformDryRun(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "01.jpg"), []byte("img1"))
	mustWrite(t, filepath.Join(dir, "02.png"), []byte("img2"))
	mustWrite(t, filepath.Join(dir, "upload.json"), []byte(`{
		"title": "图文测试标题",
		"desc": "正文内容",
		"tag": "AI工具,效率",
		"mode": "draft",
		"platforms": {
			"xiaohongshu": {"poi": "上海市"},
			"douyin": {"title": "抖音专属标题"}
		}
	}`))

	resp := Upload(UploadRequest{
		Platform: "xiaohongshu,douyin",
		Dir:      dir,
		DryRun:   true,
	})
	if !resp.OK || resp.Total != 2 || resp.Success != 2 || resp.Failed != 0 {
		t.Fatalf("unexpected multi-platform dry-run response: %+v", resp)
	}
	if resp.Results[0].Platform != PlatformXiaohongshu || resp.Results[1].Platform != PlatformDouyin {
		t.Fatalf("unexpected platforms: %+v", resp.Results)
	}
	if resp.Results[1].Title != "抖音专属标题" {
		t.Fatalf("expected douyin override title, got %q", resp.Results[1].Title)
	}
}

func TestScanMarkdownArticleAndWechatDryRun(t *testing.T) {
	dir := t.TempDir()
	mdPath := filepath.Join(dir, "2026-12-05-agent-notes.md")
	coverPath := filepath.Join(dir, "2026-12-05-agent-notes.jpg")
	mustWrite(t, coverPath, []byte("cover"))
	mustWrite(t, mdPath, []byte(`---
title: 外网好文精读：构建可靠 Agent
author: 测试作者
source: https://example.com/article
tags: [AI, 读书笔记]
original: true
---

### 自我总结

这是一篇测试读书笔记，验证扫描与公众号 dry-run。
`))

	prevResp := Preview(UploadRequest{Platform: PlatformWechat, File: mdPath})
	if !prevResp.OK || len(prevResp.Jobs) != 1 {
		t.Fatalf("preview failed: %+v", prevResp)
	}
	job := prevResp.Jobs[0]
	if job.Title != "外网好文精读：构建可靠 Agent" || job.Cover != coverPath || job.Author != "测试作者" || job.Source != "https://example.com/article" {
		t.Fatalf("unexpected article job: %+v", job)
	}

	// Directory scan should pick up .md articles instead of treating the single cover jpg as an image note.
	dirResp := Upload(UploadRequest{
		Platform: PlatformWechat,
		Dir:      dir,
		Mode:     "draft",
		DryRun:   true,
	})
	if !dirResp.OK || dirResp.Total != 1 || dirResp.Success != 1 || dirResp.Results[0].Platform != PlatformWechat {
		t.Fatalf("wechat dir dry-run failed: %+v", dirResp)
	}

	// Inline Markdown dry-run without file or dir.
	inlineResp := Upload(UploadRequest{
		Platform: PlatformWechat,
		Title:    "内联学习笔记",
		Content:  "## 核心收获\n\n这是通过内联 Markdown 发布的测试。",
		Mode:     "draft",
		DryRun:   true,
	})
	if !inlineResp.OK || inlineResp.Success != 1 || inlineResp.Results[0].File != "inline-article" {
		t.Fatalf("wechat inline dry-run failed: %+v", inlineResp)
	}
}

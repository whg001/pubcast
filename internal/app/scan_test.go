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

package xiaohongshu

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"pubcast/internal/platform"
)

func TestValidate(t *testing.T) {
	a := &Adapter{}
	dir := t.TempDir()
	vid := filepath.Join(dir, "demo.mp4")
	img := filepath.Join(dir, "01.jpg")
	_ = os.WriteFile(vid, []byte("mp4"), 0o644)
	_ = os.WriteFile(img, []byte("jpg"), 0o644)

	if err := a.Validate(platform.Draft{MediaType: platform.MediaVideo, VideoPath: vid, Title: "正常标题"}); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if err := a.Validate(platform.Draft{MediaType: platform.MediaVideo, VideoPath: vid, Title: "这是一个超过了二十个字的超级无敌长的小红书标题测试"}); err == nil {
		t.Fatal("expected error for >20 char title")
	}
	if err := a.Validate(platform.Draft{MediaType: platform.MediaImages, Images: []string{img}, Title: "图文测试"}); err != nil {
		t.Fatalf("unexpected images err: %v", err)
	}
	soon := time.Now().Add(10 * time.Minute)
	if err := a.Validate(platform.Draft{MediaType: platform.MediaImages, Images: []string{img}, Title: "定时", Mode: platform.ModeSchedule, ScheduleTime: &soon}); err == nil {
		t.Fatal("expected error for schedule time < 1h")
	}
}

func TestPublishEndToEndMockDOM(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html>
<html><body>
  <span>上传图文</span>
  <input type="file" class="upload-input" multiple />
  <input placeholder="填写标题会有更多赞哦" />
  <div id="quillEditor"><div class="ql-editor" contenteditable="true"></div></div>
  <button class="publishBtn" onclick="document.getElementById('status').innerText='发布成功'">发布</button>
  <button onclick="document.getElementById('status').innerText='已暂存'">暂存离开</button>
  <div id="status"></div>
</body></html>`))
	}))
	defer srv.Close()

	dir := t.TempDir()
	img := filepath.Join(dir, "slide1.jpg")
	_ = os.WriteFile(img, []byte("fakejpg"), 0o644)

	a := &Adapter{PublishURLOverride: srv.URL}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	res, err := a.Publish(ctx, platform.Account{
		Platform:   platform.Xiaohongshu,
		Name:       "test",
		ProfileDir: t.TempDir(),
		Headless:   true,
		DebugDir:   t.TempDir(),
	}, platform.Draft{
		MediaType: platform.MediaImages,
		Images:    []string{img},
		Title:     "小红书自动化测试",
		Desc:      "正文测试",
		Tags:      []string{"效率工具"},
		Mode:      platform.ModeDraft,
	})
	if err != nil {
		t.Fatalf("Publish mock DOM failed: %v", err)
	}
	if res.Mode != platform.ModeDraft {
		t.Fatalf("unexpected mode: %s", res.Mode)
	}
}

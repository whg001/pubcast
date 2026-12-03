package douyin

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
	img := filepath.Join(dir, "01.png")
	_ = os.WriteFile(vid, []byte("mp4"), 0o644)
	_ = os.WriteFile(img, []byte("png"), 0o644)

	if err := a.Validate(platform.Draft{MediaType: platform.MediaVideo, VideoPath: vid, Title: "正常抖音标题"}); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if err := a.Validate(platform.Draft{MediaType: platform.MediaVideo, VideoPath: vid, Title: "这是一个超过了三十个字的非常非常长长长长长长长长长长长长长长长的抖音标题"}); err == nil {
		t.Fatal("expected error for >30 char title")
	}
	tooSoon := time.Now().Add(30 * time.Minute)
	if err := a.Validate(platform.Draft{MediaType: platform.MediaVideo, VideoPath: vid, Title: "定时", Mode: platform.ModeSchedule, ScheduleTime: &tooSoon}); err == nil {
		t.Fatal("expected error for schedule time < 2h")
	}
}

func TestPublishEndToEndMockDOM(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html>
<html><body>
  <span>发布视频</span>
  <input type="file" accept="video/*" />
  <input placeholder="填写作品标题，为作品获得更多流量" />
  <div class="zone-container" contenteditable="true"></div>
  <button onclick="document.getElementById('msg').innerText='发布成功'">发布</button>
  <button onclick="document.getElementById('msg').innerText='存草稿成功'">存草稿</button>
  <div id="msg"></div>
</body></html>`))
	}))
	defer srv.Close()

	dir := t.TempDir()
	vid := filepath.Join(dir, "demo.mp4")
	_ = os.WriteFile(vid, []byte("fakemp4"), 0o644)

	a := &Adapter{PublishURLOverride: srv.URL}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	res, err := a.Publish(ctx, platform.Account{
		Platform:   platform.Douyin,
		Name:       "test",
		ProfileDir: t.TempDir(),
		Headless:   true,
		DebugDir:   t.TempDir(),
	}, platform.Draft{
		MediaType: platform.MediaVideo,
		VideoPath: vid,
		Title:     "抖音自动化发布测试",
		Desc:      "测试作品描述",
		Tags:      []string{"AI工具"},
		Mode:      platform.ModePublish,
	})
	if err != nil {
		t.Fatalf("Publish mock DOM failed: %v", err)
	}
	if res.Mode != platform.ModePublish {
		t.Fatalf("unexpected mode: %s", res.Mode)
	}
}

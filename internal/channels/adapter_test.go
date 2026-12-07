package channels

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pubcast/internal/platform"
)

func TestValidate(t *testing.T) {
	a := &Adapter{}
	dir := t.TempDir()
	vid := filepath.Join(dir, "demo.mp4")
	_ = os.WriteFile(vid, []byte("mp4"), 0o644)

	if err := a.Validate(platform.Draft{MediaType: platform.MediaVideo, VideoPath: vid, Title: "正常视频号标题"}); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if err := a.Validate(platform.Draft{MediaType: platform.MediaImages, Images: []string{vid}}); err == nil {
		t.Fatal("expected error for unsupported images media type")
	}
	if err := a.Validate(platform.Draft{MediaType: platform.MediaVideo}); err == nil {
		t.Fatal("expected error when video path is missing")
	}
	if err := a.Validate(platform.Draft{MediaType: platform.MediaVideo, VideoPath: vid, Desc: strings.Repeat("字", 1001)}); err == nil {
		t.Fatal("expected error for >1000 char desc")
	}
	tooSoon := time.Now().Add(30 * time.Minute)
	if err := a.Validate(platform.Draft{MediaType: platform.MediaVideo, VideoPath: vid, Mode: platform.ModeSchedule, ScheduleTime: &tooSoon}); err == nil {
		t.Fatal("expected error for schedule time < 1h")
	}
	tooFar := time.Now().Add(31 * 24 * time.Hour)
	if err := a.Validate(platform.Draft{MediaType: platform.MediaVideo, VideoPath: vid, Mode: platform.ModeSchedule, ScheduleTime: &tooFar}); err == nil {
		t.Fatal("expected error for schedule time > 30d")
	}
	validSched := time.Now().Add(3 * time.Hour)
	if err := a.Validate(platform.Draft{MediaType: platform.MediaVideo, VideoPath: vid, Mode: platform.ModeSchedule, ScheduleTime: &validSched}); err != nil {
		t.Fatalf("expected valid schedule time to pass, got: %v", err)
	}
}

func TestFormatShortTitle(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"短标题", ""},
		{"视频号自动化测试", "视频号自动化测试"},
		{"《AI工程》：如何10分钟搭完一个多平台发布工具？", "《AI工程》:如何10分钟搭完一"},
		{"Hello!@#World123", "HelloWorld123"},
	}
	for _, tc := range cases {
		got := formatShortTitle(tc.in)
		if got != tc.want {
			t.Errorf("formatShortTitle(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestNormalizePlatformAliases(t *testing.T) {
	for _, alias := range []string{"channels", "shipinhao", "sph", "wxvideo", "视频号", "微信视频号"} {
		if got := platform.Normalize(alias); got != platform.Channels {
			t.Errorf("Normalize(%q) = %q, want %q", alias, got, platform.Channels)
		}
	}
}

func TestPublishEndToEndShadowDOM(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html>
<html><body>
  <wujie-app id="micro"></wujie-app>
  <script>
    const host = document.getElementById('micro');
    const root = host.attachShadow({ mode: 'open' });
    root.innerHTML = ` + "`" + `
      <div class="upload-wrap">
        <input id="vid" type="file" accept="video/*" />
      </div>
      <div id="status"></div>
      <div class="input-editor" contenteditable="true" data-placeholder="添加描述"></div>
      <div class="short-title-wrap">
        <input placeholder="概括视频主要内容，字数建议6-16个字符" />
      </div>
      <label class="declare-original-checkbox"><input type="checkbox" /> 声明原创</label>
      <button id="btn-draft">保存草稿</button>
      <button id="btn-pub">发表</button>
      <div id="msg"></div>
    ` + "`" + `;
    root.getElementById('vid').addEventListener('change', () => {
      root.getElementById('status').innerHTML = '<span>删除</span>';
    });
    root.getElementById('btn-draft').addEventListener('click', () => {
      root.getElementById('msg').innerText = '已保存至草稿';
    });
    root.getElementById('btn-pub').addEventListener('click', () => {
      root.getElementById('msg').innerText = '发表成功';
    });
  </script>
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
		Platform:   platform.Channels,
		Name:       "test",
		ProfileDir: t.TempDir(),
		Headless:   true,
		DebugDir:   t.TempDir(),
	}, platform.Draft{
		MediaType: platform.MediaVideo,
		VideoPath: vid,
		Title:     "视频号自动化发布测试",
		Desc:      "这是一条测试视频号自动发布的描述",
		Tags:      []string{"AI工具", "效率"},
		Original:  true,
		Mode:      platform.ModeDraft,
	})
	if err != nil {
		t.Fatalf("Publish shadow DOM failed: %v", err)
	}
	if res.Mode != platform.ModeDraft {
		t.Fatalf("unexpected mode: %s", res.Mode)
	}
}

package wechat

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"pubcast/internal/platform"
)

func TestValidate(t *testing.T) {
	a := &Adapter{}
	dir := t.TempDir()
	md := filepath.Join(dir, "post.md")
	cover := filepath.Join(dir, "cover.jpg")
	_ = os.WriteFile(md, []byte("# Hello\n\nBody"), 0o644)
	_ = os.WriteFile(cover, []byte("jpg"), 0o644)

	if err := a.Validate(platform.Draft{
		MediaType:   platform.MediaArticle,
		ArticlePath: md,
		Title:       "正常公众号文章标题",
		Author:      "测试作者",
		Digest:      "这是一段不超过120字的摘要",
		CoverPath:   cover,
	}); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}

	if err := a.Validate(platform.Draft{MediaType: platform.MediaArticle, Title: "只有标题没内容"}); err == nil {
		t.Fatal("expected error for empty content")
	}
	if err := a.Validate(platform.Draft{
		MediaType:       platform.MediaArticle,
		ContentMarkdown: "body",
		Title:           strings.Repeat("字", 65),
	}); err == nil {
		t.Fatal("expected error for >64 char title")
	}
	if err := a.Validate(platform.Draft{
		MediaType:       platform.MediaArticle,
		ContentMarkdown: "body",
		Title:           "标题",
		Author:          strings.Repeat("名", 17),
	}); err == nil {
		t.Fatal("expected error for >16 char author")
	}
	if err := a.Validate(platform.Draft{
		MediaType:       platform.MediaArticle,
		ContentMarkdown: "body",
		Title:           "标题",
		Digest:          strings.Repeat("摘", 121),
	}); err == nil {
		t.Fatal("expected error for >120 char digest")
	}

	tooSoon := time.Now().Add(2 * time.Minute)
	if err := a.Validate(platform.Draft{
		MediaType:       platform.MediaArticle,
		ContentMarkdown: "body",
		Title:           "定时",
		Mode:            platform.ModeSchedule,
		ScheduleTime:    &tooSoon,
	}); err == nil {
		t.Fatal("expected error for schedule time < 5m")
	}

	tooLate := time.Now().Add(8 * 24 * time.Hour)
	if err := a.Validate(platform.Draft{
		MediaType:       platform.MediaArticle,
		ContentMarkdown: "body",
		Title:           "定时",
		Mode:            platform.ModeSchedule,
		ScheduleTime:    &tooLate,
	}); err == nil {
		t.Fatal("expected error for schedule time > 7d")
	}

	validSched := time.Now().Add(2 * time.Hour)
	if err := a.Validate(platform.Draft{
		MediaType:       platform.MediaArticle,
		ContentMarkdown: "body",
		Title:           "定时",
		Mode:            platform.ModeSchedule,
		ScheduleTime:    &validSched,
	}); err != nil {
		t.Fatalf("unexpected valid schedule err: %v", err)
	}
}

func TestPublishEndToEndMockDOM(t *testing.T) {
	var uploadCalls atomic.Int32
	var verifiedTitle, verifiedAuthor, verifiedDigest, verifiedHTML string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/verify" {
			var payload struct {
				Title  string `json:"title"`
				Author string `json:"author"`
				Digest string `json:"digest"`
				HTML   string `json:"html"`
			}
			_ = json.NewDecoder(r.Body).Decode(&payload)
			verifiedTitle = payload.Title
			verifiedAuthor = payload.Author
			verifiedDigest = payload.Digest
			verifiedHTML = payload.HTML
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.URL.Path == "/upload" {
			uploadCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"cdn_url": "https://mmbiz.qpic.cn/mmbiz_png/mocked123/0",
			})
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html>
<html><body>
  <input id="title" placeholder="请在这里输入标题" />
  <input id="author" placeholder="请输入作者" />
  <textarea id="js_description" placeholder="选填，摘要"></textarea>
  <div class="ProseMirror" contenteditable="true"></div>
  <button id="js_submit" onclick="
    const t = document.getElementById('title').value;
    const a = document.getElementById('author').value;
    const d = document.getElementById('js_description').value;
    const html = document.querySelector('.ProseMirror').innerHTML;
    fetch('/verify', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({title: t, author: a, digest: d, html: html})
    });
    document.getElementById('toast').innerText='已保存';
  ">保存为草稿</button>
  <button id="js_send" onclick="document.getElementById('modal').style.display='block'">发表</button>
  <div id="modal" class="weui-desktop-dialog" style="display:none;">
    <label><input type="checkbox" id="schedToggle" onclick="document.getElementById('schedBox').style.display='block'" /><span>定时发表</span></label>
    <div id="schedBox" style="display:none;">
      <input name="schedule_time" placeholder="定时发表时间" />
    </div>
    <button class="weui-desktop-btn_primary" onclick="document.getElementById('result').innerText=(document.getElementById('schedToggle').checked ? '定时发表成功' : '发表成功')">发表</button>
  </div>
  <div id="toast"></div>
  <div id="result"></div>
</body></html>`))
	}))
	defer srv.Close()

	dir := t.TempDir()
	imgPath := filepath.Join(dir, "diagram.png")
	_ = os.WriteFile(imgPath, []byte("fakepng"), 0o644)

	mdPath := filepath.Join(dir, "article.md")
	_ = os.WriteFile(mdPath, []byte(`---
title: 公众号自动化测试文章
author: 测试作者
digest: 测试摘要内容
source: https://example.com/original
---

# 公众号自动化测试文章

这是一段测试正文，包含图片：

![架构图](./diagram.png)
`), 0o644)

	a := &Adapter{
		EditorURLOverride: srv.URL,
		UploadURLOverride: srv.URL + "/upload",
	}

	acc := platform.Account{
		Platform:   platform.Wechat,
		Name:       "test",
		ProfileDir: t.TempDir(),
		Headless:   true,
		DebugDir:   t.TempDir(),
	}

	// 1. Draft mode (verifies Frontmatter parsing, image upload & CDN URL replacement).
	ctx1, cancel1 := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel1()
	res1, err := a.Publish(ctx1, acc, platform.Draft{
		MediaType:   platform.MediaArticle,
		ArticlePath: mdPath,
		Mode:        platform.ModeDraft,
	})
	if err != nil {
		t.Fatalf("draft publish failed: %v", err)
	}
	if res1.Mode != platform.ModeDraft {
		t.Fatalf("unexpected mode: %s", res1.Mode)
	}
	if uploadCalls.Load() != 1 {
		t.Fatalf("expected 1 image upload call, got %d", uploadCalls.Load())
	}
	if verifiedTitle != "公众号自动化测试文章" || verifiedAuthor != "测试作者" || verifiedDigest != "测试摘要内容" {
		t.Fatalf("unexpected form fields: title=%q author=%q digest=%q", verifiedTitle, verifiedAuthor, verifiedDigest)
	}
	if !strings.Contains(verifiedHTML, "https://mmbiz.qpic.cn/mmbiz_png/mocked123/0") || strings.Contains(verifiedHTML, "data-local-src") {
		t.Fatalf("expected replaced CDN URL in editor HTML, got: %s", verifiedHTML)
	}

	// 2. Schedule mode.
	ctx2, cancel2 := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel2()
	sched := time.Now().Add(2 * time.Hour)
	res2, err := a.Publish(ctx2, acc, platform.Draft{
		MediaType:       platform.MediaArticle,
		Title:           "定时测试",
		ContentMarkdown: "正文内容",
		Mode:            platform.ModeSchedule,
		ScheduleTime:    &sched,
	})
	if err != nil {
		t.Fatalf("schedule publish failed: %v", err)
	}
	if res2.Mode != platform.ModeSchedule {
		t.Fatalf("unexpected mode: %s", res2.Mode)
	}

	// 3. Direct publish mode.
	ctx3, cancel3 := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel3()
	res3, err := a.Publish(ctx3, acc, platform.Draft{
		MediaType:       platform.MediaArticle,
		Title:           "直接发表测试",
		ContentMarkdown: "正文内容",
		Mode:            platform.ModePublish,
	})
	if err != nil {
		t.Fatalf("direct publish failed: %v", err)
	}
	if res3.Mode != platform.ModePublish {
		t.Fatalf("unexpected mode: %s", res3.Mode)
	}
}

func TestValidateImagePost(t *testing.T) {
	a := &Adapter{}
	dir := t.TempDir()
	img1 := filepath.Join(dir, "01.png")
	img2 := filepath.Join(dir, "02.png")
	_ = os.WriteFile(img1, []byte("png1"), 0o644)
	_ = os.WriteFile(img2, []byte("png2"), 0o644)

	// Valid image post with title, desc, tags.
	if err := a.Validate(platform.Draft{
		MediaType: platform.MediaImages,
		Images:    []string{img1, img2},
		Title:     "不超过20字的贴图标题",
		Desc:      "这是一段贴图描述",
		Tags:      []string{"AI", "工程笔记"},
	}); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}

	// Valid image post without title (title is optional on WeChat image posts).
	if err := a.Validate(platform.Draft{
		MediaType: platform.MediaImages,
		Images:    []string{img1},
		Desc:      "无标题贴图",
	}); err != nil {
		t.Fatalf("unexpected err for empty title: %v", err)
	}

	// Empty images rejected.
	if err := a.Validate(platform.Draft{
		MediaType: platform.MediaImages,
		Title:     "没有图",
	}); err == nil {
		t.Fatal("expected error for empty images")
	}

	// >20 images rejected.
	tooMany := make([]string, 21)
	for i := range tooMany {
		tooMany[i] = img1
	}
	if err := a.Validate(platform.Draft{
		MediaType: platform.MediaImages,
		Images:    tooMany,
	}); err == nil {
		t.Fatal("expected error for >20 images")
	}

	// Missing image file rejected.
	if err := a.Validate(platform.Draft{
		MediaType: platform.MediaImages,
		Images:    []string{filepath.Join(dir, "missing.png")},
	}); err == nil {
		t.Fatal("expected error for missing image file")
	}

	// >20 char title rejected.
	if err := a.Validate(platform.Draft{
		MediaType: platform.MediaImages,
		Images:    []string{img1},
		Title:     strings.Repeat("字", 21),
	}); err == nil {
		t.Fatal("expected error for >20 char image-post title")
	}

	// >1000 char desc rejected.
	if err := a.Validate(platform.Draft{
		MediaType: platform.MediaImages,
		Images:    []string{img1},
		Desc:      strings.Repeat("文", 1001),
	}); err == nil {
		t.Fatal("expected error for >1000 char image-post desc")
	}
}

func TestPublishImagePostEndToEndMockDOM(t *testing.T) {
	var verified struct {
		FileCount   int      `json:"file_count"`
		Files       []string `json:"files"`
		Title       string   `json:"title"`
		Desc        string   `json:"desc"`
		ContentLink string   `json:"content_link"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/verify" {
			_ = json.NewDecoder(r.Body).Decode(&verified)
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html>
<html><body>
  <div class="pop-opr__group pop-opr__group-select-image">
    <div class="weui-desktop-upload">
      <div class="js_upload_btn_container">
        <input id="picUpload" type="file" multiple accept="image/bmp, image/png, image/jpeg" onchange="
          const names = Array.from(this.files).map(f => f.name);
          window.__uploadedFiles = names;
          const marker = document.getElementById('uploadMarker');
          marker.setAttribute('data-uploaded-count', String(names.length));
        " />
      </div>
    </div>
  </div>
  <div id="uploadMarker" data-uploaded-count="0"></div>
  <div class="title-editor__input">
    <div class="ProseMirror" contenteditable="true" placeholder="请在这里输入标题"></div>
  </div>
  <div id="guide_words_main">
    <div class="share-text__input">
      <div class="ProseMirror" contenteditable="true"></div>
    </div>
  </div>
  <div id="js_btm-card-link_switch">
    <div id="js_btm-card-link_wording" onclick="document.getElementById('linkMenu').style.display='block'">支持添加内容链接、小程序、小店商品</div>
  </div>
  <div id="linkMenu" class="btm-card-link_list" style="display:none;">
    <div class="btm-card-link_item" onclick="document.getElementById('linkMenu').style.display='none'; document.getElementById('linkDialog').style.display='block';">内容链接</div>
  </div>
  <div id="linkDialog" class="weui-desktop-dialog" style="display:none;">
    <label onclick="document.getElementById('tabPublished').style.display='block'; document.getElementById('tabURL').style.display='none';">已发表内容</label>
    <label onclick="document.getElementById('tabPublished').style.display='none'; document.getElementById('tabURL').style.display='block';">输入链接</label>
    <div id="tabPublished">
      <input type="text" placeholder="输入标题搜索已发表内容" />
      <label class="article_item" onclick="window.__selectedLink='为什么你写的 Skill 总爱打补丁？'">
        <input type="radio" name="art" /> 为什么你写的 Skill 总爱打补丁？
      </label>
    </div>
    <div id="tabURL" style="display:none;">
      <input id="linkUrlInput" type="text" placeholder="请输入公众号文章链接" oninput="window.__selectedLink=this.value" />
    </div>
    <button class="weui-desktop-btn_primary" onclick="
      const urlIn = document.getElementById('linkUrlInput');
      if (document.getElementById('tabURL').style.display !== 'none' && urlIn.value) {
        window.__selectedLink = urlIn.value;
      }
      window.__boundContentLink = window.__selectedLink || '';
      document.getElementById('linkDialog').style.display='none';
    ">完成</button>
  </div>
  <span id="js_submit"><button onclick="
    const t = document.querySelector('.title-editor__input .ProseMirror').innerText.trim();
    const d = document.querySelector('#guide_words_main .share-text__input .ProseMirror').innerText.trim();
    fetch('/verify', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({
        file_count: (window.__uploadedFiles || []).length,
        files: window.__uploadedFiles || [],
        title: t,
        desc: d,
        content_link: window.__boundContentLink || ''
      })
    });
    document.getElementById('toast').innerText = '已保存';
  ">保存为草稿</button></span>
  <div id="toast"></div>
</body></html>`))
	}))
	defer srv.Close()

	dir := t.TempDir()
	img1 := filepath.Join(dir, "slide-01.png")
	img2 := filepath.Join(dir, "slide-02.png")
	_ = os.WriteFile(img1, []byte("fakepng1"), 0o644)
	_ = os.WriteFile(img2, []byte("fakepng2"), 0o644)

	a := &Adapter{
		ImagePostURLOverride: srv.URL,
	}
	acc := platform.Account{
		Platform:   platform.Wechat,
		Name:       "test",
		ProfileDir: t.TempDir(),
		Headless:   true,
		DebugDir:   t.TempDir(),
	}

	// 1. Bind content link by published article title keyword.
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	res, err := a.Publish(ctx, acc, platform.Draft{
		MediaType: platform.MediaImages,
		Images:    []string{img1, img2},
		Title:     "贴图草稿测试",
		Desc:      "第一行描述\n第二行描述",
		Tags:      []string{"AI", "效率"},
		Source:    "为什么你写的 Skill 总爱打补丁",
		Mode:      platform.ModeDraft,
	})
	if err != nil {
		t.Fatalf("image-post draft failed: %v", err)
	}
	if res.Mode != platform.ModeDraft {
		t.Fatalf("unexpected mode: %s", res.Mode)
	}
	if verified.FileCount != 2 {
		t.Fatalf("expected 2 uploaded files, got %d (%v)", verified.FileCount, verified.Files)
	}
	if verified.Title != "贴图草稿测试" {
		t.Fatalf("unexpected title: %q", verified.Title)
	}
	if !strings.Contains(verified.Desc, "第一行描述") || !strings.Contains(verified.Desc, "#AI") || !strings.Contains(verified.Desc, "#效率") {
		t.Fatalf("unexpected desc: %q", verified.Desc)
	}
	if !strings.Contains(verified.ContentLink, "为什么你写的 Skill 总爱打补丁") {
		t.Fatalf("expected bound content link by title, got %q", verified.ContentLink)
	}

	// 2. Bind content link by explicit URL.
	ctx2, cancel2 := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel2()
	_, err = a.Publish(ctx2, acc, platform.Draft{
		MediaType: platform.MediaImages,
		Images:    []string{img1},
		Title:     "链接模式测试",
		Source:    "https://mp.weixin.qq.com/s/mocked_article_123",
		Mode:      platform.ModeDraft,
	})
	if err != nil {
		t.Fatalf("image-post draft (URL link) failed: %v", err)
	}
	if verified.ContentLink != "https://mp.weixin.qq.com/s/mocked_article_123" {
		t.Fatalf("expected bound content link URL, got %q", verified.ContentLink)
	}
}

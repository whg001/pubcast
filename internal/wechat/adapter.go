package wechat

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"mime"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/input"

	"pubcast/internal/article"
	"pubcast/internal/browser"
	"pubcast/internal/platform"
)

func init() {
	platform.Register(&Adapter{})
}

type Adapter struct {
	LoginURLOverride       string
	EditorURLOverride      string
	ImagePostURLOverride   string
	UploadURLOverride      string
	PublishListURLOverride string
}

func (a *Adapter) Name() string {
	return platform.Wechat
}

func (a *Adapter) loginURL() string {
	if a.LoginURLOverride != "" {
		return a.LoginURLOverride
	}
	return LoginURL
}

func extractToken(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(u.Query().Get("token"))
}

func (a *Adapter) Login(ctx context.Context, acc platform.Account) error {
	sess, err := browser.Open(ctx, browser.Options{
		ProfileDir: acc.ProfileDir,
		CDPURL:     acc.CDPURL,
		Headless:   false,
		Proxy:      acc.Proxy,
		DebugDir:   acc.DebugDir,
	})
	if err != nil {
		return err
	}
	defer sess.Close()

	page, err := sess.NewPage(a.loginURL())
	if err != nil {
		return err
	}
	defer page.Close()

	if err := browser.WaitHumanIntervention(ctx, "请在打开的浏览器中使用手机微信扫码登录微信公众号平台", func() bool {
		info, err := page.Info()
		if err != nil {
			return false
		}
		return extractToken(info.URL) != ""
	}, 5*time.Minute); err != nil {
		return err
	}
	browser.HumanDelay(1500, 2200)
	return nil
}

func (a *Adapter) CheckAuth(ctx context.Context, acc platform.Account) (*platform.AuthStatus, error) {
	status := &platform.AuthStatus{
		Platform: platform.Wechat,
		Account:  acc.Name,
	}
	if acc.CDPURL == "" {
		if _, err := os.Stat(acc.ProfileDir); err != nil {
			status.Detail = "尚未登录，请先运行 pubcast login --platform wechat"
			return status, nil
		}
	}

	sess, err := browser.Open(ctx, browser.Options{
		ProfileDir: acc.ProfileDir,
		CDPURL:     acc.CDPURL,
		Headless:   true,
		Proxy:      acc.Proxy,
		DebugDir:   acc.DebugDir,
	})
	if err != nil {
		status.Detail = err.Error()
		return status, nil
	}
	defer sess.Close()

	page, err := sess.NewPage(a.loginURL())
	if err != nil {
		status.Detail = err.Error()
		return status, nil
	}
	defer page.Close()

	browser.HumanDelay(1800, 2500)
	info, err := page.Info()
	if err != nil {
		status.Detail = err.Error()
		return status, nil
	}
	if extractToken(info.URL) == "" {
		status.Detail = "微信公众号登录态已过期，请重新运行 pubcast login --platform wechat"
		return status, nil
	}

	status.LoggedIn = true
	if el, err := browser.FindFirst(page, 3*time.Second, Selectors.AccountName...); err == nil {
		if txt, err := el.Text(); err == nil {
			status.AccountName = strings.TrimSpace(txt)
		}
	}
	return status, nil
}

func resolveMediaType(draft platform.Draft) platform.MediaType {
	if draft.MediaType != "" {
		return draft.MediaType
	}
	if len(draft.Images) > 0 && draft.ArticlePath == "" && strings.TrimSpace(draft.ContentMarkdown) == "" && strings.TrimSpace(draft.ContentHTML) == "" {
		return platform.MediaImages
	}
	return platform.MediaArticle
}

func buildImagePostDesc(draft platform.Draft) string {
	base := strings.TrimSpace(draft.Desc)
	if base == "" {
		base = strings.TrimSpace(draft.Digest)
	}
	if len(draft.Tags) == 0 {
		return base
	}
	var extra []string
	for _, t := range draft.Tags {
		t = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(t), "#"))
		if t == "" {
			continue
		}
		tagStr := "#" + t
		if !strings.Contains(base, tagStr) {
			extra = append(extra, tagStr)
		}
	}
	if len(extra) == 0 {
		return base
	}
	if base == "" {
		return strings.Join(extra, " ")
	}
	return base + "\n" + strings.Join(extra, " ")
}

func (a *Adapter) Validate(draft platform.Draft) error {
	mediaType := resolveMediaType(draft)
	switch mediaType {
	case platform.MediaImages:
		if len(draft.Images) == 0 {
			return fmt.Errorf("微信公众号贴图至少需要 1 张图片")
		}
		if len(draft.Images) > 20 {
			return fmt.Errorf("微信公众号贴图最多支持 20 张图片 (当前 %d 张)", len(draft.Images))
		}
		for _, img := range draft.Images {
			if _, err := os.Stat(img); err != nil {
				return fmt.Errorf("贴图图片不存在 (%s): %w", img, err)
			}
		}
		if n := len([]rune(strings.TrimSpace(draft.Title))); n > 20 {
			return fmt.Errorf("微信公众号贴图标题不能超过 20 字 (当前 %d 字)", n)
		}
		if desc := buildImagePostDesc(draft); len([]rune(desc)) > 1000 {
			return fmt.Errorf("微信公众号贴图描述不能超过 1000 字 (当前 %d 字)", len([]rune(desc)))
		}
	case platform.MediaArticle:
		hasContent := draft.ArticlePath != "" || strings.TrimSpace(draft.ContentMarkdown) != "" || strings.TrimSpace(draft.ContentHTML) != ""
		if !hasContent {
			return fmt.Errorf("微信公众号文章必须提供 article_path、content_markdown 或 content_html")
		}
		if draft.ArticlePath != "" {
			if _, err := os.Stat(draft.ArticlePath); err != nil {
				return fmt.Errorf("文章文件不存在 (%s): %w", draft.ArticlePath, err)
			}
		}
		if strings.TrimSpace(draft.Title) == "" {
			return fmt.Errorf("微信公众号文章标题不能为空")
		}
		if n := len([]rune(draft.Title)); n > 64 {
			return fmt.Errorf("微信公众号标题不能超过 64 字 (当前 %d 字)", n)
		}
		if n := len([]rune(draft.Author)); n > 16 {
			return fmt.Errorf("微信公众号作者名不能超过 16 字 (当前 %d 字)", n)
		}
		if n := len([]rune(draft.Digest)); n > 120 {
			return fmt.Errorf("微信公众号摘要不能超过 120 字 (当前 %d 字)", n)
		}
		if draft.CoverPath != "" {
			if _, err := os.Stat(draft.CoverPath); err != nil {
				return fmt.Errorf("封面图片不存在 (%s): %w", draft.CoverPath, err)
			}
		}
	default:
		return fmt.Errorf("微信公众号仅支持文章(article)与贴图(images)发布，当前媒体类型为 %s", mediaType)
	}
	if draft.Mode == platform.ModeSchedule {
		if draft.ScheduleTime == nil {
			return fmt.Errorf("定时发表模式必须指定 schedule_time / dtime")
		}
		now := time.Now()
		if draft.ScheduleTime.Before(now.Add(5 * time.Minute)) {
			return fmt.Errorf("微信公众号定时发表时间需至少晚于当前时间 5 分钟")
		}
		if draft.ScheduleTime.After(now.Add(7 * 24 * time.Hour)) {
			return fmt.Errorf("微信公众号定时发表时间不能超过 7 天")
		}
	}
	return nil
}

func (a *Adapter) Publish(ctx context.Context, acc platform.Account, draft platform.Draft) (*platform.PublishResult, error) {
	mediaType := resolveMediaType(draft)
	draft.MediaType = mediaType

	var (
		prepared    platform.Draft
		bodyHTML    string
		localImages []string
		err         error
	)
	if mediaType == platform.MediaImages {
		prepared = draft
	} else {
		prepared, bodyHTML, localImages, err = prepareArticleDraft(draft)
		if err != nil {
			return nil, err
		}
	}
	if err := a.Validate(prepared); err != nil {
		return nil, err
	}
	mode := prepared.Mode
	if mode == "" {
		mode = platform.ModePublish
	}

	sess, err := browser.Open(ctx, browser.Options{
		ProfileDir: acc.ProfileDir,
		CDPURL:     acc.CDPURL,
		Headless:   acc.Headless,
		Proxy:      acc.Proxy,
		DebugDir:   acc.DebugDir,
		SlowMotion: 80 * time.Millisecond,
	})
	if err != nil {
		return nil, err
	}
	defer sess.Close()

	res := &platform.PublishResult{
		Platform: platform.Wechat,
		Account:  acc.Name,
		Mode:     mode,
	}

	var page *rod.Page
	fail := func(step string, err error) (*platform.PublishResult, error) {
		res.DebugScreenshot = sess.CaptureDebug(page, "wechat_"+step)
		return res, fmt.Errorf("微信公众号[%s]失败: %w (现场截图: %s)", step, err, res.DebugScreenshot)
	}

	var token string
	overrideURL := a.EditorURLOverride
	if mediaType == platform.MediaImages && a.ImagePostURLOverride != "" {
		overrideURL = a.ImagePostURLOverride
	}
	if overrideURL != "" {
		token = "test_token"
		page, err = sess.NewPage(overrideURL)
		if err != nil {
			return nil, err
		}
		defer page.Close()
	} else {
		page, err = sess.NewPage(a.loginURL())
		if err != nil {
			return nil, err
		}
		defer page.Close()
		browser.HumanDelay(1200, 2000)

		if info, err := page.Info(); err == nil {
			token = extractToken(info.URL)
		}
		if token == "" {
			// If "微信快捷登录" button is visible (in main page or open.weixin.qq.com iframe), click it automatically.
			clickedQuick := clickVisibleButtonByText(page, 2*time.Second, "微信快捷登录")
			if !clickedQuick {
				if iframeEl, err := page.Timeout(3 * time.Second).Element(`iframe[src*="open.weixin.qq.com/connect/qrconnect"]`); err == nil && iframeEl != nil {
					if frame, err := iframeEl.Frame(); err == nil && frame != nil {
						clickedQuick = clickVisibleButtonByText(frame, 3*time.Second, "微信快捷登录")
					}
				}
			}
			if clickedQuick {
				log.Printf("[wechat] 检测到微信快捷登录按钮，已自动点击并等待跳转...")
				accountPicked := false
				deadline := time.Now().Add(30 * time.Second)
				for time.Now().Before(deadline) {
					if info, err := page.Info(); err == nil {
						if t := extractToken(info.URL); t != "" {
							token = t
							break
						}
					}
					if !accountPicked {
						if picked, err := page.Timeout(2 * time.Second).Eval(`() => {
							const sections = document.querySelectorAll('.switch-account-dialog_section');
							for (const sec of sections) {
								const title = sec.querySelector('.switch-account-dialog_section-title');
								if (title && (title.textContent || '').trim() === '公众号') {
									const item = sec.querySelector('.section-item');
									if (item) {
										item.click();
										return (item.innerText || '').trim();
									}
								}
							}
							return '';
						}`); err == nil && picked != nil && picked.Value.Str() != "" {
							accountPicked = true
							log.Printf("[wechat] 已自动选择公众号账号: %s", picked.Value.Str())
						}
					}
					time.Sleep(500 * time.Millisecond)
				}
			}
		}
		if token == "" {
			if acc.Headless && acc.CDPURL == "" {
				return fail("auth", fmt.Errorf("未登录微信公众号，请先运行 pubcast login --platform wechat"))
			}
			if err := browser.WaitHumanIntervention(ctx, "微信公众号登录已失效，请在浏览器扫码登录", func() bool {
				info, err := page.Info()
				if err != nil {
					return false
				}
				t := extractToken(info.URL)
				if t != "" {
					token = t
					return true
				}
				return false
			}, 5*time.Minute); err != nil {
				return fail("auth", err)
			}
		}

		editorURLFmt := NewArticleURLFmt
		if mediaType == platform.MediaImages {
			editorURLFmt = NewImagePostURLFmt
		}
		editorURL := fmt.Sprintf(editorURLFmt, url.QueryEscape(token))
		if err := page.Timeout(30 * time.Second).Navigate(editorURL); err != nil {
			return fail("open_editor", err)
		}
		_ = page.Timeout(15 * time.Second).WaitLoad()
	}

	browser.HumanDelay(800, 1400)

	if mediaType == platform.MediaImages {
		if err := fillImagePost(page, prepared); err != nil {
			return fail("fill_image_post", err)
		}
		if src := strings.TrimSpace(prepared.Source); src != "" {
			log.Printf("[wechat] 绑定贴图内容链接: %s", src)
			if err := attachImagePostContentLink(page, src); err != nil {
				log.Printf("[wechat] 贴图内容链接绑定失败（继续流程）: %v", err)
			}
		}
	} else {
		// Upload local inline images to WeChat image CDN and rewrite src attributes.
		if len(localImages) > 0 {
			uploaded := make(map[string]string, len(localImages))
			for _, imgPath := range localImages {
				if _, statErr := os.Stat(imgPath); statErr != nil {
					log.Printf("[wechat] 本地图片不存在，跳过上传: %s", imgPath)
					continue
				}
				cdnURL, upErr := uploadInlineImage(page, token, imgPath, a.UploadURLOverride)
				if upErr != nil {
					log.Printf("[wechat] 上传正文图片失败 (%s): %v", imgPath, upErr)
					continue
				}
				if cdnURL != "" {
					log.Printf("[wechat] 正文图片上传成功: %s -> %s", filepath.Base(imgPath), cdnURL)
					uploaded[imgPath] = cdnURL
				}
			}
			bodyHTML = article.ReplaceLocalImages(bodyHTML, uploaded)
		}

		// 1. Fill Title (supports both 2026 ProseMirror title overlay and legacy textarea#title).
		log.Printf("[wechat] 1/5 查找并填写标题...")
		if err := fillTitle(page, prepared.Title); err != nil {
			return fail("fill_title", err)
		}
		browser.HumanDelay(300, 600)

		// 2. Fill Author (optional).
		if prepared.Author != "" {
			log.Printf("[wechat] 2/5 填写作者...")
			if authorEl, err := browser.FindFirst(page, 4*time.Second, Selectors.AuthorInput...); err == nil {
				_ = authorEl.Timeout(8 * time.Second).SelectAllText()
				_ = authorEl.Timeout(8 * time.Second).Input(prepared.Author)
				browser.HumanDelay(250, 500)
			}
		}

		// 3. Inject rich-text HTML into editor (UEditor -> Clipboard paste -> execCommand -> innerHTML).
		log.Printf("[wechat] 3/5 写入正文富文本 (%d bytes)...", len(bodyHTML))
		if err := fillRichTextContent(page, bodyHTML); err != nil {
			return fail("fill_content", err)
		}
		browser.HumanDelay(500, 900)

		// 4. Fill Digest (optional).
		if prepared.Digest != "" {
			log.Printf("[wechat] 4/5 填写摘要...")
			if digestEl, err := browser.FindFirst(page, 4*time.Second, Selectors.DigestInput...); err == nil {
				_ = digestEl.Timeout(8 * time.Second).SelectAllText()
				_ = digestEl.Timeout(8 * time.Second).Input(prepared.Digest)
				browser.HumanDelay(250, 500)
			}
		}

		// 5. Upload Cover (optional).
		if prepared.CoverPath != "" {
			log.Printf("[wechat] 5/5 上传封面...")
			if err := uploadCover(page, prepared.CoverPath); err != nil {
				log.Printf("[wechat] 封面上传失败（继续流程）: %v", err)
			}
		}

		// 6. Optional metadata toggles (best-effort; personal unverified accounts may lack some fields).
		if prepared.Original {
			tryOriginalDeclaration(page)
		}
		if strings.HasPrefix(prepared.Source, "http://") || strings.HasPrefix(prepared.Source, "https://") {
			tryFillSourceLink(page, prepared.Source)
		}
	}

	if prepared.CollectionName != "" {
		trySelectCollection(page, prepared.CollectionName)
	}
	if prepared.AIGenerated {
		if el, err := browser.FindFirst(page, 2*time.Second, Selectors.AIGeneratedOpt...); err == nil {
			_ = browser.SafeClick(el, 2*time.Second)
		}
	}

	// 7. Submit according to Mode.
	log.Printf("[wechat] 准备提交%s (mode=%s)...", map[platform.MediaType]string{platform.MediaImages: "贴图", platform.MediaArticle: "文章"}[mediaType], mode)
	switch mode {
	case platform.ModeDraft:
		btn, err := browser.FindFirst(page, 10*time.Second, Selectors.SubmitDraft...)
		if err != nil {
			return fail("find_draft_btn", err)
		}
		if err := browser.SafeClick(btn, 8*time.Second); err != nil {
			return fail("click_draft_btn", err)
		}
		if err := waitDraftSaved(page, 20*time.Second); err != nil {
			return fail("confirm_draft", err)
		}
	case platform.ModeSchedule:
		if err := saveDraftBestEffort(page); err != nil {
			log.Printf("[wechat] 定时发表前预存草稿跳过: %v", err)
		}
		if err := openPublishAndConfirm(ctx, page, acc, prepared, true); err != nil {
			return fail("schedule", err)
		}
	default:
		if err := saveDraftBestEffort(page); err != nil {
			log.Printf("[wechat] 发表前预存草稿跳过: %v", err)
		}
		if err := openPublishAndConfirm(ctx, page, acc, prepared, false); err != nil {
			return fail("publish", err)
		}
	}

	if info, err := page.Info(); err == nil {
		res.URL = info.URL
	}
	return res, nil
}

func fillTitle(page *rod.Page, title string) error {
	titleEl, err := browser.FindFirst(page, 20*time.Second, Selectors.TitleInput...)
	if err != nil {
		return fmt.Errorf("未找到标题输入框: %w", err)
	}
	isCE, _ := titleEl.Timeout(3 * time.Second).Eval(`() => this.isContentEditable === true`)
	if isCE != nil && isCE.Value.Bool() {
		_ = browser.SafeClick(titleEl, 5*time.Second)
		browser.HumanDelay(150, 300)
		if _, err := titleEl.Timeout(8 * time.Second).Eval(`(val) => {
			this.focus();
			document.execCommand('selectAll', false, null);
			document.execCommand('insertText', false, val);
		}`, title); err != nil {
			return err
		}
		return nil
	}
	if err := titleEl.Timeout(10 * time.Second).SelectAllText(); err == nil {
		return titleEl.Timeout(10 * time.Second).Input(title)
	}
	return titleEl.Timeout(10 * time.Second).Input(title)
}

func fillImagePost(page *rod.Page, draft platform.Draft) error {
	// 1. Batch upload images (1..20).
	log.Printf("[wechat] 1/3 上传贴图图片 (%d 张)...", len(draft.Images))
	fileIn, err := browser.FindFirst(page, 15*time.Second, Selectors.ImagePostFileInput...)
	if err != nil {
		return fmt.Errorf("未找到贴图上传文件框: %w", err)
	}
	if err := fileIn.Timeout(30 * time.Second).SetFiles(draft.Images); err != nil {
		return fmt.Errorf("提交贴图文件失败: %w", err)
	}
	if err := waitImagePostUploads(page, len(draft.Images), 60*time.Second); err != nil {
		log.Printf("[wechat] 等待贴图上传确认超时，继续后续填写: %v", err)
	}
	browser.HumanDelay(600, 1100)

	// 2. Fill Title (optional on image-post, <= 20 chars).
	if title := strings.TrimSpace(draft.Title); title != "" {
		log.Printf("[wechat] 2/3 填写贴图标题...")
		if err := fillTitle(page, title); err != nil {
			return fmt.Errorf("填写贴图标题失败: %w", err)
		}
		browser.HumanDelay(300, 600)
	}

	// 3. Fill plain-text description (optional, <= 1000 chars, with #tags appended).
	if desc := buildImagePostDesc(draft); desc != "" {
		log.Printf("[wechat] 3/3 填写贴图描述 (%d 字)...", len([]rune(desc)))
		if err := fillImagePostDesc(page, desc); err != nil {
			return fmt.Errorf("填写贴图描述失败: %w", err)
		}
		browser.HumanDelay(400, 800)
	}
	return nil
}

func waitImagePostUploads(page *rod.Page, expected int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	stableSince := time.Time{}
	for time.Now().Before(deadline) {
		res, err := page.Timeout(3 * time.Second).Eval(`() => {
			const isVisible = (el) => {
				if (!el) return false;
				const st = getComputedStyle(el);
				if (st.display === 'none' || st.visibility === 'hidden' || parseFloat(st.opacity) === 0) return false;
				const r = el.getBoundingClientRect();
				return r.width > 0 && r.height > 0;
			};
			// Count uploaded thumbnails in the image-post editor area (supports mmbiz CDN, background-image, or mock data attribute).
			let count = 0;
			const mockMarker = document.querySelector('[data-uploaded-count]');
			if (mockMarker) {
				count = parseInt(mockMarker.getAttribute('data-uploaded-count') || '0', 10) || 0;
			} else {
				const seen = new Set();
				const selectorItems = document.querySelectorAll('.image-selector__bottom-list-item[style*="mmbiz.qpic.cn"], .image-selector__bottom-list-item[style*="blob:"]');
				for (const el of selectorItems) {
					if (isVisible(el)) seen.add(el);
				}
				if (seen.size === 0) {
					const imgs = document.querySelectorAll('.share-image__item img, .pic_item img, .upload_pic_item img, .weui-desktop-upload__item img, img[src*="mmbiz.qpic.cn"]');
					for (const img of imgs) {
						if (!isVisible(img)) continue;
						const src = img.getAttribute('src') || '';
						if (src && !src.includes('avatar') && !src.includes('headimg')) {
							seen.add(img);
						}
					}
					const bgItems = document.querySelectorAll('.share-image__item [style*="mmbiz.qpic.cn"], .pic_item [style*="mmbiz.qpic.cn"], [class*="image_item"][style*="mmbiz.qpic.cn"], [class*="img_item"][style*="mmbiz.qpic.cn"]');
					for (const el of bgItems) {
						if (isVisible(el)) seen.add(el);
					}
				}
				count = seen.size;
			}
			const loadingEls = document.querySelectorAll('.weui-desktop-upload__loading, [class*="uploading"], [class*="upload-loading"]');
			let loading = false;
			for (const el of loadingEls) {
				if (isVisible(el)) { loading = true; break; }
			}
			return { count, loading };
		}`)
		if err == nil && res != nil {
			count := res.Value.Get("count").Int()
			loading := res.Value.Get("loading").Bool()
			if count >= expected && !loading {
				if stableSince.IsZero() {
					stableSince = time.Now()
				}
				if time.Since(stableSince) >= 1200*time.Millisecond {
					log.Printf("[wechat] 贴图图片上传就绪: %d/%d", count, expected)
					return nil
				}
			} else {
				stableSince = time.Time{}
			}
		}
		time.Sleep(400 * time.Millisecond)
	}
	return fmt.Errorf("超时(%s)未检测到 %d 张贴图全部上传完成", timeout, expected)
}

func fillImagePostDesc(page *rod.Page, desc string) error {
	el, err := browser.FindFirst(page, 12*time.Second, Selectors.ImagePostDescInput...)
	if err != nil {
		return err
	}
	isCE, _ := el.Timeout(3 * time.Second).Eval(`() => this.isContentEditable === true`)
	if isCE != nil && isCE.Value.Bool() {
		_ = browser.SafeClick(el, 5*time.Second)
		browser.HumanDelay(150, 300)
		_, err := el.Timeout(8 * time.Second).Eval(`(val) => {
			this.focus();
			document.execCommand('selectAll', false, null);
			// Layer 1: Synthetic ClipboardEvent('paste') with text/plain preserves newlines as ProseMirror paragraphs.
			try {
				const dt = new DataTransfer();
				dt.setData('text/plain', val);
				const evt = new ClipboardEvent('paste', {
					bubbles: true,
					cancelable: true,
					clipboardData: dt
				});
				this.dispatchEvent(evt);
			} catch (e) {}

			// Layer 2: Line-by-line insertText + insertParagraph fallback if paste was not handled.
			if ((this.innerText || '').trim().length === 0) {
				const lines = val.split('\n');
				for (let i = 0; i < lines.length; i++) {
					if (lines[i].length > 0) {
						document.execCommand('insertText', false, lines[i]);
					}
					if (i < lines.length - 1) {
						document.execCommand('insertParagraph', false, null);
					}
				}
			}

			// Layer 3: Final fallback.
			if ((this.innerText || '').trim().length === 0) {
				this.innerText = val;
				this.dispatchEvent(new Event('input', { bubbles: true }));
				this.dispatchEvent(new Event('change', { bubbles: true }));
			}
		}`, desc)
		return err
	}
	if err := el.Timeout(10 * time.Second).SelectAllText(); err == nil {
		return el.Timeout(10 * time.Second).Input(desc)
	}
	return el.Timeout(10 * time.Second).Input(desc)
}

func attachImagePostContentLink(page *rod.Page, source string) error {
	source = strings.TrimSpace(source)
	if source == "" {
		return nil
	}

	// 1. Click bottom "链接 -> 支持添加内容链接、小程序、小店商品" trigger to open dropdown.
	trigger, err := browser.FindFirst(page, 6*time.Second, Selectors.ContentLinkTrigger...)
	if err != nil {
		return fmt.Errorf("未找到底部内容链接入口: %w", err)
	}
	if err := browser.SafeClick(trigger, 5*time.Second); err != nil {
		return fmt.Errorf("点击内容链接入口失败: %w", err)
	}
	browser.HumanDelay(500, 900)

	// 2. Click "内容链接" menu item in the popup list.
	menuRes, err := page.Timeout(5 * time.Second).Eval(`() => {
		const isVis = (el) => {
			if (!el) return false;
			const st = getComputedStyle(el);
			const r = el.getBoundingClientRect();
			return st.display !== 'none' && st.visibility !== 'hidden' && r.width > 0 && r.height > 0;
		};
		const candidates = document.querySelectorAll('.btm-card-link_item, li, div, span, a, button');
		let target = null;
		for (const el of candidates) {
			if (!isVis(el)) continue;
			if ((el.innerText || '').trim() === '内容链接') {
				target = el;
			}
		}
		if (!target) return false;
		target.click();
		return true;
	}`)
	if err != nil || menuRes == nil || !menuRes.Value.Bool() {
		return fmt.Errorf("未找到或无法点击「内容链接」菜单项")
	}
	browser.HumanDelay(900, 1400)

	isURL := strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://")
	if isURL {
		// 3a. Switch to "输入链接" tab inside visible dialog and input URL.
		switched, err := page.Timeout(5 * time.Second).Eval(`() => {
			const isVis = (el) => {
				if (!el) return false;
				const st = getComputedStyle(el);
				const r = el.getBoundingClientRect();
				return st.display !== 'none' && st.visibility !== 'hidden' && r.width > 0 && r.height > 0;
			};
			const d = Array.from(document.querySelectorAll('.weui-desktop-dialog')).find(isVis);
			if (!d) return false;
			const labels = d.querySelectorAll('label, span, div');
			for (const el of labels) {
				if (!isVis(el)) continue;
				if ((el.innerText || '').trim() === '输入链接') {
					el.click();
					return true;
				}
			}
			return false;
		}`)
		if err != nil || switched == nil || !switched.Value.Bool() {
			return fmt.Errorf("未能在超链接弹窗切换到「输入链接」")
		}
		browser.HumanDelay(500, 900)

		urlIn, err := findVisibleDialogInput(page, 5*time.Second)
		if err != nil {
			return fmt.Errorf("未找到超链接 URL 输入框: %w", err)
		}
		_ = urlIn.Timeout(6 * time.Second).SelectAllText()
		if err := urlIn.Timeout(6 * time.Second).Input(source); err != nil {
			return fmt.Errorf("填写内容链接 URL 失败: %w", err)
		}
		browser.HumanDelay(400, 700)
	} else {
		// 3b. Search/select published article by title keyword in "已发表内容".
		pickArticle := func() bool {
			picked, err := page.Timeout(4 * time.Second).Eval(`(kw) => {
				const isVis = (el) => {
					if (!el) return false;
					const st = getComputedStyle(el);
					const r = el.getBoundingClientRect();
					return st.display !== 'none' && st.visibility !== 'hidden' && r.width > 0 && r.height > 0;
				};
				const d = Array.from(document.querySelectorAll('.weui-desktop-dialog')).find(isVis);
				if (!d) return '';
				const norm = (s) => (s || '').trim().toLowerCase();
				const target = norm(kw);
				// Look for selectable article rows/labels inside the dialog.
				const rows = Array.from(d.querySelectorAll('label, li, [class*="appmsg"], [class*="article"], [class*="list__item"], [class*="item"]')).filter(isVis);
				let best = null;
				for (const r of rows) {
					const txt = norm(r.innerText);
					if (!txt || txt.length > 200) continue;
					if (txt.includes(target)) {
						// Prefer the innermost row that contains a radio or is a list item/label.
						if (!best || r.contains(best) === false) {
							best = r;
						}
					}
				}
				if (!best) return '';
				const radio = best.querySelector('input[type="radio"], .weui-desktop-icon-radio');
				if (radio) {
					radio.click();
				} else {
					best.click();
				}
				return (best.innerText || '').trim().slice(0, 60);
			}`, source)
			if err == nil && picked != nil && picked.Value.Str() != "" {
				log.Printf("[wechat] 已选中已发表内容链接: %s", picked.Value.Str())
				return true
			}
			return false
		}

		if !pickArticle() {
			// Use search box inside visible dialog to query by title keyword.
			if searchIn, err := findVisibleDialogInput(page, 4*time.Second); err == nil && searchIn != nil {
				_ = searchIn.Timeout(6 * time.Second).SelectAllText()
				_ = searchIn.Timeout(6 * time.Second).Input(source)
				_ = page.Keyboard.Press(input.Enter)
				_, _ = page.Timeout(3 * time.Second).Eval(`() => {
					const isVis = (el) => {
						if (!el) return false;
						const st = getComputedStyle(el);
						const r = el.getBoundingClientRect();
						return st.display !== 'none' && st.visibility !== 'hidden' && r.width > 0 && r.height > 0;
					};
					const d = Array.from(document.querySelectorAll('.weui-desktop-dialog')).find(isVis);
					const btn = d && d.querySelector('.weui-desktop-search__btn');
					if (btn) btn.click();
				}`)
				browser.HumanDelay(1200, 1800)
			}
			if !pickArticle() {
				return fmt.Errorf("未在已发表内容中找到匹配 %q 的文章", source)
			}
		}
		browser.HumanDelay(400, 700)
	}

	// 4. Confirm dialog ("完成" / "确定").
	if !clickEnabledDialogButton(page, 8*time.Second, "完成", "确定", "确认") {
		return fmt.Errorf("未找到或未能点击内容链接弹窗「完成」按钮")
	}
	browser.HumanDelay(500, 900)
	log.Printf("[wechat] 贴图内容链接绑定完成")
	return nil
}

func findVisibleDialogInput(page *rod.Page, timeout time.Duration) (*rod.Element, error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		els, err := page.Timeout(2 * time.Second).Elements(`.weui-desktop-dialog input[type="text"], .weui-desktop-dialog input:not([type])`)
		if err == nil {
			for _, el := range els {
				vis, _ := el.Timeout(1 * time.Second).Eval(`() => {
					const d = this.closest('.weui-desktop-dialog');
					if (!d) return false;
					const dst = getComputedStyle(d);
					const dr = d.getBoundingClientRect();
					if (dst.display === 'none' || dst.visibility === 'hidden' || dr.width === 0 || dr.height === 0) return false;
					const st = getComputedStyle(this);
					const r = this.getBoundingClientRect();
					return st.display !== 'none' && st.visibility !== 'hidden' && r.width > 0 && r.height > 0;
				}`)
				if vis != nil && vis.Value.Bool() {
					return el.CancelTimeout(), nil
				}
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	return nil, fmt.Errorf("超时(%s)未找到可见弹窗文本输入框", timeout)
}

func prepareArticleDraft(draft platform.Draft) (platform.Draft, string, []string, error) {
	if draft.MediaType == "" {
		draft.MediaType = platform.MediaArticle
	}
	if draft.ContentHTML != "" {
		return draft, draft.ContentHTML, nil, nil
	}
	if draft.ArticlePath != "" {
		art, err := article.ParseFile(draft.ArticlePath)
		if err != nil {
			return draft, "", nil, err
		}
		if draft.Title == "" {
			draft.Title = art.Meta.Title
		}
		if draft.Author == "" {
			draft.Author = art.Meta.Author
		}
		if draft.Source == "" {
			draft.Source = art.Meta.Source
		}
		if draft.Digest == "" {
			draft.Digest = art.Meta.Digest
		}
		if draft.CoverPath == "" {
			draft.CoverPath = art.Meta.Cover
		}
		if !draft.Original && art.Meta.Original {
			draft.Original = true
		}
		if len(draft.Tags) == 0 && len(art.Meta.Tags) > 0 {
			draft.Tags = art.Meta.Tags
		}

		// Re-render if a non-default theme or overridden source URL is requested on a Markdown file.
		ext := strings.ToLower(filepath.Ext(draft.ArticlePath))
		if ext == ".html" || ext == ".htm" {
			return draft, art.HTML, art.LocalImages, nil
		}
		if draft.Theme != "" && !strings.EqualFold(draft.Theme, "default") || (draft.Source != "" && draft.Source != art.Meta.Source) {
			htmlStr, _, imgs := article.RenderMarkdown(art.Markdown, art.BaseDir, draft.Theme, draft.Source)
			return draft, htmlStr, imgs, nil
		}
		return draft, art.HTML, art.LocalImages, nil
	}
	if strings.TrimSpace(draft.ContentMarkdown) != "" {
		htmlStr, plain, imgs := article.RenderMarkdown(draft.ContentMarkdown, "", draft.Theme, draft.Source)
		if draft.Digest == "" && plain != "" {
			r := []rune(strings.Join(strings.Fields(plain), " "))
			if len(r) > 110 {
				draft.Digest = strings.TrimSpace(string(r[:110])) + "…"
			} else {
				draft.Digest = string(r)
			}
		}
		if draft.CoverPath == "" && len(imgs) > 0 {
			draft.CoverPath = imgs[0]
		}
		return draft, htmlStr, imgs, nil
	}
	return draft, "", nil, nil
}

func uploadInlineImage(page *rod.Page, token, imgPath, uploadOverride string) (string, error) {
	data, err := os.ReadFile(imgPath)
	if err != nil {
		return "", err
	}
	b64 := base64.StdEncoding.EncodeToString(data)
	mimeType := mime.TypeByExtension(strings.ToLower(filepath.Ext(imgPath)))
	if mimeType == "" {
		mimeType = "image/png"
	}
	filename := filepath.Base(imgPath)

	targetURL := uploadOverride
	if targetURL == "" {
		targetURL = fmt.Sprintf("/cgi-bin/filetransfer?action=upload_material&f=json&scene=1&writetype=doublewrite&groupid=1&token=%s&lang=zh_CN", url.QueryEscape(token))
	}

	res, err := page.Timeout(30*time.Second).Eval(`async (targetURL, filename, mimeType, b64) => {
		const bin = atob(b64);
		const bytes = new Uint8Array(bin.length);
		for (let i = 0; i < bin.length; i++) {
			bytes[i] = bin.charCodeAt(i);
		}
		const blob = new Blob([bytes], { type: mimeType });
		const form = new FormData();
		form.append('file', blob, filename);

		let url = targetURL;
		const common = window.wx && window.wx.commonData && window.wx.commonData.data;
		if (common && !url.startsWith('http')) {
			const sep = url.includes('?') ? '&' : '?';
			const extra = [];
			if (common.ticket) extra.push('ticket=' + encodeURIComponent(common.ticket));
			if (common.ticket_id) extra.push('ticket_id=' + encodeURIComponent(common.ticket_id));
			if (common.time) extra.push('svr_time=' + encodeURIComponent(common.time));
			if (extra.length > 0) url += sep + extra.join('&');
		}

		const resp = await fetch(url, {
			method: 'POST',
			credentials: 'include',
			body: form
		});
		const text = await resp.text();
		return text;
	}`, targetURL, filename, mimeType, b64)
	if err != nil {
		return "", err
	}
	var payload struct {
		CDNURL string `json:"cdn_url"`
		URL    string `json:"url"`
		ErrMsg string `json:"errmsg"`
	}
	raw := res.Value.Str()
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return "", fmt.Errorf("解析图床返回失败: %w (%s)", err, raw)
	}
	if payload.CDNURL != "" {
		return payload.CDNURL, nil
	}
	if payload.URL != "" {
		return payload.URL, nil
	}
	return "", fmt.Errorf("图床未返回图片地址: %s", raw)
}

func fillRichTextContent(page *rod.Page, htmlStr string) error {
	// Layer 1: Legacy UEditor API if present.
	ueRes, err := page.Timeout(3*time.Second).Eval(`(html) => {
		if (window.UE && typeof window.UE.getEditor === 'function') {
			const ed = window.UE.getEditor('js_editor') || window.UE.getEditor('editor');
			if (ed && typeof ed.setContent === 'function') {
				ed.setContent(html);
				return true;
			}
		}
		return false;
	}`, htmlStr)
	if err == nil && ueRes != nil && ueRes.Value.Bool() {
		return nil
	}

	editor, err := browser.FindFirst(page, 15*time.Second, Selectors.ContentEditor...)
	if err != nil {
		return err
	}
	_ = browser.SafeClick(editor, 5*time.Second)
	browser.HumanDelay(250, 450)

	// Layer 2: Synthetic ClipboardEvent('paste') with text/html (ProseMirror native path).
	res, err := editor.Timeout(8*time.Second).Eval(`(html) => {
		this.focus();
		try {
			const dt = new DataTransfer();
			dt.setData('text/html', html);
			dt.setData('text/plain', html.replace(/<[^>]+>/g, ' ').trim());
			const evt = new ClipboardEvent('paste', {
				bubbles: true,
				cancelable: true,
				clipboardData: dt
			});
			this.dispatchEvent(evt);
		} catch (e) {}

		if ((this.innerText || '').trim().length > 0 || (this.innerHTML || '').includes('<')) {
			if (!this.innerHTML || this.innerHTML === '<p><br></p>' || this.innerHTML === '<br>') {
				try {
					document.execCommand('selectAll', false, null);
					document.execCommand('insertHTML', false, html);
				} catch (e2) {}
			}
		}

		// Layer 3: Final fallback to direct innerHTML + input/change events.
		if (!this.innerHTML || this.innerHTML === '<p><br></p>' || this.innerHTML === '<br>' || (this.innerText || '').trim().length === 0) {
			this.innerHTML = html;
			this.dispatchEvent(new Event('input', { bubbles: true }));
			this.dispatchEvent(new Event('change', { bubbles: true }));
		}
		return (this.innerHTML || '').length;
	}`, htmlStr)
	if err != nil {
		return err
	}
	if res == nil || res.Value.Int() == 0 {
		return fmt.Errorf("正文富文本注入后内容为空")
	}
	return nil
}

func clickVisibleButtonByText(page *rod.Page, timeout time.Duration, texts ...string) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		res, err := page.Timeout(3 * time.Second).Eval(`(targets) => {
			const isVisible = (el) => {
				if (!el) return false;
				const st = getComputedStyle(el);
				if (st.display === 'none' || st.visibility === 'hidden' || parseFloat(st.opacity) === 0) return false;
				const r = el.getBoundingClientRect();
				return r.width > 0 && r.height > 0;
			};
			const btns = document.querySelectorAll('button, a, div, span');
			for (const b of btns) {
				if (b.children.length > 0 && (b.tagName === 'DIV' || b.tagName === 'SPAN')) continue;
				if (!isVisible(b)) continue;
				const txt = (b.innerText || b.textContent || '').trim();
				if (targets.includes(txt)) {
					b.scrollIntoView({block: 'center'});
					b.click();
					return txt;
				}
			}
			return '';
		}`, texts)
		if err == nil && res != nil && res.Value.Str() != "" {
			return true
		}
		time.Sleep(250 * time.Millisecond)
	}
	return false
}

func clickEnabledDialogButton(page *rod.Page, timeout time.Duration, texts ...string) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		res, err := page.Timeout(3 * time.Second).Eval(`(targets) => {
			const isVisible = (el) => {
				if (!el) return false;
				const st = getComputedStyle(el);
				if (st.display === 'none' || st.visibility === 'hidden' || parseFloat(st.opacity) === 0) return false;
				const r = el.getBoundingClientRect();
				return r.width > 0 && r.height > 0;
			};
			const dialogs = document.querySelectorAll('.weui-desktop-dialog');
			for (const d of dialogs) {
				if (!isVisible(d)) continue;
				const btns = d.querySelectorAll('button, a.weui-desktop-btn');
				for (const b of btns) {
					if (!isVisible(b)) continue;
					if (b.disabled || b.classList.contains('weui-desktop-btn_disabled')) continue;
					const txt = (b.innerText || b.textContent || '').trim();
					if (targets.includes(txt)) {
						b.scrollIntoView({block: 'center'});
						b.click();
						return txt;
					}
				}
			}
			return '';
		}`, texts)
		if err == nil && res != nil && res.Value.Str() != "" {
			return true
		}
		time.Sleep(300 * time.Millisecond)
	}
	return false
}

func uploadCover(page *rod.Page, coverPath string) error {
	// 1. Open cover picker dialog via "#js_cover_area a.js_imagedialog" (or fallback trigger).
	opened := false
	if res, err := page.Timeout(3 * time.Second).Eval(`() => {
		const a = document.querySelector('#js_cover_area a.js_imagedialog');
		if (a) { a.click(); return true; }
		return false;
	}`); err == nil && res != nil && res.Value.Bool() {
		opened = true
		browser.HumanDelay(800, 1200)
	}
	if !opened {
		if trigger, err := browser.FindFirst(page, 3*time.Second, Selectors.CoverTrigger...); err == nil {
			_ = browser.SafeClick(trigger, 3*time.Second)
			browser.HumanDelay(600, 1000)
		}
	}

	// 2. Locate file input strictly inside the visible cover dialog (never global toolbar input).
	var fileIn *rod.Element
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		els, err := page.Timeout(2 * time.Second).Elements(`.weui-desktop-dialog input[type='file']`)
		if err == nil && len(els) > 0 {
			for _, el := range els {
				vis, _ := el.Timeout(1 * time.Second).Eval(`() => {
					const d = this.closest('.weui-desktop-dialog');
					if (!d) return false;
					const st = getComputedStyle(d);
					const r = d.getBoundingClientRect();
					return st.display !== 'none' && r.width > 0 && r.height > 0;
				}`)
				if vis != nil && vis.Value.Bool() {
					fileIn = el
					break
				}
			}
		}
		if fileIn != nil {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	if fileIn == nil {
		// Fallback for mock/legacy editor where file input lives inside #js_cover_area
		var err error
		fileIn, err = browser.FindFirst(page, 3*time.Second, Selectors.CoverFileInput...)
		if err != nil {
			return fmt.Errorf("未找到封面上传文件框: %w", err)
		}
	}

	if err := fileIn.Timeout(15 * time.Second).SetFiles([]string{coverPath}); err != nil {
		return err
	}
	log.Printf("[wechat] 封面文件已提交上传，等待微信素材处理并启用「下一步」...")
	browser.HumanDelay(1500, 2200)

	// 3. Wait up to 15s for "下一步" to become enabled inside the visible dialog, then click it.
	if clickEnabledDialogButton(page, 15*time.Second, "下一步") {
		log.Printf("[wechat] 已点击封面裁剪「下一步」")
		browser.HumanDelay(800, 1200)
	}
	// 4. Click "完成" / "确定" / "确认" inside the visible dialog.
	if clickEnabledDialogButton(page, 8*time.Second, "完成", "确定", "确认") {
		log.Printf("[wechat] 已确认封面裁剪「完成」")
		browser.HumanDelay(800, 1200)
	}
	return nil
}

func tryOriginalDeclaration(page *rod.Page) {
	el, err := browser.FindFirst(page, 2*time.Second, Selectors.OriginalToggle...)
	if err != nil {
		return
	}
	_ = browser.SafeClick(el, 2*time.Second)
	browser.HumanDelay(300, 600)
	if okBtn, err := browser.FindFirst(page, 2*time.Second, Selectors.OriginalConfirmBtn...); err == nil {
		_ = browser.SafeClick(okBtn, 2*time.Second)
	}
}

func tryFillSourceLink(page *rod.Page, sourceURL string) {
	if cb, err := browser.FindFirst(page, 2*time.Second, Selectors.SourceCheckbox...); err == nil {
		_ = browser.SafeClick(cb, 2*time.Second)
		browser.HumanDelay(250, 450)
	}
	if in, err := browser.FindFirst(page, 2*time.Second, Selectors.SourceInput...); err == nil {
		_ = in.SelectAllText()
		_ = in.Input(sourceURL)
		if okBtn, err := browser.FindFirst(page, 2*time.Second, Selectors.SourceConfirmBtn...); err == nil {
			_ = browser.SafeClick(okBtn, 2*time.Second)
		}
	}
}

func trySelectCollection(page *rod.Page, name string) {
	if trigger, err := browser.FindFirst(page, 2*time.Second, Selectors.CollectionTrigger...); err == nil {
		_ = browser.SafeClick(trigger, 2*time.Second)
		browser.HumanDelay(300, 500)
		if opt, err := browser.FindFirst(page, 2*time.Second,
			browser.Selector{TextTag: "span", TextRegex: name},
			browser.Selector{TextTag: "div", TextRegex: name},
		); err == nil {
			_ = browser.SafeClick(opt, 2*time.Second)
		}
	}
}

func waitDraftSaved(page *rod.Page, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		res, err := page.Timeout(3 * time.Second).Eval(`() => {
			const isVisible = (el) => {
				if (!el) return false;
				const st = getComputedStyle(el);
				if (st.display === 'none' || st.visibility === 'hidden' || parseFloat(st.opacity) === 0) return false;
				const r = el.getBoundingClientRect();
				return r.width > 0 && r.height > 0;
			};
			// 1. Check visible error toast first
			const errEls = document.querySelectorAll('.page_tips.error, .weui-desktop-tips_err, .js_error_msg, .page_msg.error');
			for (const el of errEls) {
				if (isVisible(el)) {
					const txt = (el.innerText || '').trim();
					if (txt) return { state: 'error', msg: txt };
				}
			}
			// 2. Check visible success toast
			const okEls = document.querySelectorAll('#js_save_success, #js_save_success_with_ad, .page_tips.success, .weui-desktop-tips_success');
			for (const el of okEls) {
				if (isVisible(el)) {
					return { state: 'saved', msg: (el.innerText || '').trim() };
				}
			}
			// 3. Fallback: URL gained appmsgid (new draft saved) or visible "已保存" toast in mock/new UI
			if (location.href.includes('appmsgid=')) {
				return { state: 'saved', msg: 'appmsgid present' };
			}
			const all = document.querySelectorAll('div, span, p');
			for (const el of all) {
				if (el.children.length > 0) continue;
				const txt = (el.textContent || '').trim();
				if ((txt === '已保存' || txt === '保存成功' || txt === '已存草稿') && isVisible(el)) {
					return { state: 'saved', msg: txt };
				}
			}
			return { state: 'pending', msg: '' };
		}`)
		if err == nil && res != nil {
			state := res.Value.Get("state").Str()
			msg := res.Value.Get("msg").Str()
			switch state {
			case "error":
				return fmt.Errorf("微信提示保存失败: %s", msg)
			case "saved":
				log.Printf("[wechat] 草稿保存确认: %s", msg)
				time.Sleep(1500 * time.Millisecond)
				return nil
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	return fmt.Errorf("超时(%s)未检测到可见的草稿保存成功提示", timeout)
}

func saveDraftBestEffort(page *rod.Page) error {
	btn, err := browser.FindFirst(page, 4*time.Second, Selectors.SubmitDraft...)
	if err != nil {
		return err
	}
	if err := browser.SafeClick(btn, 4*time.Second); err != nil {
		return err
	}
	_, _ = browser.FindFirst(page, 6*time.Second, Selectors.DraftSavedToast...)
	browser.HumanDelay(400, 800)
	return nil
}

func openPublishAndConfirm(ctx context.Context, page *rod.Page, acc platform.Account, draft platform.Draft, schedule bool) error {
	openBtn, err := browser.FindFirst(page, 10*time.Second, Selectors.OpenPublishBtn...)
	if err != nil {
		return err
	}
	if err := browser.SafeClick(openBtn, 8*time.Second); err != nil {
		return err
	}
	browser.HumanDelay(600, 1000)

	if draft.NoDisturbance == 1 {
		if toggle, err := browser.FindFirst(page, 2*time.Second, Selectors.MassSendToggle...); err == nil {
			_ = browser.SafeClick(toggle, 2*time.Second)
			browser.HumanDelay(250, 500)
		}
	}

	if schedule && draft.ScheduleTime != nil {
		if toggle, err := browser.FindFirst(page, 5*time.Second, Selectors.ScheduleToggle...); err == nil {
			_ = browser.SafeClick(toggle, 4*time.Second)
			browser.HumanDelay(400, 700)
		}
		if dtInput, err := browser.FindFirst(page, 2500*time.Millisecond, Selectors.ScheduleDateTimeInput...); err == nil {
			_ = dtInput.SelectAllText()
			_ = dtInput.Input(draft.ScheduleTime.Format("2006-01-02 15:04"))
			_ = page.Keyboard.Press(input.Enter)
		} else {
			dateInput, err := browser.FindFirst(page, 5*time.Second, Selectors.ScheduleDateInput...)
			if err != nil {
				return fmt.Errorf("未找到定时日期输入框: %w", err)
			}
			_ = dateInput.SelectAllText()
			_ = dateInput.Input(draft.ScheduleTime.Format("2006-01-02"))
			_ = page.Keyboard.Press(input.Enter)
			browser.HumanDelay(250, 450)

			if timeInput, err := browser.FindFirst(page, 4*time.Second, Selectors.ScheduleTimeInput...); err == nil {
				_ = timeInput.SelectAllText()
				_ = timeInput.Input(draft.ScheduleTime.Format("15:04"))
				_ = page.Keyboard.Press(input.Enter)
			}
		}
		browser.HumanDelay(400, 700)
	}

	confirmBtn, err := browser.FindFirst(page, 8*time.Second, Selectors.ConfirmPublishBtn...)
	if err != nil {
		return err
	}
	if err := browser.SafeClick(confirmBtn, 8*time.Second); err != nil {
		return err
	}

	if _, err := browser.FindFirst(page, 8*time.Second, Selectors.PublishSuccess...); err == nil {
		return nil
	}

	if _, qrErr := browser.FindFirst(page, 4*time.Second, Selectors.QRVerifyDialog...); qrErr == nil {
		if acc.Headless && acc.CDPURL == "" {
			return fmt.Errorf("微信公众号发表需要手机微信扫码确认，请去掉 --headless 或通过 --cdp 连接已打开的浏览器")
		}
		startURL := ""
		if info, err := page.Info(); err == nil {
			startURL = info.URL
		}
		return browser.WaitHumanIntervention(ctx, "请在浏览器中使用手机微信扫码确认发表公众号文章", func() bool {
			if _, err := browser.FindFirst(page, 500*time.Millisecond, Selectors.PublishSuccess...); err == nil {
				return true
			}
			if info, err := page.Info(); err == nil && startURL != "" && info.URL != startURL && strings.Contains(info.URL, "appmsgpublish") {
				return true
			}
			return false
		}, 5*time.Minute)
	}

	if _, err := browser.FindFirst(page, 12*time.Second, Selectors.PublishSuccess...); err == nil {
		return nil
	}
	return fmt.Errorf("未检测到公众号发表成功确认")
}

func (a *Adapter) ListPosts(ctx context.Context, acc platform.Account, limit int) ([]platform.Post, error) {
	if limit <= 0 {
		limit = 30
	}
	sess, err := browser.Open(ctx, browser.Options{
		ProfileDir: acc.ProfileDir,
		CDPURL:     acc.CDPURL,
		Headless:   true,
		Proxy:      acc.Proxy,
		DebugDir:   acc.DebugDir,
	})
	if err != nil {
		return nil, err
	}
	defer sess.Close()

	var targetURL string
	if a.PublishListURLOverride != "" {
		targetURL = a.PublishListURLOverride
	} else {
		homePage, err := sess.NewPage(a.loginURL())
		if err != nil {
			return nil, err
		}
		browser.HumanDelay(1500, 2200)
		info, infoErr := homePage.Info()
		_ = homePage.Close()
		if infoErr != nil {
			return nil, infoErr
		}
		token := extractToken(info.URL)
		if token == "" {
			return nil, fmt.Errorf("微信公众号登录态已过期，请先运行 pubcast login --platform wechat")
		}
		targetURL = fmt.Sprintf(PublishListURLFmt, url.QueryEscape(token))
	}

	page, err := sess.NewPage(targetURL)
	if err != nil {
		return nil, err
	}
	defer page.Close()
	browser.HumanDelay(1500, 2200)

	res, err := page.Eval(`(limit) => {
		const items = [];
		const seen = new Set();
		const push = (title, time, status) => {
			title = (title || '').trim().replace(/\s+/g, ' ');
			if (!title || title.length < 2 || seen.has(title)) return;
			seen.add(title);
			items.push({ title, time: (time || '').trim(), status: (status || '').trim() });
		};
		const cards = document.querySelectorAll('.publish_record_item, .weui-desktop-mass__item, .appmsg_item, [class*="publish"] [class*="item"]');
		for (const c of cards) {
			const tEl = c.querySelector('.weui-desktop-mass-appmsg__title, .title, [class*="title"], a');
			const timeEl = c.querySelector('.weui-desktop-mass__time, .time, [class*="time"], [class*="date"]');
			const stEl = c.querySelector('.weui-desktop-mass__status, .status, [class*="status"]');
			if (tEl && tEl.innerText) {
				push(tEl.innerText, timeEl ? timeEl.innerText : '', stEl ? stEl.innerText : '');
			}
			if (items.length >= limit) break;
		}
		return items;
	}`, limit)
	if err != nil {
		return nil, err
	}

	var raw []struct {
		Title  string `json:"title"`
		Time   string `json:"time"`
		Status string `json:"status"`
	}
	if err := res.Value.Unmarshal(&raw); err != nil {
		return nil, err
	}
	out := make([]platform.Post, 0, len(raw))
	for _, r := range raw {
		out = append(out, platform.Post{
			Platform: platform.Wechat,
			Title:    r.Title,
			Time:     r.Time,
			Status:   r.Status,
		})
	}
	return out, nil
}

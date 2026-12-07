package channels

import (
	"context"
	"fmt"
	"log"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/input"

	"pubcast/internal/browser"
	"pubcast/internal/platform"
)

func init() {
	platform.Register(&Adapter{})
}

type Adapter struct {
	// PublishURLOverride allows tests to point to a local mock server.
	PublishURLOverride string
}

func (a *Adapter) Name() string {
	return platform.Channels
}

func (a *Adapter) publishURL() string {
	if a.PublishURLOverride != "" {
		return a.PublishURLOverride
	}
	return PublishVideoURL
}

func isLoggedInURL(u string) bool {
	return strings.Contains(u, "channels.weixin.qq.com/platform") && !strings.Contains(u, "/login")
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

	page, err := sess.NewPage(LoginURL)
	if err != nil {
		return err
	}
	defer page.Close()

	if err := browser.WaitHumanIntervention(ctx, "请在打开的浏览器中使用微信扫码登录视频号助手", func() bool {
		info, err := page.Info()
		if err != nil {
			return false
		}
		return isLoggedInURL(info.URL)
	}, 5*time.Minute); err != nil {
		return err
	}
	// Allow Chrome to flush cookies and storage to the persistent profile before closing.
	browser.HumanDelay(1500, 2200)
	return nil
}

func (a *Adapter) CheckAuth(ctx context.Context, acc platform.Account) (*platform.AuthStatus, error) {
	status := &platform.AuthStatus{
		Platform: platform.Channels,
		Account:  acc.Name,
	}
	if acc.CDPURL == "" {
		if _, err := os.Stat(acc.ProfileDir); err != nil {
			status.Detail = "尚未登录，请先运行 pubcast login --platform channels"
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

	page, err := sess.NewPage(HomeURL)
	if err != nil {
		status.Detail = err.Error()
		return status, nil
	}
	defer page.Close()
	browser.HumanDelay(2000, 2800)

	info, err := page.Info()
	if err != nil {
		status.Detail = err.Error()
		return status, nil
	}
	if !isLoggedInURL(info.URL) {
		status.Detail = "微信视频号登录态已过期，请重新运行 pubcast login --platform channels"
		return status, nil
	}
	status.LoggedIn = true
	if el, err := findFirst(page, 4*time.Second, Selectors.AccountName...); err == nil {
		if txt, err := el.Text(); err == nil {
			status.AccountName = strings.TrimSpace(txt)
		}
	}
	return status, nil
}

func (a *Adapter) Validate(draft platform.Draft) error {
	if draft.MediaType != "" && draft.MediaType != platform.MediaVideo {
		return fmt.Errorf("微信视频号当前仅支持视频发布（暂不支持 %s）", draft.MediaType)
	}
	if draft.VideoPath == "" {
		return fmt.Errorf("微信视频号作品必须提供视频文件")
	}
	if _, err := os.Stat(draft.VideoPath); err != nil {
		return fmt.Errorf("视频文件不存在: %w", err)
	}
	if draft.CoverPath != "" {
		if _, err := os.Stat(draft.CoverPath); err != nil {
			return fmt.Errorf("封面图片不存在: %w", err)
		}
	}
	if len([]rune(draft.Desc)) > 1000 {
		return fmt.Errorf("微信视频号视频描述不能超过 1000 字 (当前 %d 字)", len([]rune(draft.Desc)))
	}
	if draft.Mode == platform.ModeSchedule {
		if draft.ScheduleTime == nil {
			return fmt.Errorf("定时发布模式必须指定 schedule_time / dtime")
		}
		now := time.Now()
		if draft.ScheduleTime.Before(now.Add(1 * time.Hour)) {
			return fmt.Errorf("微信视频号定时发布时间需至少晚于当前时间 1 小时")
		}
		if draft.ScheduleTime.After(now.Add(30 * 24 * time.Hour)) {
			return fmt.Errorf("微信视频号定时发布时间不能超过 30 天")
		}
	}
	return nil
}

func (a *Adapter) Publish(ctx context.Context, acc platform.Account, draft platform.Draft) (*platform.PublishResult, error) {
	if err := a.Validate(draft); err != nil {
		return nil, err
	}
	mode := draft.Mode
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

	targetURL := a.publishURL()
	page, err := sess.NewPage(targetURL)
	if err != nil {
		return nil, err
	}
	defer func() { _ = page.Timeout(3 * time.Second).Close() }()

	res := &platform.PublishResult{
		Platform: platform.Channels,
		Account:  acc.Name,
		Mode:     mode,
	}

	fail := func(step string, err error) (*platform.PublishResult, error) {
		res.DebugScreenshot = sess.CaptureDebug(page, "channels_"+step)
		if res.DebugScreenshot != "" {
			dumpShadowDOM(page, strings.TrimSuffix(res.DebugScreenshot, ".png")+".shadow.txt")
		}
		return res, fmt.Errorf("微信视频号[%s]失败: %w (现场截图: %s)", step, err, res.DebugScreenshot)
	}

	browser.HumanDelay(1200, 2000)
	if a.PublishURLOverride == "" {
		if info, err := page.Info(); err == nil && !isLoggedInURL(info.URL) {
			if acc.Headless && acc.CDPURL == "" {
				return fail("auth", fmt.Errorf("未登录微信视频号，请先运行 pubcast login --platform channels"))
			}
			if err := browser.WaitHumanIntervention(ctx, "微信视频号登录已失效，请在浏览器扫码登录", func() bool {
				i, err := page.Info()
				return err == nil && isLoggedInURL(i.URL)
			}, 5*time.Minute); err != nil {
				return fail("auth", err)
			}
			_ = page.Navigate(targetURL)
			_ = page.WaitLoad()
			browser.HumanDelay(1500, 2200)
		}
	}

	// 1. Locate file input (piercing <wujie-app> Shadow DOM) and upload video.
	log.Printf("[channels] 页面已打开，正在定位视频上传控件...")
	fileInput, err := findFirst(page, 20*time.Second, Selectors.FileInput...)
	if err != nil {
		return fail("upload_input", err)
	}
	if err := fileInput.Timeout(30 * time.Second).SetFiles([]string{draft.VideoPath}); err != nil {
		return fail("set_files", err)
	}
	log.Printf("[channels] 已选择视频文件 %s，等待上传与转码完成...", draft.VideoPath)

	// 2. Wait for form & video upload to complete.
	if err := waitUploadComplete(ctx, page, 10*time.Minute); err != nil {
		return fail("wait_upload", err)
	}
	browser.HumanDelay(600, 1200)

	// 3. Fill video description + #tags.
	descText := strings.TrimSpace(draft.Desc)
	if descText == "" {
		descText = strings.TrimSpace(draft.Title)
	}
	if descText != "" || len(draft.Tags) > 0 {
		if err := fillDescriptionAndTags(page, descText, draft.Tags); err != nil {
			return fail("fill_desc", err)
		}
		browser.HumanDelay(400, 800)
	}

	// 4. Fill short title (6~16 chars, optional in WeChat Channels).
	if shortTitle := formatShortTitle(draft.Title); shortTitle != "" {
		if el, err := findFirst(page, 5*time.Second, Selectors.ShortTitleInput...); err == nil {
			if err := fillTextInput(el, shortTitle); err != nil {
				log.Printf("[channels] 填写短标题失败（忽略继续）: %v", err)
			} else {
				log.Printf("[channels] 已填写短标题: %s", shortTitle)
			}
			browser.HumanDelay(300, 600)
		} else {
			log.Printf("[channels] 未找到短标题输入框（跳过）")
		}
	} else if strings.TrimSpace(draft.Title) != "" {
		log.Printf("[channels] 标题清理后不足 6 字，跳过视频号短标题字段（完整标题已写入描述）")
	}

	// 5. Optional custom cover.
	if draft.CoverPath != "" {
		if err := uploadCover(page, draft.CoverPath); err != nil {
			log.Printf("[channels] 设置自定义封面失败（将使用系统默认封面继续）: %v", err)
		} else {
			log.Printf("[channels] 已设置自定义封面: %s", draft.CoverPath)
		}
		browser.HumanDelay(400, 800)
	}

	// 6. Optional POI location.
	if draft.POI != "" {
		if err := selectPOI(page, draft.POI); err != nil {
			log.Printf("[channels] 设置位置 POI 失败（忽略继续）: %v", err)
		}
	}

	// 7. Optional collection (合集).
	if draft.CollectionName != "" {
		if err := selectCollection(page, draft.CollectionName); err != nil {
			log.Printf("[channels] 选择合集 %q 失败（忽略继续）: %v", draft.CollectionName, err)
		}
	}

	// 8. Optional original declaration (声明原创).
	if draft.Original {
		if err := declareOriginal(page); err != nil {
			log.Printf("[channels] 勾选原创声明失败（忽略继续）: %v", err)
		} else {
			log.Printf("[channels] 已勾选原创声明")
		}
	}

	// 9. Optional extended link (扩展链接 / 公众号文章链接).
	if strings.HasPrefix(draft.Source, "http://") || strings.HasPrefix(draft.Source, "https://") {
		if el, err := findFirst(page, 3*time.Second, Selectors.LinkInput...); err == nil {
			_ = fillTextInput(el, draft.Source)
			log.Printf("[channels] 已填写扩展链接: %s", draft.Source)
		}
	}

	// 10. Optional schedule time.
	if mode == platform.ModeSchedule && draft.ScheduleTime != nil {
		if err := setScheduleTime(page, *draft.ScheduleTime); err != nil {
			return fail("schedule", err)
		}
		log.Printf("[channels] 已设置定时发表时间: %s", draft.ScheduleTime.Format("2006-01-02 15:04"))
		browser.HumanDelay(500, 900)
	}

	// 11. Click submit (draft / publish / schedule).
	submitLocators := Selectors.SubmitPublish
	if mode == platform.ModeDraft {
		submitLocators = Selectors.SubmitDraft
	}
	submitBtn, err := findFirst(page, 15*time.Second, submitLocators...)
	if err != nil {
		return fail("submit_btn", err)
	}
	if err := browser.SafeClick(submitBtn, 10*time.Second); err != nil {
		return fail("submit_click", err)
	}
	log.Printf("[channels] 已点击提交按钮 (mode=%s)，等待结果确认...", mode)

	// 12. Verify submission outcome.
	if err := waitSubmitResult(ctx, page, mode, 20*time.Second); err != nil {
		return fail("submit_verify", err)
	}
	log.Printf("[channels] 提交结果已确认 (mode=%s)", mode)

	if info, err := page.Timeout(2 * time.Second).Info(); err == nil && info != nil {
		res.URL = info.URL
	}
	return res, nil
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

	page, err := sess.NewPage(PostListURL)
	if err != nil {
		return nil, err
	}
	defer page.Close()
	browser.HumanDelay(2000, 2800)

	info, err := page.Info()
	if err != nil {
		return nil, err
	}
	if !isLoggedInURL(info.URL) {
		return nil, fmt.Errorf("微信视频号登录态已过期，请重新运行 pubcast login --platform channels")
	}

	raw, err := page.Timeout(10*time.Second).Eval(`(maxItems) => {
		const collectRoots = () => {
			const roots = [document];
			const seen = new Set([document]);
			const walk = (root) => {
				if (!root || !root.querySelectorAll) return;
				for (const el of root.querySelectorAll('*')) {
					if (el.shadowRoot && !seen.has(el.shadowRoot)) {
						seen.add(el.shadowRoot);
						roots.push(el.shadowRoot);
						walk(el.shadowRoot);
					}
				}
			};
			walk(document);
			return roots;
		};
		const out = [];
		for (const root of collectRoots()) {
			const cards = root.querySelectorAll('.post-feed-item, [class*="post-list"] [class*="item"]');
			for (const card of cards) {
				const text = (card.innerText || '').trim();
				if (!text) continue;
				const lines = text.split('\n').map(s => s.trim()).filter(Boolean);
				if (lines.length === 0) continue;
				out.push({
					title: lines[0],
					time: lines.find(l => /\d{4}[-/年]\d{1,2}[-/月]\d{1,2}/.test(l)) || '',
					status: lines.find(l => /已发表|草稿|定时|审核中/.test(l)) || ''
				});
				if (out.length >= maxItems) return out;
			}
		}
		return out;
	}`, limit)
	if err != nil {
		return nil, err
	}

	var items []struct {
		Title  string `json:"title"`
		Status string `json:"status"`
		Time   string `json:"time"`
	}
	if err := raw.Value.Unmarshal(&items); err != nil {
		return nil, err
	}
	posts := make([]platform.Post, 0, len(items))
	for _, it := range items {
		posts = append(posts, platform.Post{
			Platform: platform.Channels,
			Title:    it.Title,
			Status:   it.Status,
			Time:     it.Time,
		})
	}
	return posts, nil
}

// --- Shadow-DOM-aware helpers ---

func findFirst(page *rod.Page, timeout time.Duration, candidates ...Locator) (*rod.Element, error) {
	deadline := time.Now().Add(timeout)
	for {
		for _, c := range candidates {
			el, ok := tryLocator(page, c)
			if ok && el != nil {
				return el, nil
			}
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("超时(%s)未找到目标元素", timeout)
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func tryLocator(page *rod.Page, loc Locator) (*rod.Element, bool) {
	opts := rod.Eval(`(css, textTag, textRegex, requireVisible) => {
		const isVisible = (el) => {
			if (!el || !el.getBoundingClientRect) return false;
			const st = window.getComputedStyle ? window.getComputedStyle(el) : null;
			if (st && (st.display === 'none' || st.visibility === 'hidden' || st.opacity === '0')) return false;
			const r = el.getBoundingClientRect();
			return r.width > 0 && r.height > 0;
		};
		const collectRoots = () => {
			const roots = [document];
			const seen = new Set([document]);
			const walk = (root) => {
				if (!root || !root.querySelectorAll) return;
				for (const el of root.querySelectorAll('*')) {
					if (el.shadowRoot && !seen.has(el.shadowRoot)) {
						seen.add(el.shadowRoot);
						roots.push(el.shadowRoot);
						walk(el.shadowRoot);
					}
					if (el.tagName === 'IFRAME') {
						try {
							if (el.contentDocument && !seen.has(el.contentDocument)) {
								seen.add(el.contentDocument);
								roots.push(el.contentDocument);
								walk(el.contentDocument);
							}
						} catch (_) {}
					}
				}
			};
			walk(document);
			return roots;
		};

		const roots = collectRoots();
		if (textRegex) {
			const re = new RegExp(textRegex);
			const tag = textTag || '*';
			for (const root of roots) {
				const nodes = root.querySelectorAll(tag);
				for (const el of nodes) {
					const txt = (el.innerText || el.textContent || '').trim();
					if (!txt || !re.test(txt)) continue;
					if (requireVisible && !isVisible(el)) continue;
					// Prefer innermost matching element to avoid selecting wrapper containers.
					let childMatches = false;
					for (const ch of el.querySelectorAll(tag)) {
						const ctxt = (ch.innerText || ch.textContent || '').trim();
						if (ctxt && re.test(ctxt)) {
							childMatches = true;
							break;
						}
					}
					if (!childMatches) return el;
				}
			}
			return null;
		}
		if (css) {
			for (const root of roots) {
				const nodes = root.querySelectorAll(css);
				for (const el of nodes) {
					if (requireVisible && !isVisible(el)) continue;
					return el;
				}
			}
		}
		return null;
	}`, loc.CSS, loc.TextTag, loc.TextRegex, loc.Visible)
	opts.ByValue = false

	obj, err := page.Timeout(1200 * time.Millisecond).Evaluate(opts)
	if err != nil || obj == nil || obj.ObjectID == "" {
		return nil, false
	}
	el, err := page.Timeout(2 * time.Second).ElementFromObject(obj)
	if err != nil || el == nil {
		return nil, false
	}
	return el.CancelTimeout(), true
}

// --- Step helpers ---

func waitUploadComplete(ctx context.Context, page *rod.Page, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	// First ensure description editor appears (form loaded).
	if _, err := findFirst(page, 30*time.Second, Selectors.DescEditor...); err != nil {
		return fmt.Errorf("未等到发表表单加载完成: %w", err)
	}

	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Check if an explicit upload-done marker is visible (e.g. "删除" / "更换视频" / <video src=...>).
		if _, ok := tryAny(page, Selectors.UploadDoneMarker...); ok {
			// Also ensure no active progress bar remains.
			if _, uploading := tryAny(page, Selectors.UploadProgress...); !uploading {
				return nil
			}
		}
		// Fallback: if no upload progress indicator exists and submit button is enabled.
		if _, uploading := tryAny(page, Selectors.UploadProgress...); !uploading {
			if btn, ok := tryAny(page, Selectors.SubmitPublish...); ok {
				if enabled, err := isButtonEnabled(btn); err == nil && enabled {
					return nil
				}
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("等待视频上传完成超时(%s)", timeout)
		}
		time.Sleep(1500 * time.Millisecond)
	}
}

func tryAny(page *rod.Page, candidates ...Locator) (*rod.Element, bool) {
	for _, c := range candidates {
		if el, ok := tryLocator(page, c); ok {
			return el, true
		}
	}
	return nil, false
}

func isButtonEnabled(el *rod.Element) (bool, error) {
	res, err := el.Timeout(2 * time.Second).Eval(`() => {
		if (this.disabled) return false;
		if (this.getAttribute('aria-disabled') === 'true') return false;
		const cls = (this.className || '').toString();
		if (cls.includes('disabled') || cls.includes('weui-desktop-btn_disabled')) return false;
		return true;
	}`)
	if err != nil {
		return false, err
	}
	return res.Value.Bool(), nil
}

func fillDescriptionAndTags(page *rod.Page, desc string, tags []string) error {
	editor, err := findFirst(page, 10*time.Second, Selectors.DescEditor...)
	if err != nil {
		return err
	}
	if err := browser.SafeClick(editor, 5*time.Second); err != nil {
		return err
	}
	browser.HumanDelay(200, 400)

	if desc != "" {
		// Insert text into contenteditable cleanly and trigger input event for Vue/React state sync.
		if _, err := editor.Timeout(5*time.Second).Eval(`(txt) => {
			this.focus();
			document.execCommand('selectAll', false, null);
			document.execCommand('insertText', false, txt);
			this.dispatchEvent(new Event('input', { bubbles: true }));
		}`, desc); err != nil {
			_ = editor.Input(desc)
		}
		browser.HumanDelay(300, 600)
	}

	if len(tags) > 0 {
		// Append a space/newline before tags if description is non-empty.
		if desc != "" {
			_ = page.Keyboard.Type(input.Enter)
			browser.HumanDelay(150, 300)
		}
		for _, tag := range tags {
			tag = strings.TrimSpace(strings.TrimPrefix(tag, "#"))
			if tag == "" {
				continue
			}
			_ = editor.Input("#" + tag)
			browser.HumanDelay(600, 1000)
			if item, ok := tryAny(page, Selectors.TopicDropdownItem...); ok {
				_ = browser.SafeClick(item, 3*time.Second)
			} else {
				_ = page.Keyboard.Type(input.Space)
			}
			browser.HumanDelay(250, 500)
		}
	}
	return nil
}

func fillTextInput(el *rod.Element, val string) error {
	if err := browser.SafeClick(el, 5*time.Second); err != nil {
		return err
	}
	_, err := el.Timeout(5*time.Second).Eval(`(v) => {
		this.focus();
		const proto = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'value');
		if (proto && proto.set) {
			proto.set.call(this, v);
		} else {
			this.value = v;
		}
		this.dispatchEvent(new Event('input', { bubbles: true }));
		this.dispatchEvent(new Event('change', { bubbles: true }));
	}`, val)
	return err
}

// formatShortTitle normalizes a title to meet WeChat Channels short-title rules:
// 6~16 characters, only Chinese/English/digits and allowed punctuation (《》“”:+?%° and space).
// Returns "" if the cleaned title has fewer than 6 characters (short title is optional).
func formatShortTitle(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	const allowedPunct = `《》“”:+?%° `
	var b strings.Builder
	for _, r := range raw {
		switch {
		case unicode.Is(unicode.Han, r), unicode.IsLetter(r), unicode.IsDigit(r):
			b.WriteRune(r)
		case strings.ContainsRune(allowedPunct, r):
			b.WriteRune(r)
		case r == '"':
			b.WriteRune('“')
		case r == '？':
			b.WriteRune('?')
		case r == '：':
			b.WriteRune(':')
		}
	}
	cleaned := strings.TrimSpace(b.String())
	runes := []rune(cleaned)
	if len(runes) < 6 {
		return ""
	}
	if len(runes) > 16 {
		runes = runes[:16]
	}
	return strings.TrimSpace(string(runes))
}

func uploadCover(page *rod.Page, coverPath string) error {
	editBtn, err := findFirst(page, 6*time.Second, Selectors.CoverEditBtn...)
	if err != nil {
		return err
	}
	if err := browser.SafeClick(editBtn, 5*time.Second); err != nil {
		return err
	}
	browser.HumanDelay(600, 1000)

	if tab, ok := tryAny(page, Selectors.CoverUploadTab...); ok {
		_ = browser.SafeClick(tab, 3*time.Second)
		browser.HumanDelay(400, 700)
	}

	inputEl, err := findFirst(page, 8*time.Second, Selectors.CoverFileInput...)
	if err != nil {
		return err
	}
	if err := inputEl.Timeout(15 * time.Second).SetFiles([]string{coverPath}); err != nil {
		return err
	}
	browser.HumanDelay(1200, 2000)

	confirmBtn, err := findFirst(page, 8*time.Second, Selectors.CoverConfirmBtn...)
	if err != nil {
		return err
	}
	return browser.SafeClick(confirmBtn, 5*time.Second)
}

func selectPOI(page *rod.Page, poi string) error {
	trigger, err := findFirst(page, 5*time.Second, Selectors.POITrigger...)
	if err != nil {
		return err
	}
	if err := browser.SafeClick(trigger, 5*time.Second); err != nil {
		return err
	}
	browser.HumanDelay(400, 800)
	searchInput, err := findFirst(page, 5*time.Second, Selectors.POIInput...)
	if err != nil {
		return err
	}
	if err := fillTextInput(searchInput, poi); err != nil {
		return err
	}
	browser.HumanDelay(800, 1400)
	firstOpt, err := findFirst(page, 5*time.Second, Selectors.POIFirstOption...)
	if err != nil {
		return err
	}
	return browser.SafeClick(firstOpt, 5*time.Second)
}

func selectCollection(page *rod.Page, name string) error {
	trigger, err := findFirst(page, 5*time.Second, Selectors.CollectionTrigger...)
	if err != nil {
		return err
	}
	if err := browser.SafeClick(trigger, 5*time.Second); err != nil {
		return err
	}
	browser.HumanDelay(500, 900)
	escaped := regexp.QuoteMeta(strings.TrimSpace(name))
	opt, err := findFirst(page, 5*time.Second,
		Locator{TextTag: "div", TextRegex: escaped, Visible: true},
		Locator{TextTag: "span", TextRegex: escaped, Visible: true},
		Locator{TextTag: "li", TextRegex: escaped, Visible: true},
	)
	if err != nil {
		return err
	}
	return browser.SafeClick(opt, 5*time.Second)
}

func declareOriginal(page *rod.Page) error {
	chk, err := findFirst(page, 5*time.Second, Selectors.OriginalCheckbox...)
	if err != nil {
		return err
	}
	if err := browser.SafeClick(chk, 5*time.Second); err != nil {
		return err
	}
	browser.HumanDelay(500, 900)
	// Handle optional original-declaration confirmation modal.
	if agree, ok := tryAny(page, Selectors.OriginalAgreeChk...); ok {
		_ = browser.SafeClick(agree, 3*time.Second)
		browser.HumanDelay(300, 600)
		if confirm, ok := tryAny(page, Selectors.OriginalConfirm...); ok {
			_ = browser.SafeClick(confirm, 5*time.Second)
		}
	}
	return nil
}

func setScheduleTime(page *rod.Page, t time.Time) error {
	radio, err := findFirst(page, 6*time.Second, Selectors.ScheduleRadio...)
	if err != nil {
		return fmt.Errorf("未找到定时发表开关: %w", err)
	}
	if err := browser.SafeClick(radio, 5*time.Second); err != nil {
		return err
	}
	browser.HumanDelay(400, 800)

	timeInput, err := findFirst(page, 6*time.Second, Selectors.ScheduleInput...)
	if err != nil {
		return fmt.Errorf("未找到定时发表时间输入框: %w", err)
	}
	formatted := t.Format("2006-01-02 15:04")
	if err := fillTextInput(timeInput, formatted); err != nil {
		return err
	}
	_ = page.Keyboard.Type(input.Enter)
	return nil
}

func waitSubmitResult(ctx context.Context, page *rod.Page, mode platform.PublishMode, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for i := 0; ; i++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if info, err := page.Timeout(2 * time.Second).Info(); err == nil && info != nil {
			u := info.URL
			if i%10 == 0 {
				log.Printf("[channels] 等待提交确认中... 当前 URL: %s", u)
			}
			if strings.Contains(u, "/platform/post/list") ||
				strings.Contains(u, "/platform/post/draft") ||
				(strings.Contains(u, "channels.weixin.qq.com/platform") && !strings.Contains(u, "/post/create")) {
				log.Printf("[channels] 页面已跳转至 %s，确认提交成功", u)
				return nil
			}
		}
		if _, ok := tryAny(page, Selectors.PublishSuccess...); ok {
			log.Printf("[channels] 检测到页面成功提示")
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("提交后超时(%s)未检测到成功状态 (mode=%s)", timeout, mode)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func dumpShadowDOM(page *rod.Page, outPath string) {
	res, err := page.Timeout(4 * time.Second).Eval(`() => {
		const lines = [];
		const walk = (root, prefix) => {
			if (!root || !root.querySelectorAll) return;
			for (const el of root.querySelectorAll('input,textarea,button,[contenteditable],[data-placeholder],label')) {
				const tag = el.tagName.toLowerCase();
				const cls = (el.className || '').toString().slice(0, 60);
				const ph = el.getAttribute('placeholder') || el.getAttribute('data-placeholder') || '';
				const ce = el.getAttribute('contenteditable');
				const txt = (el.innerText || el.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 40);
				lines.push(prefix + '<' + tag + ' class="' + cls + '" ph="' + ph + '" ce="' + ce + '">' + txt);
			}
			for (const el of root.querySelectorAll('*')) {
				if (el.shadowRoot) {
					lines.push(prefix + '--- shadowRoot of ' + el.tagName.toLowerCase() + ' ---');
					walk(el.shadowRoot, prefix + '  ');
				}
			}
		};
		walk(document, '');
		return lines.join('\n');
	}`)
	if err == nil && res != nil {
		_ = os.WriteFile(outPath, []byte(res.Value.String()), 0o644)
	}
}

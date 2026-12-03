package douyin

import (
	"context"
	"fmt"
	"log"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/input"
	"github.com/go-rod/rod/lib/proto"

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
	return platform.Douyin
}

func (a *Adapter) publishURL(mediaType platform.MediaType) string {
	if a.PublishURLOverride != "" {
		return a.PublishURLOverride
	}
	if mediaType == platform.MediaImages {
		return PublishImagesURL
	}
	return PublishVideoURL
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

	page, err := sess.NewStealthPage(LoginURL)
	if err != nil {
		return err
	}
	defer page.Close()

	if err := browser.WaitHumanIntervention(ctx, "请在打开的浏览器中扫码登录抖音创作者服务平台", func() bool {
		info, err := page.Info()
		if err != nil {
			return false
		}
		return strings.Contains(info.URL, "/creator-micro/")
	}, 5*time.Minute); err != nil {
		return err
	}
	// Allow Chrome to flush cookies and storage to the persistent profile before closing.
	browser.HumanDelay(1500, 2200)
	return nil
}

func (a *Adapter) CheckAuth(ctx context.Context, acc platform.Account) (*platform.AuthStatus, error) {
	status := &platform.AuthStatus{
		Platform: platform.Douyin,
		Account:  acc.Name,
	}
	if acc.CDPURL == "" {
		if _, err := os.Stat(acc.ProfileDir); err != nil {
			status.Detail = "尚未登录，请先运行 pubcast login --platform douyin"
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

	page, err := sess.NewStealthPage(HomeURL)
	if err != nil {
		status.Detail = err.Error()
		return status, nil
	}
	defer page.Close()
	browser.HumanDelay(1500, 2200)

	info, err := page.Info()
	if err != nil {
		status.Detail = err.Error()
		return status, nil
	}
	if !strings.Contains(info.URL, "/creator-micro/") {
		status.Detail = "抖音登录态已过期，请重新运行 pubcast login --platform douyin"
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

func (a *Adapter) Validate(draft platform.Draft) error {
	switch draft.MediaType {
	case platform.MediaImages:
		if len(draft.Images) == 0 {
			return fmt.Errorf("抖音图文作品至少需要 1 张图片")
		}
		if len(draft.Images) > 35 {
			return fmt.Errorf("抖音图文作品最多支持 35 张图片 (当前 %d 张)", len(draft.Images))
		}
		for _, img := range draft.Images {
			if _, err := os.Stat(img); err != nil {
				return fmt.Errorf("图片文件不存在 (%s): %w", img, err)
			}
		}
	default:
		if draft.VideoPath == "" {
			return fmt.Errorf("抖音视频作品必须提供视频文件")
		}
		if _, err := os.Stat(draft.VideoPath); err != nil {
			return fmt.Errorf("视频文件不存在: %w", err)
		}
	}
	if len([]rune(draft.Title)) > 30 {
		return fmt.Errorf("抖音作品标题不能超过 30 字 (当前 %d 字: %s)", len([]rune(draft.Title)), draft.Title)
	}
	if len([]rune(draft.Desc)) > 1000 {
		return fmt.Errorf("抖音作品描述不能超过 1000 字 (当前 %d 字)", len([]rune(draft.Desc)))
	}
	if draft.Mode == platform.ModeSchedule {
		if draft.ScheduleTime == nil {
			return fmt.Errorf("定时发布模式必须指定 schedule_time / dtime")
		}
		now := time.Now()
		if draft.ScheduleTime.Before(now.Add(2 * time.Hour)) {
			return fmt.Errorf("抖音定时发布时间需至少晚于当前时间 2 小时")
		}
		if draft.ScheduleTime.After(now.Add(14 * 24 * time.Hour)) {
			return fmt.Errorf("抖音定时发布时间不能超过 14 天")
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

	targetURL := a.publishURL(draft.MediaType)
	page, err := sess.NewStealthPage(targetURL)
	if err != nil {
		return nil, err
	}
	defer page.Close()

	res := &platform.PublishResult{
		Platform: platform.Douyin,
		Account:  acc.Name,
		Mode:     mode,
	}

	fail := func(step string, err error) (*platform.PublishResult, error) {
		res.DebugScreenshot = sess.CaptureDebug(page, "douyin_"+step)
		return res, fmt.Errorf("抖音[%s]失败: %w (现场截图: %s)", step, err, res.DebugScreenshot)
	}

	browser.HumanDelay(1000, 1800)
	if a.PublishURLOverride == "" {
		if info, err := page.Info(); err == nil && !strings.Contains(info.URL, "/creator-micro/") {
			if acc.Headless && acc.CDPURL == "" {
				return fail("auth", fmt.Errorf("未登录抖音，请先运行 pubcast login --platform douyin"))
			}
			if err := browser.WaitHumanIntervention(ctx, "抖音登录已失效，请在浏览器扫码登录", func() bool {
				i, err := page.Info()
				return err == nil && strings.Contains(i.URL, "/creator-micro/")
			}, 5*time.Minute); err != nil {
				return fail("auth", err)
			}
			_ = page.Navigate(targetURL)
			_ = page.WaitLoad()
		}
	}

	// 1. Switch tab if needed.
	log.Printf("[douyin] 页面已打开，准备上传 (%s)...", draft.MediaType)
	if draft.MediaType == platform.MediaImages {
		if tab, err := browser.FindFirst(page, 5*time.Second, Selectors.TabImages...); err == nil {
			_ = browser.SafeClick(tab, 5*time.Second)
			browser.HumanDelay(500, 1000)
		}
	}

	// 2. Upload media files.
	log.Printf("[douyin] 正在定位文件上传控件...")
	fileInput, err := browser.FindFirst(page, 15*time.Second, Selectors.FileInput...)
	if err != nil {
		return fail("upload_input", err)
	}
	files := []string{draft.VideoPath}
	if draft.MediaType == platform.MediaImages {
		files = draft.Images
	}
	if err := fileInput.Timeout(30 * time.Second).SetFiles(files); err != nil {
		return fail("set_files", err)
	}
	log.Printf("[douyin] 已选择素材 (%d 个)，等待上传处理...", len(files))

	// Wait for title input to appear, and ensure video upload reaches 100% ("重新上传") before editing covers.
	titleEl, err := browser.FindFirst(page, 3*time.Minute, Selectors.TitleInput...)
	if err != nil {
		return fail("wait_upload", err)
	}
	if draft.MediaType != platform.MediaImages && a.PublishURLOverride == "" {
		log.Printf("[douyin] 等待视频上传至 100%%...")
		_, _ = browser.FindFirst(page, 3*time.Minute,
			browser.Selector{TextTag: "div", TextRegex: "^重新上传$"},
			browser.Selector{TextTag: "span", TextRegex: "^重新上传$"},
		)
	}
	log.Printf("[douyin] 素材上传就绪，开始填写封面/标题/正文...")
	browser.HumanDelay(800, 1500)

	// 3. Optional custom cover upload (horizontal 4:3 + optional vertical 3:4).
	if draft.MediaType != platform.MediaImages {
		if draft.CoverPath != "" {
			log.Printf("[douyin] 正在上传横版/主封面: %s", draft.CoverPath)
			if err := uploadCoverSlot(page, "横封面", draft.CoverPath); err != nil {
				return fail("upload_cover_horizontal", err)
			}
			log.Printf("[douyin] 横版/主封面上传完成")

			// After clicking "完成" on horizontal cover, Douyin often pops "设置竖封面获更多流量".
			if draft.CoverVertical != "" {
				log.Printf("[douyin] 正在上传竖版封面 (3:4): %s", draft.CoverVertical)
				if err := uploadVerticalCoverAfterPrompt(page, draft.CoverVertical); err != nil {
					return fail("upload_cover_vertical", err)
				}
				log.Printf("[douyin] 竖版封面上传完成")
			} else {
				// Dismiss the vertical-cover upsell prompt if user didn't provide a vertical cover.
				if skipBtn, err := browser.FindFirst(page, 2*time.Second, browser.Selector{TextTag: "button", TextRegex: "^暂不设置$"}); err == nil {
					_ = browser.SafeClick(skipBtn, 3*time.Second)
					browser.HumanDelay(600, 1000)
				}
			}
		} else if draft.CoverVertical != "" {
			log.Printf("[douyin] 正在上传竖版封面 (3:4): %s", draft.CoverVertical)
			if err := uploadCoverSlot(page, "竖封面", draft.CoverVertical); err != nil {
				return fail("upload_cover_vertical", err)
			}
			log.Printf("[douyin] 竖版封面上传完成")
		}
		if draft.CoverPath != "" || draft.CoverVertical != "" {
			res.DebugScreenshot = sess.CaptureDebug(page, "douyin_covers_applied")
		}
	}

	// 4. Fill title.
	if draft.Title != "" {
		log.Printf("[douyin] 正在填写标题...")
		tEl := titleEl.Timeout(10 * time.Second)
		if err := tEl.SelectAllText(); err == nil {
			_ = tEl.Input(draft.Title)
		} else if err := tEl.Input(draft.Title); err != nil {
			return fail("fill_title", err)
		}
		browser.HumanDelay(400, 800)
	}

	// 5. Fill description and bind #tags.
	if draft.Desc != "" || len(draft.Tags) > 0 {
		log.Printf("[douyin] 正在填写正文与话题...")
		editor, err := browser.FindFirst(page, 10*time.Second, Selectors.ContentEditor...)
		if err != nil {
			return fail("find_editor", err)
		}
		_ = browser.SafeClick(editor, 5*time.Second)
		browser.HumanDelay(300, 600)
		if draft.Desc != "" {
			if err := editor.Timeout(15 * time.Second).Input(draft.Desc); err != nil {
				return fail("fill_desc", err)
			}
			_ = editor.Timeout(5 * time.Second).Input(" ")
		}
		for _, tag := range draft.Tags {
			_ = editor.Timeout(5 * time.Second).Input("#" + tag)
			browser.HumanDelay(600, 1100)
			if opt, err := browser.FindFirst(page, 2500*time.Millisecond, Selectors.TopicDropdown...); err == nil {
				_ = browser.SafeClick(opt, 3*time.Second)
			} else {
				_ = editor.Timeout(5 * time.Second).Input(" ")
			}
			browser.HumanDelay(300, 600)
		}
	}

	// 6. Optional POI, Collection, AI declaration, Visibility.
	if draft.POI != "" {
		fillPOI(page, draft.POI)
	}
	if draft.CollectionName != "" {
		selectCollection(page, draft.CollectionName)
	}
	if draft.AIGenerated {
		if el, err := browser.FindFirst(page, 2*time.Second, Selectors.AIGeneratedOpt...); err == nil {
			_ = browser.SafeClick(el, 3*time.Second)
			browser.HumanDelay(300, 600)
		}
	}
	switch draft.Visibility {
	case platform.VisibilityPrivate:
		if el, err := browser.FindFirst(page, 2*time.Second, Selectors.VisibilitySelf...); err == nil {
			_ = browser.SafeClick(el, 3*time.Second)
		}
	case platform.VisibilityFriends:
		if el, err := browser.FindFirst(page, 2*time.Second, Selectors.VisibilityFriends...); err == nil {
			_ = browser.SafeClick(el, 3*time.Second)
		}
	}

	// 7. Submit according to Mode.
	log.Printf("[douyin] 准备提交 (mode=%s)...", mode)
	switch mode {
	case platform.ModeDraft:
		btn, err := browser.FindFirst(page, 8*time.Second, Selectors.SubmitDraft...)
		if err != nil {
			return fail("submit_draft", err)
		}
		if err := browser.SafeClick(btn, 8*time.Second); err != nil {
			return fail("click_draft", err)
		}
	case platform.ModeSchedule:
		if toggle, err := browser.FindFirst(page, 5*time.Second, Selectors.ScheduleToggle...); err == nil {
			_ = browser.SafeClick(toggle, 5*time.Second)
			browser.HumanDelay(500, 900)
		}
		timeInput, err := browser.FindFirst(page, 5*time.Second, Selectors.ScheduleInput...)
		if err != nil {
			return fail("schedule_input", err)
		}
		_ = timeInput.SelectAllText()
		_ = timeInput.Input(draft.ScheduleTime.Format("2006-01-02 15:04"))
		_ = page.Keyboard.Press(input.Enter)
		browser.HumanDelay(500, 900)

		btn, err := browser.FindFirst(page, 8*time.Second, Selectors.SubmitPublish...)
		if err != nil {
			return fail("submit_schedule", err)
		}
		if err := browser.SafeClick(btn, 8*time.Second); err != nil {
			return fail("click_schedule", err)
		}
	default:
		btn, err := browser.FindFirst(page, 8*time.Second, Selectors.SubmitPublish...)
		if err != nil {
			return fail("submit_publish", err)
		}
		if err := browser.SafeClick(btn, 8*time.Second); err != nil {
			return fail("click_publish", err)
		}
		log.Printf("[douyin] 已点击发布按钮，等待跳转或成功提示...")
	}

	// 8. Poll URL redirect (/content/manage) or success toast for up to 25s (fast, hang-proof).
	deadline := time.Now().Add(25 * time.Second)
	for time.Now().Before(deadline) {
		if info, err := page.Timeout(2 * time.Second).Info(); err == nil {
			if strings.Contains(info.URL, "/content/manage") {
				res.URL = info.URL
				return res, nil
			}
		}
		if evalRes, err := page.Timeout(2 * time.Second).Eval(`() => (document.body && document.body.innerText) ? document.body.innerText.slice(0, 2000) : ""`); err == nil && evalRes != nil {
			txt := evalRes.Value.String()
			if strings.Contains(txt, "发布成功") || strings.Contains(txt, "存草稿成功") || strings.Contains(txt, "已暂存") || (mode == platform.ModeDraft && strings.Contains(txt, "继续编辑")) {
				if info, err := page.Timeout(2 * time.Second).Info(); err == nil {
					res.URL = info.URL
				}
				return res, nil
			}
		}
		time.Sleep(1 * time.Second)
	}
	return fail("confirm_publish", fmt.Errorf("点击发布后 25s 内未检测到跳转或成功提示"))
}

func uploadCoverSlot(page *rod.Page, slotKeyword, coverPath string) error {
	// Try clicking the specific cover slot ("横封面" or "竖封面") first.
	clicked := false
	if slotKeyword != "" {
		res, err := page.Timeout(4*time.Second).Eval(`(kw) => {
			const controls = document.querySelectorAll('[class*="coverControl"]');
			for (const c of controls) {
				if ((c.innerText || '').includes(kw)) {
					const target = c.querySelector('[class*="cover-"]') || c;
					target.scrollIntoView({block: 'center'});
					target.click();
					return true;
				}
			}
			return false;
		}`, slotKeyword)
		if err == nil && res != nil && res.Value.Bool() {
			clicked = true
		}
	}
	if !clicked {
		btn, err := browser.FindFirst(page, 4*time.Second, Selectors.CoverEditBtn...)
		if err != nil {
			return err
		}
		if err := browser.SafeClick(btn, 4*time.Second); err != nil {
			return err
		}
	}
	browser.HumanDelay(800, 1200)
	if tab, err := browser.FindFirst(page, 2*time.Second, Selectors.CoverUploadTab...); err == nil {
		_ = browser.SafeClick(tab, 3*time.Second)
		browser.HumanDelay(400, 700)
	}
	fileIn, err := findVisibleCoverInput(page)
	if err != nil {
		return err
	}
	if err := fileIn.Timeout(15 * time.Second).SetFiles([]string{coverPath}); err != nil {
		return err
	}
	browser.HumanDelay(1500, 2200)

	// Step A: Click "保存" in the crop sub-modal (if present).
	if saveBtn, err := browser.FindFirst(page, 6*time.Second,
		browser.Selector{CSS: ".semi-modal button.primary-cECiOJ"},
		browser.Selector{TextTag: "button", TextRegex: "^保存$"},
	); err == nil {
		log.Printf("[douyin] 封面裁剪弹窗已出现，点击「保存」...")
		_ = browser.SafeClick(saveBtn, 5*time.Second)
		browser.HumanDelay(1500, 2200)
	}

	// Step B: Click "完成" / "确定" in the outer cover modal (if still open).
	if doneBtn, err := browser.FindFirst(page, 4*time.Second,
		browser.Selector{TextTag: "button", TextRegex: "^完成$|^确定$"},
	); err == nil {
		log.Printf("[douyin] 点击封面外层弹窗「完成」...")
		_ = browser.SafeClick(doneBtn, 5*time.Second)
		browser.HumanDelay(1500, 2200)
	}
	return nil
}

// uploadVerticalCoverAfterPrompt handles Douyin's "设置竖封面获更多流量" prompt right after horizontal cover completion.
func uploadVerticalCoverAfterPrompt(page *rod.Page, coverPath string) error {
	// If the upsell modal popped up, click "设置竖封面" to enter vertical cover upload directly.
	if promptBtn, err := browser.FindFirst(page, 3*time.Second,
		browser.Selector{TextTag: "button", TextRegex: "^设置竖封面$"},
		browser.Selector{TextTag: "div", TextRegex: "^设置竖封面$"},
	); err == nil {
		_ = browser.SafeClick(promptBtn, 4*time.Second)
		browser.HumanDelay(800, 1200)
		if tab, err := browser.FindFirst(page, 2*time.Second, Selectors.CoverUploadTab...); err == nil {
			_ = browser.SafeClick(tab, 3*time.Second)
			browser.HumanDelay(400, 700)
		}
		fileIn, err := findVisibleCoverInput(page)
		if err != nil {
			return err
		}
		if err := fileIn.Timeout(15 * time.Second).SetFiles([]string{coverPath}); err != nil {
			return err
		}
		browser.HumanDelay(1500, 2200)
		if saveBtn, err := browser.FindFirst(page, 4*time.Second,
			browser.Selector{CSS: ".semi-modal button.primary-cECiOJ"},
			browser.Selector{TextTag: "button", TextRegex: "^保存$"},
		); err == nil {
			_ = browser.SafeClick(saveBtn, 5*time.Second)
			browser.HumanDelay(1200, 1800)
		}
		if doneBtn, err := browser.FindFirst(page, 4*time.Second,
			browser.Selector{TextTag: "button", TextRegex: "^完成$|^确定$"},
		); err == nil {
			_ = browser.SafeClick(doneBtn, 5*time.Second)
			browser.HumanDelay(1000, 1500)
		}
		return nil
	}
	// Otherwise fall back to clicking the vertical cover slot on the main form.
	return uploadCoverSlot(page, "竖封面", coverPath)
}

// findVisibleCoverInput picks the active cover modal's upload input (avoiding inactive tab inputs).
func findVisibleCoverInput(page *rod.Page) (*rod.Element, error) {
	els, err := page.Timeout(4 * time.Second).Elements(".semi-upload[class*='upload-'] input.semi-upload-hidden-input")
	if err == nil && len(els) > 0 {
		// Prefer the last matching element whose parent container is visible (active tab).
		for i := len(els) - 1; i >= 0; i-- {
			res, err := els[i].Timeout(1 * time.Second).Eval(`() => {
				const p = this.closest('.semi-upload');
				if (!p) return false;
				const r = p.getBoundingClientRect();
				return r.width > 0 && r.height > 0;
			}`)
			if err == nil && res != nil && res.Value.Bool() {
				return els[i].CancelTimeout(), nil
			}
		}
		return els[len(els)-1].CancelTimeout(), nil
	}
	return browser.FindFirst(page, 5*time.Second, Selectors.CoverFileInput...)
}

func fillPOI(page *rod.Page, poi string) {
	trigger, err := browser.FindFirst(page, 3*time.Second, Selectors.POITrigger...)
	if err != nil {
		return
	}
	_ = trigger.Click(proto.InputMouseButtonLeft, 1)
	browser.HumanDelay(400, 700)
	if in, err := browser.FindFirst(page, 3*time.Second, Selectors.POIInput...); err == nil {
		_ = in.Input(poi)
		browser.HumanDelay(800, 1200)
		if opt, err := browser.FindFirst(page, 3*time.Second, Selectors.POIFirstOption...); err == nil {
			_ = opt.Click(proto.InputMouseButtonLeft, 1)
		}
	}
}

func selectCollection(page *rod.Page, name string) {
	trigger, err := browser.FindFirst(page, 3*time.Second, Selectors.CollectionTrigger...)
	if err != nil {
		return
	}
	_ = trigger.Click(proto.InputMouseButtonLeft, 1)
	browser.HumanDelay(500, 900)
	escaped := regexp.QuoteMeta(name)
	if opt, err := browser.FindFirst(page, 3*time.Second, browser.Selector{TextTag: "*", TextRegex: escaped}); err == nil {
		_ = opt.Click(proto.InputMouseButtonLeft, 1)
	}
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

	page, err := sess.NewStealthPage("https://creator.douyin.com/creator-micro/content/manage")
	if err != nil {
		return nil, err
	}
	defer page.Close()

	browser.HumanDelay(2500, 3500)
	if info, err := page.Info(); err == nil && !strings.Contains(info.URL, "/creator-micro/") {
		return nil, fmt.Errorf("抖音登录态已过期，请先运行 pubcast login --platform douyin")
	}

	for i := 0; i < 3; i++ {
		_, _ = page.Eval(`() => window.scrollBy(0, 1200)`)
		browser.HumanDelay(600, 900)
	}

	res, err := page.Eval(`(limit) => {
		const items = [];
		const seen = new Set();
		const push = (title, time, status) => {
			title = (title || '').trim().replace(/\s+/g, ' ');
			if (!title || title.length < 2 || seen.has(title)) return;
			seen.add(title);
			items.push({ title, time: (time || '').trim(), status: (status || '').trim() });
		};
		const cards = document.querySelectorAll('[class*="video-card"], [class*="content-card"], [class*="info-body"], [class*="card-"]');
		for (const c of cards) {
			const tEl = c.querySelector('[class*="info-title"], [class*="title"], a');
			const timeEl = c.querySelector('[class*="info-time"], [class*="time"]');
			const stEl = c.querySelector('[class*="status"], [class*="audit"]');
			if (tEl && tEl.innerText) {
				push(tEl.innerText, timeEl ? timeEl.innerText : '', stEl ? stEl.innerText : '');
			}
			if (items.length >= limit) break;
		}
		if (items.length === 0) {
			const all = document.querySelectorAll('[class*="info-title"], [class*="title"]');
			for (const el of all) {
				const txt = (el.innerText || '').trim();
				if (txt.length >= 4 && txt.length <= 120) {
					push(txt, '', '');
				}
				if (items.length >= limit) break;
			}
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
	if len(raw) == 0 {
		shot := sess.CaptureDebug(page, "douyin_list_posts_empty")
		return nil, fmt.Errorf("未从作品管理页提取到作品列表（现场截图: %s）", shot)
	}
	out := make([]platform.Post, 0, len(raw))
	for _, r := range raw {
		out = append(out, platform.Post{
			Platform: platform.Douyin,
			Title:    r.Title,
			Time:     r.Time,
			Status:   r.Status,
		})
	}
	return out, nil
}

package xiaohongshu

import (
	"context"
	"fmt"
	"log"
	"os"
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
	return platform.Xiaohongshu
}

func (a *Adapter) publishURL() string {
	if a.PublishURLOverride != "" {
		return a.PublishURLOverride
	}
	return PublishURL
}

func (a *Adapter) Login(ctx context.Context, acc platform.Account) error {
	sess, err := browser.Open(ctx, browser.Options{
		ProfileDir: acc.ProfileDir,
		CDPURL:     acc.CDPURL,
		Headless:   false, // Login always requires interactive QR scan.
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

	if err := browser.WaitHumanIntervention(ctx, "请在打开的浏览器中扫码登录小红书创作者服务平台", func() bool {
		info, err := page.Info()
		if err != nil {
			return false
		}
		return !strings.Contains(info.URL, "/login")
	}, 5*time.Minute); err != nil {
		return err
	}
	// Allow Chrome to flush cookies and storage to the persistent profile before closing.
	browser.HumanDelay(1500, 2200)
	return nil
}

func (a *Adapter) CheckAuth(ctx context.Context, acc platform.Account) (*platform.AuthStatus, error) {
	status := &platform.AuthStatus{
		Platform: platform.Xiaohongshu,
		Account:  acc.Name,
	}
	if acc.CDPURL == "" {
		if _, err := os.Stat(acc.ProfileDir); err != nil {
			status.Detail = "尚未登录，请先运行 pubcast login --platform xiaohongshu"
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
	if strings.Contains(info.URL, "/login") {
		status.Detail = "小红书登录态已过期，请重新运行 pubcast login --platform xiaohongshu"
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
			return fmt.Errorf("小红书图文笔记至少需要 1 张图片")
		}
		if len(draft.Images) > 18 {
			return fmt.Errorf("小红书图文笔记最多支持 18 张图片 (当前 %d 张)", len(draft.Images))
		}
		for _, img := range draft.Images {
			if _, err := os.Stat(img); err != nil {
				return fmt.Errorf("图片文件不存在 (%s): %w", img, err)
			}
		}
	default:
		if draft.VideoPath == "" {
			return fmt.Errorf("小红书视频笔记必须提供视频文件")
		}
		if _, err := os.Stat(draft.VideoPath); err != nil {
			return fmt.Errorf("视频文件不存在: %w", err)
		}
	}
	if len([]rune(draft.Title)) > 20 {
		return fmt.Errorf("小红书标题不能超过 20 字 (当前 %d 字: %s)", len([]rune(draft.Title)), draft.Title)
	}
	if len([]rune(draft.Desc)) > 1000 {
		return fmt.Errorf("小红书正文不能超过 1000 字 (当前 %d 字)", len([]rune(draft.Desc)))
	}
	if draft.Mode == platform.ModeSchedule {
		if draft.ScheduleTime == nil {
			return fmt.Errorf("定时发布模式必须指定 schedule_time / dtime")
		}
		now := time.Now()
		if draft.ScheduleTime.Before(now.Add(1 * time.Hour)) {
			return fmt.Errorf("小红书定时发布时间需至少晚于当前时间 1 小时")
		}
		if draft.ScheduleTime.After(now.Add(14 * 24 * time.Hour)) {
			return fmt.Errorf("小红书定时发布时间不能超过 14 天")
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

	page, err := sess.NewStealthPage(a.publishURL())
	if err != nil {
		return nil, err
	}
	defer page.Close()

	res := &platform.PublishResult{
		Platform: platform.Xiaohongshu,
		Account:  acc.Name,
		Mode:     mode,
	}

	fail := func(step string, err error) (*platform.PublishResult, error) {
		res.DebugScreenshot = sess.CaptureDebug(page, "xhs_"+step)
		return res, fmt.Errorf("小红书[%s]失败: %w (现场截图: %s)", step, err, res.DebugScreenshot)
	}

	browser.HumanDelay(1000, 1800)
	if info, err := page.Info(); err == nil && strings.Contains(info.URL, "/login") {
		if acc.Headless && acc.CDPURL == "" {
			return fail("auth", fmt.Errorf("未登录小红书，请先运行 pubcast login --platform xiaohongshu"))
		}
		if err := browser.WaitHumanIntervention(ctx, "小红书登录已失效，请在浏览器扫码登录", func() bool {
			i, err := page.Info()
			return err == nil && !strings.Contains(i.URL, "/login")
		}, 5*time.Minute); err != nil {
			return fail("auth", err)
		}
		_ = page.Navigate(a.publishURL())
		_ = page.WaitLoad()
	}

	// 1. Switch tab (video vs images).
	log.Printf("[xiaohongshu] 页面已打开，准备切换上传 Tab (%s)...", draft.MediaType)
	if draft.MediaType == platform.MediaImages {
		if tab, err := browser.FindFirst(page, 6*time.Second, Selectors.TabImages...); err == nil {
			_ = browser.SafeClick(tab, 5*time.Second)
			browser.HumanDelay(500, 1000)
		}
	} else {
		if tab, err := browser.FindFirst(page, 6*time.Second, Selectors.TabVideo...); err == nil {
			_ = browser.SafeClick(tab, 5*time.Second)
			browser.HumanDelay(500, 1000)
		}
	}

	// 2. Upload media files.
	log.Printf("[xiaohongshu] 正在定位文件上传控件...")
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
	log.Printf("[xiaohongshu] 已选择素材 (%d 个)，等待上传处理...", len(files))

	// Wait for title input to appear, and for video upload to actually finish ("重新上传").
	titleEl, err := browser.FindFirst(page, 3*time.Minute, Selectors.TitleInput...)
	if err != nil {
		return fail("wait_upload", err)
	}
	if draft.MediaType != platform.MediaImages && a.PublishURLOverride == "" {
		log.Printf("[xiaohongshu] 等待视频上传至 100%%...")
		if _, err := browser.FindFirst(page, 5*time.Minute, Selectors.UploadDone...); err != nil {
			return fail("wait_upload_done", err)
		}
	}
	log.Printf("[xiaohongshu] 素材上传 100%% 就绪，开始填写封面/标题/正文...")
	browser.HumanDelay(800, 1500)
	dismissPopups(page)

	// 3. Optional custom cover upload (for video).
	if draft.CoverPath != "" && draft.MediaType != platform.MediaImages {
		log.Printf("[xiaohongshu] 正在上传自定义封面...")
		if err := uploadCover(page, draft.CoverPath); err != nil {
			return fail("upload_cover", err)
		}
		log.Printf("[xiaohongshu] 自定义封面上传完成")
	}

	// 4. Fill title.
	if err := titleEl.SelectAllText(); err == nil {
		_ = titleEl.Input(draft.Title)
	} else if err := titleEl.Input(draft.Title); err != nil {
		return fail("fill_title", err)
	}
	browser.HumanDelay(400, 800)

	// 5. Fill description and bind #tags via autocomplete.
	if draft.Desc != "" || len(draft.Tags) > 0 {
		editor, err := browser.FindFirst(page, 10*time.Second, Selectors.ContentEditor...)
		if err != nil {
			return fail("find_editor", err)
		}
		_ = editor.Click(proto.InputMouseButtonLeft, 1)
		browser.HumanDelay(300, 600)
		if draft.Desc != "" {
			if err := editor.Input(draft.Desc); err != nil {
				return fail("fill_desc", err)
			}
			_ = page.Keyboard.Press(input.Enter)
		}
		for _, tag := range draft.Tags {
			_ = editor.Input("#" + tag)
			browser.HumanDelay(600, 1100)
			if opt, err := browser.FindFirst(page, 2500*time.Millisecond, Selectors.TopicDropdown...); err == nil {
				_ = opt.Click(proto.InputMouseButtonLeft, 1)
			} else {
				_ = editor.Input(" ")
			}
			browser.HumanDelay(300, 600)
		}
	}

	// 6. Optional POI, AI declaration, Original declaration, Visibility.
	if draft.POI != "" {
		fillPOI(page, draft.POI)
	}
	if draft.AIGenerated {
		if el, err := browser.FindFirst(page, 2*time.Second, Selectors.AIGeneratedOpt...); err == nil {
			_ = browser.SafeClick(el, 3*time.Second)
			browser.HumanDelay(300, 600)
		}
	}
	if draft.Original {
		if el, err := browser.FindFirst(page, 2*time.Second, Selectors.OriginalOpt...); err == nil {
			_ = browser.SafeClick(el, 3*time.Second)
			browser.HumanDelay(300, 600)
		}
	}
	if draft.Visibility == platform.VisibilityPrivate {
		if el, err := browser.FindFirst(page, 2*time.Second, Selectors.VisibilitySelf...); err == nil {
			_ = browser.SafeClick(el, 3*time.Second)
			browser.HumanDelay(300, 600)
		}
	}

	// 7. Submit according to Mode (draft / schedule / publish).
	log.Printf("[xiaohongshu] 准备提交 (mode=%s)...", mode)
	switch mode {
	case platform.ModeDraft:
		if !clickShadowPublishBtn(page, "暂存离开") {
			btn, err := browser.FindFirst(page, 8*time.Second, Selectors.SubmitDraft...)
			if err != nil {
				return fail("submit_draft", err)
			}
			if err := browser.SafeClick(btn, 8*time.Second); err != nil {
				return fail("click_draft", err)
			}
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

		if !clickShadowPublishBtn(page, "定时发布") && !clickShadowPublishBtn(page, "发布") {
			btn, err := browser.FindFirst(page, 8*time.Second, Selectors.SubmitPublish...)
			if err != nil {
				return fail("submit_schedule", err)
			}
			if err := browser.SafeClick(btn, 8*time.Second); err != nil {
				return fail("click_schedule", err)
			}
		}
	default:
		if !clickShadowPublishBtn(page, "发布") {
			btn, err := browser.FindFirst(page, 8*time.Second, Selectors.SubmitPublish...)
			if err != nil {
				return fail("submit_publish", err)
			}
			if err := browser.SafeClick(btn, 8*time.Second); err != nil {
				return fail("click_publish", err)
			}
		}
	}

	// 8. Wait for confirmation toast or URL transition.
	if _, err := browser.FindFirst(page, 20*time.Second, Selectors.PublishSuccess...); err != nil {
		// Fallback: check if URL changed away from /publish/publish
		if info, infoErr := page.Info(); infoErr == nil && !strings.Contains(info.URL, "/publish/publish") {
			res.URL = info.URL
			return res, nil
		}
		return fail("confirm_publish", err)
	}
	if info, err := page.Info(); err == nil {
		res.URL = info.URL
	}
	return res, nil
}

func uploadCover(page *rod.Page, coverPath string) error {
	btn, err := browser.FindFirst(page, 4*time.Second, Selectors.CoverEditBtn...)
	if err != nil {
		return err
	}
	if err := browser.SafeClick(btn, 4*time.Second); err != nil {
		return err
	}
	browser.HumanDelay(600, 1000)
	if tab, err := browser.FindFirst(page, 3*time.Second, Selectors.CoverUploadTab...); err == nil {
		_ = browser.SafeClick(tab, 3*time.Second)
		browser.HumanDelay(400, 700)
	}
	fileIn, err := browser.FindFirst(page, 5*time.Second, Selectors.CoverFileInput...)
	if err != nil {
		return err
	}
	if err := fileIn.Timeout(15 * time.Second).SetFiles([]string{coverPath}); err != nil {
		return err
	}
	browser.HumanDelay(1200, 2000)
	if okBtn, err := browser.FindFirst(page, 5*time.Second, Selectors.CoverConfirmBtn...); err == nil {
		_ = browser.SafeClick(okBtn, 5*time.Second)
		browser.HumanDelay(500, 900)
	}
	return nil
}

func dismissPopups(page *rod.Page) {
	if btn, err := browser.FindFirst(page, 2*time.Second, browser.Selector{TextTag: "button", TextRegex: "我知道了"}); err == nil {
		_ = browser.SafeClick(btn, 2*time.Second)
		browser.HumanDelay(300, 600)
	}
}

func clickShadowPublishBtn(page *rod.Page, label string) bool {
	// 1. Try open shadowRoot first.
	res, err := page.Timeout(3*time.Second).Eval(`(label) => {
		const host = document.querySelector('xhs-publish-btn');
		if (!host || !host.shadowRoot) return false;
		const btns = host.shadowRoot.querySelectorAll('button, div, span');
		for (const b of btns) {
			const txt = (b.innerText || b.textContent || '').trim();
			if (txt === label || txt.includes(label)) {
				b.click();
				return true;
			}
		}
		return false;
	}`, label)
	if err == nil && res != nil && res.Value.Bool() {
		return true
	}

	// 2. Fallback for closed shadowRoot: real mouse click on <xhs-publish-btn> bounding box.
	// Layout inside <xhs-publish-btn>: [暂存离开 (left)] [发布 (right)].
	host, err := page.Timeout(5 * time.Second).Element("xhs-publish-btn")
	if err != nil || host == nil {
		return false
	}
	shape, err := host.Timeout(3 * time.Second).Shape()
	if err != nil || shape == nil {
		return false
	}
	box := shape.Box()
	if box == nil || box.Width <= 0 || box.Height <= 0 {
		return false
	}
	x := box.X + box.Width*0.75
	if box.Width > 320 {
		// Full-width container with the two buttons centered side-by-side (~140px apart).
		if strings.Contains(label, "暂存") || strings.Contains(label, "草稿") {
			x = box.X + box.Width*0.5 - 70
		} else {
			x = box.X + box.Width*0.5 + 70
		}
	} else if strings.Contains(label, "暂存") || strings.Contains(label, "草稿") {
		x = box.X + box.Width*0.25
	}
	pt := proto.Point{
		X: x,
		Y: box.Y + box.Height*0.5,
	}
	if err := page.Mouse.MoveLinear(pt, 5); err != nil {
		return false
	}
	if err := page.Mouse.Click(proto.InputMouseButtonLeft, 1); err != nil {
		return false
	}
	return true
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
			browser.HumanDelay(300, 600)
		}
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

	page, err := sess.NewStealthPage("https://creator.xiaohongshu.com/new/note-manager")
	if err != nil {
		return nil, err
	}
	defer page.Close()

	browser.HumanDelay(2500, 3500)
	if info, err := page.Info(); err == nil && strings.Contains(info.URL, "/login") {
		return nil, fmt.Errorf("小红书登录态已过期，请先运行 pubcast login --platform xiaohongshu")
	}

	// Scroll to load additional items.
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
		const cards = document.querySelectorAll('.note, .note-item, [class*="note-card"], [class*="noteItem"], [class*="info-wrapper"], [class*="content-item"]');
		for (const c of cards) {
			const tEl = c.querySelector('.title, [class*="title"], a');
			const timeEl = c.querySelector('.time, [class*="time"], [class*="date"]');
			const stEl = c.querySelector('.status, [class*="status"], [class*="tag"]');
			if (tEl && tEl.innerText) {
				push(tEl.innerText, timeEl ? timeEl.innerText : '', stEl ? stEl.innerText : '');
			}
			if (items.length >= limit) break;
		}
		if (items.length === 0) {
			const all = document.querySelectorAll('[class*="title"], .title');
			for (const el of all) {
				const txt = (el.innerText || '').trim();
				if (txt.length >= 4 && txt.length <= 80) {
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
		shot := sess.CaptureDebug(page, "xhs_list_posts_empty")
		return nil, fmt.Errorf("未从笔记管理页提取到作品列表（现场截图: %s）", shot)
	}
	out := make([]platform.Post, 0, len(raw))
	for _, r := range raw {
		out = append(out, platform.Post{
			Platform: platform.Xiaohongshu,
			Title:    r.Title,
			Time:     r.Time,
			Status:   r.Status,
		})
	}
	return out, nil
}

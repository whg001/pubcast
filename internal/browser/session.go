package browser

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
	"github.com/go-rod/stealth"
)

// Options configures how a browser session is launched or attached.
type Options struct {
	ProfileDir     string
	CDPURL         string
	Headless       bool
	Proxy          string
	DebugDir       string
	SlowMotion     time.Duration
	ExecutablePath string
	UserAgent      string
}

// Session wraps a Rod browser instance and manages its lifecycle cleanly.
type Session struct {
	Browser    *rod.Browser
	launcher   *launcher.Launcher
	attached   bool
	persistent bool
	debugDir   string
}

// Open launches a persistent Chromium/Chrome session or attaches to an existing CDP endpoint.
func Open(ctx context.Context, opts Options) (*Session, error) {
	if opts.CDPURL != "" {
		wsURL, err := launcher.ResolveURL(opts.CDPURL)
		if err != nil {
			return nil, fmt.Errorf("连接 CDP (%s) 失败: %w", opts.CDPURL, err)
		}
		b := rod.New().ControlURL(wsURL).Context(ctx)
		if opts.SlowMotion > 0 {
			b = b.SlowMotion(opts.SlowMotion)
		}
		if err := b.Connect(); err != nil {
			return nil, fmt.Errorf("CDP Connect 失败: %w", err)
		}
		return &Session{Browser: b, attached: true, debugDir: opts.DebugDir}, nil
	}

	l := launcher.New().
		Headless(opts.Headless).
		Leakless(false).
		Set("disable-blink-features", "AutomationControlled").
		Set("no-first-run").
		Set("no-default-browser-check").
		Set("disable-infobars").
		Set("window-size", "1440,900")

	if bin := resolveChromePath(opts.ExecutablePath); bin != "" {
		l = l.Bin(bin)
	}
	if opts.ProfileDir != "" {
		if err := os.MkdirAll(opts.ProfileDir, 0o755); err != nil {
			return nil, fmt.Errorf("创建浏览器 Profile 目录失败: %w", err)
		}
		cleanStaleSingletonLocks(opts.ProfileDir)
		l = l.UserDataDir(opts.ProfileDir)
	}
	if opts.Proxy != "" {
		l = l.Proxy(opts.Proxy)
	}

	u, err := l.Launch()
	if err != nil {
		return nil, fmt.Errorf("启动浏览器失败: %w", err)
	}
	b := rod.New().ControlURL(u).Context(ctx)
	if opts.SlowMotion > 0 {
		b = b.SlowMotion(opts.SlowMotion)
	}
	if err := b.Connect(); err != nil {
		l.Kill()
		return nil, fmt.Errorf("连接浏览器失败: %w", err)
	}
	return &Session{
		Browser:    b,
		launcher:   l,
		persistent: opts.ProfileDir != "",
		debugDir:   opts.DebugDir,
	}, nil
}

// cleanStaleSingletonLocks removes leftover Chrome SingletonLock/Cookie/Socket symlinks
// when the recorded PID is no longer alive (e.g. after Ctrl+C or a crashed run).
func cleanStaleSingletonLocks(profileDir string) {
	lockPath := filepath.Join(profileDir, "SingletonLock")
	target, err := os.Readlink(lockPath)
	if err != nil {
		// If it's a regular file (not symlink) or doesn't exist, leave non-existent alone.
		if os.IsNotExist(err) {
			return
		}
	} else if dash := strings.LastIndex(target, "-"); dash >= 0 {
		if pid, parseErr := strconv.Atoi(target[dash+1:]); parseErr == nil && pid > 0 {
			if isProcessAlive(pid) {
				return
			}
			log.Printf("[browser] 检测到过期 SingletonLock (pid=%d 已退出)，已自动清理", pid)
		}
	}
	for _, name := range []string{"SingletonLock", "SingletonCookie", "SingletonSocket"} {
		_ = os.Remove(filepath.Join(profileDir, name))
	}
}

func isProcessAlive(pid int) bool {
	if runtime.GOOS == "windows" {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// Close closes the browser only if this Session launched it (never kills user's CDP Chrome).
// For persistent profiles, it deliberately skips launcher.Cleanup() which would delete UserDataDir.
func (s *Session) Close() {
	if s == nil {
		return
	}
	if !s.attached {
		if s.Browser != nil {
			_ = s.Browser.Close()
		}
		if s.launcher != nil {
			if s.persistent {
				// Give Chrome a brief moment to flush cookies/storage to disk, then ensure process exits
				// so SingletonLock is released without deleting UserDataDir.
				time.Sleep(300 * time.Millisecond)
				s.launcher.Kill()
			} else {
				s.launcher.Cleanup()
			}
		}
	}
}

// NewStealthPage opens a new tab with anti-webdriver stealth scripts injected.
func (s *Session) NewStealthPage(url string) (*rod.Page, error) {
	page, err := stealth.Page(s.Browser)
	if err != nil {
		return nil, fmt.Errorf("创建浏览器标签页失败: %w", err)
	}
	return s.initPage(page, url)
}

// NewPage opens a standard tab without legacy stealth JS injection (for sites like mp.weixin.qq.com
// where go-rod/stealth breaks page rendering while --disable-blink-features=AutomationControlled suffices).
func (s *Session) NewPage(url string) (*rod.Page, error) {
	page, err := s.Browser.Page(proto.TargetCreateTarget{URL: ""})
	if err != nil {
		return nil, fmt.Errorf("创建浏览器标签页失败: %w", err)
	}
	return s.initPage(page, url)
}

func (s *Session) initPage(page *rod.Page, url string) (*rod.Page, error) {
	_ = page.SetViewport(&proto.EmulationSetDeviceMetricsOverride{
		Width:             1440,
		Height:            900,
		DeviceScaleFactor: 1,
	})
	if url != "" {
		if err := page.Timeout(30 * time.Second).Navigate(url); err != nil {
			return nil, fmt.Errorf("打开页面 %s 失败: %w", url, err)
		}
		_ = page.Timeout(15 * time.Second).WaitLoad()
	}
	return page, nil
}

// SafeClick clicks an element with a bounded timeout, falling back to DOM click if obscured.
func SafeClick(el *rod.Element, timeout time.Duration) error {
	if el == nil {
		return fmt.Errorf("nil element")
	}
	if err := el.Timeout(timeout).Click(proto.InputMouseButtonLeft, 1); err == nil {
		return nil
	}
	_, err := el.Timeout(timeout).Eval(`() => { this.scrollIntoView({block:'center'}); this.click(); }`)
	return err
}

// CaptureDebug saves a full-page PNG screenshot and HTML snapshot for post-mortem debugging.
func (s *Session) CaptureDebug(page *rod.Page, label string) string {
	if page == nil {
		return ""
	}
	dir := s.debugDir
	if dir == "" {
		dir = filepath.Join(os.TempDir(), "pubcast-debug")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ""
	}
	safeLabel := strings.NewReplacer("/", "_", " ", "_", ":", "_").Replace(label)
	ts := time.Now().Format("20060102-150405")
	pngPath := filepath.Join(dir, fmt.Sprintf("%s-%s.png", ts, safeLabel))
	htmlPath := filepath.Join(dir, fmt.Sprintf("%s-%s.html", ts, safeLabel))

	if data, err := page.Timeout(5*time.Second).Screenshot(false, nil); err == nil {
		_ = os.WriteFile(pngPath, data, 0o644)
	}
	if html, err := page.Timeout(5 * time.Second).HTML(); err == nil {
		_ = os.WriteFile(htmlPath, []byte(html), 0o644)
	}
	return pngPath
}

// SelectorStrategy defines a resilient locator candidate.
type Selector struct {
	CSS   string
	XPath string
	// Text matches elements of CSS tag (or "*") containing TextRegex via Rod's ElementR.
	TextTag   string
	TextRegex string
}

// FindFirst tries multiple selector strategies until one matches or timeout expires.
func FindFirst(page *rod.Page, timeout time.Duration, candidates ...Selector) (*rod.Element, error) {
	deadline := time.Now().Add(timeout)
	for {
		for _, c := range candidates {
			el, ok := trySelector(page, c)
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

func trySelector(page *rod.Page, c Selector) (*rod.Element, bool) {
	short := page.Timeout(400 * time.Millisecond)
	switch {
	case c.TextRegex != "":
		tag := c.TextTag
		if tag == "" {
			tag = "*"
		}
		el, err := short.ElementR(tag, c.TextRegex)
		if err == nil && el != nil {
			return el.CancelTimeout(), true
		}
	case c.XPath != "":
		el, err := short.ElementX(c.XPath)
		if err == nil && el != nil {
			return el.CancelTimeout(), true
		}
	case c.CSS != "":
		el, err := short.Element(c.CSS)
		if err == nil && el != nil {
			return el.CancelTimeout(), true
		}
	}
	return nil, false
}

// HumanDelay sleeps a randomized duration between minMs and maxMs milliseconds.
func HumanDelay(minMs, maxMs int) {
	if maxMs <= minMs {
		time.Sleep(time.Duration(minMs) * time.Millisecond)
		return
	}
	d := minMs + rand.Intn(maxMs-minMs)
	time.Sleep(time.Duration(d) * time.Millisecond)
}

// WaitHumanIntervention pauses automation so a human can solve a captcha, 2FA, or QR login.
func WaitHumanIntervention(ctx context.Context, reason string, check func() bool, timeout time.Duration) error {
	msg := fmt.Sprintf("[需要人工介入] %s（最长等待 %s，完成后将自动继续）", reason, timeout)
	log.Println(msg)
	notifyWebhook(msg)

	deadline := time.Now().Add(timeout)
	ticker := time.NewTicker(1500 * time.Millisecond)
	defer ticker.Stop()

	for {
		if check() {
			log.Println("[人工介入完成] 检测到状态已就绪，继续执行...")
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("等待人工介入超时(%s): %s", timeout, reason)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func notifyWebhook(text string) {
	webhook := strings.TrimSpace(os.Getenv("PUBCAST_NOTIFY_WEBHOOK"))
	if webhook == "" {
		return
	}
	payload, _ := json.Marshal(map[string]any{
		"msg_type": "text",
		"content":  map[string]string{"text": text},
		"text":     text,
	})
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Post(webhook, "application/json", bytes.NewReader(payload))
	if err == nil && resp != nil {
		_ = resp.Body.Close()
	}
}

func resolveChromePath(explicit string) string {
	if explicit != "" {
		if _, err := os.Stat(explicit); err == nil {
			return explicit
		}
	}
	if envBin := os.Getenv("PUBCAST_CHROME_BIN"); envBin != "" {
		if _, err := os.Stat(envBin); err == nil {
			return envBin
		}
	}
	if path, found := launcher.LookPath(); found {
		return path
	}
	if runtime.GOOS == "darwin" {
		macPaths := []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		}
		for _, p := range macPaths {
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	return ""
}

// IsNotFound checks whether an error came from a missing element or timeout.
func IsNotFound(err error) bool {
	return err != nil && (errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "超时"))
}

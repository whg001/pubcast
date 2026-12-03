package browser

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestOpenStealthFindFirstAndDebugScreenshot(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html>
<html><body>
  <input placeholder="填写标题" />
  <button class="publish-btn">立即发布</button>
</body></html>`))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	debugDir := t.TempDir()
	profileDir := t.TempDir()
	sess, err := Open(ctx, Options{
		ProfileDir: profileDir,
		Headless:   true,
		DebugDir:   debugDir,
	})
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer sess.Close()

	page, err := sess.NewStealthPage(srv.URL)
	if err != nil {
		t.Fatalf("NewStealthPage failed: %v", err)
	}
	defer page.Close()

	// Verify FindFirst works with CSS and Text fallback.
	btn, err := FindFirst(page, 5*time.Second,
		Selector{CSS: ".non-existent"},
		Selector{TextTag: "button", TextRegex: "立即发布"},
	)
	if err != nil {
		t.Fatalf("FindFirst failed: %v", err)
	}
	txt, err := btn.Text()
	if err != nil || txt != "立即发布" {
		t.Fatalf("unexpected button text=%q err=%v", txt, err)
	}

	// Verify debug screenshot capture writes a non-empty PNG.
	shot := sess.CaptureDebug(page, "smoke_test")
	if shot == "" {
		t.Fatal("expected non-empty screenshot path")
	}
	info, err := os.Stat(shot)
	if err != nil || info.Size() == 0 {
		t.Fatalf("screenshot missing or empty: %v", err)
	}

	// Verify persistent ProfileDir is preserved (not wiped) after Close().
	page.Close()
	sess.Close()
	if _, err := os.Stat(profileDir); err != nil {
		t.Fatalf("persistent ProfileDir was deleted on Close: %v", err)
	}
}

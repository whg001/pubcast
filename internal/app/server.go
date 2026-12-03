package app

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
)

func ListenAndServe(addr, defaultCookie string) error {
	if addr == "" {
		addr = DefaultListen
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "platforms": SupportedPlatforms()})
	})
	mux.HandleFunc("/v1/platforms", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "platforms": SupportedPlatforms()})
	})
	mux.HandleFunc("/v1/check", func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Query().Get("platform")
		acc := r.URL.Query().Get("account")
		cookie := r.URL.Query().Get("cookie")
		cdp := r.URL.Query().Get("cdp_url")
		proxy := r.URL.Query().Get("proxy")
		if cookie == "" {
			cookie = defaultCookie
		}
		resp := CheckAuth(p, acc, cookie, cdp, proxy)
		writeJSON(w, http.StatusOK, resp)
	})
	mux.HandleFunc("/v1/preview", handlePreview)
	mux.HandleFunc("/v1/collections", func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Query().Get("platform")
		acc := r.URL.Query().Get("account")
		cookie := r.URL.Query().Get("cookie")
		if cookie == "" {
			cookie = defaultCookie
		}
		resp := ListCollectionsForPlatform(p, acc, cookie)
		status := http.StatusOK
		if !resp.OK {
			status = http.StatusBadRequest
		}
		writeJSON(w, status, resp)
	})
	mux.HandleFunc("/v1/upload", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, UploadResponse{Error: "仅支持 POST"})
			return
		}
		req, err := readRequest(r)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, UploadResponse{Error: err.Error()})
			return
		}
		if req.Cookie == "" {
			req.Cookie = defaultCookie
		}
		resp := Upload(req)
		status := http.StatusOK
		if !resp.OK {
			status = http.StatusBadRequest
		}
		writeJSON(w, status, resp)
	})
	log.Printf("pubcast 监听 %s", addr)
	log.Printf("  GET  /health")
	log.Printf("  GET  /v1/platforms")
	log.Printf("  GET  /v1/check")
	log.Printf("  GET  /v1/collections")
	log.Printf("  POST /v1/preview")
	log.Printf("  POST /v1/upload")
	return http.ListenAndServe(addr, localOnly(mux))
}

func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.RemoteAddr
		if i := strings.LastIndex(host, ":"); i >= 0 {
			host = host[:i]
		}
		host = strings.Trim(host, "[]")
		if host != "127.0.0.1" && host != "::1" && host != "localhost" {
			http.Error(w, "仅允许本机访问", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func handlePreview(w http.ResponseWriter, r *http.Request) {
	req, err := readRequest(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, PreviewResponse{Error: err.Error()})
		return
	}
	if req.Dir == "" {
		req.Dir = r.URL.Query().Get("dir")
	}
	writeJSON(w, http.StatusOK, Preview(req))
}

func readRequest(r *http.Request) (UploadRequest, error) {
	var req UploadRequest
	if r.Method == http.MethodGet {
		req.Platform = r.URL.Query().Get("platform")
		req.Account = r.URL.Query().Get("account")
		req.Dir = r.URL.Query().Get("dir")
		req.File = r.URL.Query().Get("file")
		req.CoverDir = r.URL.Query().Get("cover_dir")
		req.Cookie = r.URL.Query().Get("cookie")
		return req, nil
	}
	if r.Body == nil {
		return req, fmt.Errorf("缺少 JSON body")
	}
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return req, fmt.Errorf("JSON 解析失败: %w", err)
	}
	return req, nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

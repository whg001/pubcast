package bilibili

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/imroc/req/v3"
	"github.com/tidwall/gjson"
)

type cookieFile struct {
	Data struct {
		AccessToken string `json:"access_token"`
		CookieInfo  struct {
			Cookies []struct {
				Name  string `json:"name"`
				Value string `json:"value"`
			} `json:"cookies"`
		} `json:"cookie_info"`
	} `json:"data"`
}

type Client struct {
	CookiePath  string
	Threads     int
	cookie      string
	csrf        string
	accessToken string
	Uname       string
	http        *req.Client
}

func Open(cookiePath string, threads int) (*Client, error) {
	raw, err := os.ReadFile(cookiePath)
	if err != nil || len(raw) == 0 {
		return nil, fmt.Errorf("账号文件不存在，请先运行 pubcast login")
	}
	var info cookieFile
	if err := json.Unmarshal(raw, &info); err != nil {
		return nil, fmt.Errorf("账号文件无法解析: %w", err)
	}
	var cookie, csrf string
	for _, c := range info.Data.CookieInfo.Cookies {
		cookie += c.Name + "=" + c.Value + ";"
		if c.Name == "bili_jct" {
			csrf = c.Value
		}
	}
	if cookie == "" {
		return nil, fmt.Errorf("账号文件里没有 cookie")
	}
	httpClient := req.C().SetTimeout(90 * time.Second).SetCommonHeaders(map[string]string{
		"user-agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
		"cookie":     cookie,
		"Connection": "keep-alive",
	})
	resp, err := httpClient.R().Get("https://api.bilibili.com/x/web-interface/nav")
	if err != nil {
		return nil, fmt.Errorf("校验登录失败: %w", err)
	}
	uname := gjson.ParseBytes(resp.Bytes()).Get("data.uname").String()
	if uname == "" {
		return nil, fmt.Errorf("账号已失效，请重新 login")
	}
	if threads <= 0 {
		threads = 4
	}
	return &Client{
		CookiePath:  cookiePath,
		Threads:     threads,
		cookie:      cookie,
		csrf:        csrf,
		accessToken: info.Data.AccessToken,
		Uname:       uname,
		http:        httpClient,
	}, nil
}

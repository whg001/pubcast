package bilibili

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	qrcodeTerminal "github.com/Baozisoftware/qrcode-terminal-go"
	"github.com/tidwall/gjson"
)

const (
	appkey = "4409e2ce8ffd12b8"
	appsec = "59b43e04ad6965f34319062b478f83dd"
)

func Login(cookiePath string) error {
	if cookiePath == "" {
		return fmt.Errorf("缺少账号文件路径")
	}
	if err := os.MkdirAll(filepath.Dir(cookiePath), 0o700); err != nil {
		return err
	}
	fmt.Println("请最大化窗口，以确保二维码完整显示，回车继续")
	fmt.Scanln()
	loginURL, authCode, err := tvQRCode()
	if err != nil {
		return err
	}
	qrcodeTerminal.New().Get([]byte(loginURL)).Print()
	fmt.Println("或将此链接复制到手机 B 站打开:", loginURL)
	return pollLogin(authCode, cookiePath)
}

func tvQRCode() (string, string, error) {
	data := map[string]string{
		"local_id": "0",
		"ts":       fmt.Sprintf("%d", time.Now().Unix()),
	}
	signParams(&data)
	resp, err := http.Post(
		"https://passport.bilibili.com/x/passport-tv-login/qrcode/auth_code",
		"application/x-www-form-urlencoded",
		strings.NewReader(formString(data)),
	)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", "", err
	}
	parsed := gjson.ParseBytes(body)
	if parsed.Get("code").Int() != 0 {
		return "", "", fmt.Errorf("获取二维码失败: %s", body)
	}
	return parsed.Get("data.url").String(), parsed.Get("data.auth_code").String(), nil
}

func pollLogin(authCode, cookiePath string) error {
	client := http.Client{}
	for {
		data := map[string]string{
			"auth_code": authCode,
			"local_id":  "0",
			"ts":        fmt.Sprintf("%d", time.Now().Unix()),
		}
		signParams(&data)
		resp, err := client.Post(
			"http://passport.bilibili.com/x/passport-tv-login/qrcode/poll",
			"application/x-www-form-urlencoded",
			strings.NewReader(formString(data)),
		)
		if err != nil {
			return err
		}
		raw, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return err
		}
		if gjson.ParseBytes(raw).Get("code").Int() == 0 {
			if err := os.WriteFile(cookiePath, raw, 0o600); err != nil {
				return err
			}
			fmt.Println("登录成功，账号已写入", cookiePath)
			return nil
		}
		time.Sleep(3 * time.Second)
	}
}

func signParams(params *map[string]string) {
	(*params)["appkey"] = appkey
	keys := make([]string, 0, len(*params))
	for k := range *params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var query string
	for _, k := range keys {
		query += k + "=" + url.QueryEscape((*params)[k]) + "&"
	}
	query = query[:len(query)-1] + appsec
	sum := md5.Sum([]byte(query))
	(*params)["sign"] = hex.EncodeToString(sum[:])
}

func formString(params map[string]string) string {
	var query string
	for k, v := range params {
		query += k + "=" + v + "&"
	}
	return query[:len(query)-1]
}

func signPayload(data, secret string) string {
	sum := md5.Sum([]byte(data + secret))
	return hex.EncodeToString(sum[:])
}

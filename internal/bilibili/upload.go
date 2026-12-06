package bilibili

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/imroc/req/v3"
	"github.com/panjf2000/ants/v2"
	"github.com/schollz/progressbar/v3"
	"github.com/tidwall/gjson"
)

type SubmitInput struct {
	VideoPath       string
	CoverPath       string
	Title           string
	Desc            string
	Tag             string
	Tid             int64
	Copyright       int64
	Source          string
	NoDisturbance   int64
	DTime           int64
	CollectionID    int64
	CollectionTitle string
	SubmitAPI       string // auto(默认先web后app) | web | app
}

type SubmitResult struct {
	Aid  int
	Bvid string
	Cid  int64
}

type preUpInfo struct {
	Auth      string `json:"auth"`
	BizId     int64  `json:"biz_id"`
	ChunkSize int64  `json:"chunk_size"`
	Endpoint  string `json:"endpoint"`
	UposUri   string `json:"upos_uri"`
}

type upInfo struct {
	UploadId string `json:"upload_id"`
}

type part struct {
	PartNumber int64  `json:"partNumber"`
	ETag       string `json:"eTag"`
}

func (c *Client) Submit(in SubmitInput) (*SubmitResult, error) {
	info, err := os.Stat(in.VideoPath)
	if err != nil {
		return nil, fmt.Errorf("打开视频失败: %w", err)
	}
	coverURL, err := c.uploadCover(in.CoverPath)
	if err != nil {
		return nil, err
	}
	pre, err := c.preupload(path.Base(in.VideoPath), info.Size())
	if err != nil {
		return nil, err
	}
	if err := c.uploadFile(in.VideoPath, info.Size(), pre); err != nil {
		return nil, err
	}
	biliName := strings.Split(strings.Split(strings.Split(pre.UposUri, "//")[1], "/")[1], ".")[0]
	if in.Copyright == 0 {
		in.Copyright = 1
	}

	var result *SubmitResult
	switch resolveSubmitAPI(in.SubmitAPI) {
	case "app":
		result, err = c.submitViaApp(in, biliName, pre.BizId, coverURL)
	case "web":
		result, err = c.submitViaWeb(in, biliName, pre.BizId, coverURL)
	default:
		result, err = c.submitViaWeb(in, biliName, pre.BizId, coverURL)
		if err != nil {
			log.Printf("[bilibili] web 接口提交失败 (%v)，回退历史 app 接口重试...", err)
			result, err = c.submitViaApp(in, biliName, pre.BizId, coverURL)
		}
	}
	if err != nil {
		return nil, err
	}
	if in.CollectionID != 0 {
		title := in.CollectionTitle
		if title == "" {
			title = in.Title
		}
		if err := c.AddToCollection(in.CollectionID, int64(result.Aid), result.Cid, title); err != nil {
			return result, err
		}
	}
	return result, nil
}

func resolveSubmitAPI(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "app":
		return "app"
	case "web":
		return "web"
	default:
		return "auto"
	}
}

func (c *Client) submitViaWeb(in SubmitInput, biliName string, cid int64, coverURL string) (*SubmitResult, error) {
	addreq := map[string]any{
		"copyright":          in.Copyright,
		"cover":              coverURL,
		"title":              in.Title,
		"tid":                in.Tid,
		"tag":                in.Tag,
		"desc_format_id":     9999,
		"desc":               in.Desc,
		"dynamic":            "",
		"interactive":        0,
		"videos": []map[string]any{{
			"filename": biliName,
			"title":    path.Base(in.VideoPath),
			"desc":     "",
			"cid":      cid,
		}},
		"act_reserve_create": 0,
		"no_disturbance":     in.NoDisturbance,
		"no_reprint":         0,
		"subtitle":           map[string]any{"open": 0, "lan": ""},
		"dolby":              0,
		"lossless_music":     0,
		"web_os":             1,
		"csrf":               c.csrf,
		"dtime":              in.DTime,
	}
	if in.Source != "" {
		addreq["source"] = in.Source
	}
	resp, err := c.http.R().
		SetHeaders(map[string]string{
			"Origin":  "https://member.bilibili.com",
			"Referer": "https://member.bilibili.com/platform/upload/video/frame",
		}).
		SetQueryParams(map[string]string{
			"t":    strconv.FormatInt(time.Now().UnixMilli(), 10),
			"csrf": c.csrf,
		}).
		SetBodyJsonMarshal(addreq).
		Post("https://member.bilibili.com/x/vu/web/add/v3")
	if err != nil {
		return nil, err
	}
	parsed := gjson.ParseBytes(resp.Bytes())
	if parsed.Get("code").Int() != 0 {
		return nil, fmt.Errorf("网页投稿失败(code=%d): %s", parsed.Get("code").Int(), parsed.Get("message").String())
	}
	return &SubmitResult{
		Aid:  int(parsed.Get("data.aid").Int()),
		Bvid: parsed.Get("data.bvid").String(),
		Cid:  cid,
	}, nil
}

func (c *Client) submitViaApp(in SubmitInput, biliName string, cid int64, coverURL string) (*SubmitResult, error) {
	addreq := map[string]any{
		"copyright":      in.Copyright,
		"cover":          coverURL,
		"title":          in.Title,
		"Tid":            in.Tid,
		"Tag":            in.Tag,
		"desc_format_id": 16,
		"desc":           in.Desc,
		"dynamic":        "",
		"interactive":    0,
		"videos": []map[string]any{{
			"filename": biliName,
			"title":    path.Base(in.VideoPath),
			"desc":     "",
			"cid":      cid,
		}},
		"act_reserve_create": 0,
		"no_disturbance":     in.NoDisturbance,
		"no_reprint":         0,
		"subtitle":           map[string]any{"open": 0, "lan": ""},
		"dolby":              0,
		"lossless_music":     0,
		"csrf":               c.csrf,
		"dtime":              in.DTime,
	}
	if in.Source != "" {
		addreq["Source"] = in.Source
	}

	payload := map[string]string{
		"csrf":         c.csrf,
		"access_key":   c.accessToken,
		"appkey":       appkey,
		"build":        "7800300",
		"c_locale":     "zh-Hans_CN",
		"channel":      "bili",
		"disable_rcmd": "0",
		"mobi_app":     "android",
		"platform":     "android",
		"s_locale":     "zh-Hans_CN",
		"statistics":   "\"appId\":1,\"platform\":3,\"version\":\"7.80.0\",\"abtest\":\"",
		"ts":           strconv.FormatInt(time.Now().Unix(), 10),
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	payload["sign"] = signPayload(string(encoded), appsec)
	resp, err := c.http.R().SetQueryParams(payload).SetBodyJsonMarshal(addreq).Post("https://member.bilibili.com/x/vu/app/add")
	if err != nil {
		return nil, err
	}
	parsed := gjson.ParseBytes(resp.Bytes())
	if parsed.Get("code").Int() != 0 {
		return nil, fmt.Errorf("投稿失败(code=%d): %s", parsed.Get("code").Int(), parsed.Get("message").String())
	}
	return &SubmitResult{
		Aid:  int(parsed.Get("data.aid").Int()),
		Bvid: parsed.Get("data.bvid").String(),
		Cid:  cid,
	}, nil
}

func (c *Client) preupload(name string, size int64) (*preUpInfo, error) {
	var pre preUpInfo
	resp, err := c.http.R().SetQueryParams(map[string]string{
		"probe_version": "20211012",
		"upcdn":         "bda2",
		"zone":          "cs",
		"name":          name,
		"r":             "upos",
		"profile":       "ugcfx/bup",
		"ssl":           "0",
		"version":       "2.10.4.0",
		"build":         "2100400",
		"size":          strconv.FormatInt(size, 10),
		"webVersion":    "2.0.0",
	}).SetResult(&pre).Get("https://member.bilibili.com/preupload")
	if err != nil {
		return nil, err
	}
	if pre.UposUri == "" {
		return nil, fmt.Errorf("preupload 失败: %s", resp.String())
	}
	return &pre, nil
}

func (c *Client) uploadFile(videoPath string, size int64, pre *preUpInfo) error {
	uploadBase := fmt.Sprintf("https:%s/%s", pre.Endpoint, strings.Split(pre.UposUri, "//")[1])
	metaURI := c.metaUposURI()
	var info upInfo
	_, err := c.http.R().SetHeader("X-Upos-Auth", pre.Auth).SetQueryParams(map[string]string{
		"uploads":       "",
		"output":        "json",
		"profile":       "ugcfx/bup",
		"filesize":      strconv.FormatInt(size, 10),
		"partsize":      strconv.FormatInt(pre.ChunkSize, 10),
		"biz_id":        strconv.FormatInt(pre.BizId, 10),
		"meta_upos_uri": metaURI,
	}).SetResult(&info).Post(uploadBase)
	if err != nil {
		return err
	}
	chunks := int64(math.Ceil(float64(size) / float64(pre.ChunkSize)))
	file, err := os.Open(videoPath)
	if err != nil {
		return err
	}
	defer file.Close()

	bar := progressbar.NewOptions(int(size/1024/1024),
		progressbar.OptionSetWriter(os.Stderr),
		progressbar.OptionSetItsString("MB"),
		progressbar.OptionSetDescription("上传中..."),
		progressbar.OptionSetWidth(40),
		progressbar.OptionShowIts(),
	)

	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		parts    []part
		firstErr error
	)
	pool, err := ants.NewPool(c.Threads)
	if err != nil {
		return err
	}
	defer pool.Release()

	chunk := 0
	start := 0
	end := 0
	for {
		buf := make([]byte, pre.ChunkSize)
		n, readErr := file.Read(buf)
		if readErr != nil && readErr != io.EOF {
			return readErr
		}
		buf = buf[:n]
		if n > 0 {
			end += n
			partNum := chunk
			partStart, partEnd, partSize := start, end, n
			payload := buf
			wg.Add(1)
			_ = pool.Submit(func() {
				defer wg.Done()
				resp, putErr := c.http.R().SetHeaders(map[string]string{
					"X-Upos-Auth":    pre.Auth,
					"Content-Type":   "application/octet-stream",
					"Content-Length": strconv.Itoa(partSize),
				}).SetQueryParams(map[string]string{
					"partNumber": strconv.Itoa(partNum + 1),
					"uploadId":   info.UploadId,
					"chunk":      strconv.Itoa(partNum),
					"chunks":     strconv.Itoa(int(chunks)),
					"size":       strconv.Itoa(partSize),
					"start":      strconv.Itoa(partStart),
					"end":        strconv.Itoa(partEnd),
					"total":      strconv.FormatInt(size, 10),
				}).SetBodyBytes(payload).SetRetryCount(5).AddRetryCondition(func(resp *req.Response, err error) bool {
					return err != nil || resp.StatusCode != 200
				}).Put(uploadBase)
				mu.Lock()
				defer mu.Unlock()
				if putErr != nil {
					firstErr = putErr
					return
				}
				if resp.StatusCode != 200 {
					firstErr = fmt.Errorf("分片 %d 上传失败: %d", partNum, resp.StatusCode)
					return
				}
				parts = append(parts, part{PartNumber: int64(partNum + 1), ETag: "etag"})
				_ = bar.Add(len(payload) / 1024 / 1024)
			})
			start += n
			chunk++
		}
		if readErr == io.EOF {
			break
		}
	}
	wg.Wait()
	if firstErr != nil {
		return firstErr
	}
	body, _ := json.Marshal(map[string]any{"parts": parts})
	_, err = c.http.R().SetHeaders(map[string]string{
		"X-Upos-Auth":  pre.Auth,
		"Content-Type": "application/json",
		"Origin":       "https://member.bilibili.com",
		"Referer":      "https://member.bilibili.com/",
	}).SetQueryParams(map[string]string{
		"output":   "json",
		"profile":  "ugcfx/bup",
		"name":     path.Base(videoPath),
		"uploadId": info.UploadId,
		"biz_id":   strconv.FormatInt(pre.BizId, 10),
	}).SetBodyString(string(body)).SetRetryCount(5).Post(uploadBase)
	return err
}

func (c *Client) metaUposURI() string {
	var meta preUpInfo
	_, _ = c.http.R().SetQueryParams(map[string]string{
		"name":       "file_meta.txt",
		"size":       "2000",
		"r":          "upos",
		"profile":    "fxmeta/bup",
		"ssl":        "0",
		"version":    "2.10.4",
		"build":      "2100400",
		"webVersion": "2.0.0",
	}).SetResult(&meta).Get("https://member.bilibili.com/preupload")
	return meta.UposUri
}

func (c *Client) uploadCover(coverPath string) (string, error) {
	if coverPath == "" {
		return "", nil
	}
	if strings.Contains(coverPath, "http") {
		return coverPath, nil
	}
	if _, err := os.Stat(coverPath); err != nil {
		return "", nil
	}
	raw, err := os.ReadFile(coverPath)
	if err != nil {
		return "", err
	}
	var prefix string
	switch http.DetectContentType(raw) {
	case "image/jpeg":
		prefix = "data:image/jpeg;base64,"
	case "image/png":
		prefix = "data:image/png;base64,"
	case "image/gif":
		prefix = "data:image/gif;base64,"
	default:
		return "", fmt.Errorf("不支持的封面格式: %s", coverPath)
	}
	var cover struct {
		Code int `json:"code"`
		Data struct {
			Url string `json:"url"`
		} `json:"data"`
		Message string `json:"message"`
	}
	_, err = c.http.R().SetFormDataFromValues(url.Values{
		"cover": {prefix + base64.StdEncoding.EncodeToString(raw)},
		"csrf":  {c.csrf},
	}).SetResult(&cover).Post("https://member.bilibili.com/x/vu/web/cover/up")
	if err != nil {
		return "", err
	}
	if cover.Code != 0 {
		return "", fmt.Errorf("封面上传失败: %s", cover.Message)
	}
	return cover.Data.Url, nil
}

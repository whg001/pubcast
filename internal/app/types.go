package app

import "pubcast/internal/platform"

const (
	PlatformBilibili    = platform.Bilibili
	PlatformXiaohongshu = platform.Xiaohongshu
	PlatformDouyin      = platform.Douyin
	PlatformWechat      = platform.Wechat
	PlatformChannels    = platform.Channels
	DefaultTid          = int64(183)
	DefaultTag          = "影视剪辑"
	DefaultThreads      = 4
	DefaultListen       = "127.0.0.1:8787"
)

type UploadRequest struct {
	Platform        string   `json:"platform,omitempty"` // single or comma-separated: bilibili,xiaohongshu,douyin,wechat,channels
	Account         string   `json:"account,omitempty"`  // multi-account name, default "default"
	Dir             string   `json:"dir,omitempty"`
	File            string   `json:"file,omitempty"`
	Images          []string `json:"images,omitempty"`
	MediaType       string   `json:"media_type,omitempty"` // video | images | article (auto-detected if empty)
	Content         string   `json:"content,omitempty"`
	ContentHTML     string   `json:"content_html,omitempty"`
	Cover           string   `json:"cover,omitempty"`          // explicit cover image path
	CoverVertical   string   `json:"cover_vertical,omitempty"` // optional vertical cover (e.g. Douyin 3:4 vertical cover)
	CoverDir        string   `json:"cover_dir,omitempty"`
	Cookie          string   `json:"cookie,omitempty"`
	CDPURL          string   `json:"cdp_url,omitempty"`
	Proxy           string   `json:"proxy,omitempty"`
	Headless        bool     `json:"headless,omitempty"`
	Title           string   `json:"title,omitempty"`
	Author          string   `json:"author,omitempty"`
	Digest          string   `json:"digest,omitempty"`
	Theme           string   `json:"theme,omitempty"`
	Desc            string   `json:"desc,omitempty"`
	Tag             string   `json:"tag,omitempty"`
	Mode            string   `json:"mode,omitempty"`          // publish | schedule | draft
	ScheduleTime    string   `json:"schedule_time,omitempty"` // "2006-01-02 15:04" or RFC3339
	Visibility      string   `json:"visibility,omitempty"`    // public | private | friends
	AIGenerated     bool     `json:"ai_generated,omitempty"`
	Original        bool     `json:"original,omitempty"`
	POI             string   `json:"poi,omitempty"`
	Tid             int64    `json:"tid,omitempty"`
	Copyright       int64    `json:"copyright,omitempty"`
	Source          string   `json:"source,omitempty"`
	CollectionID    int64    `json:"collection_id,omitempty"`
	CollectionName  string   `json:"collection_name,omitempty"`
	CollectionTitle string   `json:"collection_title,omitempty"`
	NoDisturbance   int64    `json:"no_disturbance,omitempty"`
	SubmitAPI       string   `json:"submit_api,omitempty"` // B 站提交接口: auto | web | app
	DTime           int64    `json:"dtime,omitempty"`
	Threads         int      `json:"threads,omitempty"`
	Limit           int      `json:"limit,omitempty"`
	IntervalSeconds int      `json:"interval_seconds,omitempty"`
	DryRun          bool     `json:"dry_run,omitempty"`
}

type PlatformOverride struct {
	Account         string `json:"account,omitempty"`
	Cover           string `json:"cover,omitempty"`
	Title           string `json:"title,omitempty"`
	Author          string `json:"author,omitempty"`
	Digest          string `json:"digest,omitempty"`
	Theme           string `json:"theme,omitempty"`
	Content         string `json:"content,omitempty"`
	ContentHTML     string `json:"content_html,omitempty"`
	Desc            string `json:"desc,omitempty"`
	Tag             string `json:"tag,omitempty"`
	Mode            string `json:"mode,omitempty"`
	ScheduleTime    string `json:"schedule_time,omitempty"`
	Visibility      string `json:"visibility,omitempty"`
	AIGenerated     *bool  `json:"ai_generated,omitempty"`
	Original        *bool  `json:"original,omitempty"`
	POI             string `json:"poi,omitempty"`
	Tid             int64  `json:"tid,omitempty"`
	Copyright       int64  `json:"copyright,omitempty"`
	Source          string `json:"source,omitempty"`
	CollectionID    int64  `json:"collection_id,omitempty"`
	CollectionName  string `json:"collection_name,omitempty"`
	CollectionTitle string `json:"collection_title,omitempty"`
	NoDisturbance   int64  `json:"no_disturbance,omitempty"`
	SubmitAPI       string `json:"submit_api,omitempty"`
	Cookie          string `json:"cookie,omitempty"`
}

type FileJob struct {
	MediaType       platform.MediaType `json:"media_type,omitempty"`
	Video           string             `json:"video,omitempty"`
	Images          []string           `json:"images,omitempty"`
	Article         string             `json:"article,omitempty"`
	ContentMarkdown string             `json:"content_markdown,omitempty"`
	ContentHTML     string             `json:"content_html,omitempty"`
	Cover           string             `json:"cover,omitempty"`
	Title           string             `json:"title"`
	Author          string             `json:"author,omitempty"`
	Digest          string             `json:"digest,omitempty"`
	Source          string             `json:"source,omitempty"`
	Tags            []string           `json:"tags,omitempty"`
	Original        bool               `json:"original,omitempty"`
	CollectionTitle string             `json:"collection_title,omitempty"`
	Name            string             `json:"name"`
}

type FileResult struct {
	Platform        string `json:"platform,omitempty"`
	Account         string `json:"account,omitempty"`
	Mode            string `json:"mode,omitempty"`
	File            string `json:"file"`
	Title           string `json:"title"`
	Cover           string `json:"cover,omitempty"`
	ID              string `json:"id,omitempty"`
	URL             string `json:"url,omitempty"`
	Aid             int    `json:"aid,omitempty"`
	Bvid            string `json:"bvid,omitempty"`
	CollectionError string `json:"collection_error,omitempty"`
	DebugScreenshot string `json:"debug_screenshot,omitempty"`
	Error           string `json:"error,omitempty"`
	Skipped         bool   `json:"skipped,omitempty"`
}

type UploadResponse struct {
	OK        bool         `json:"ok"`
	Platform  string       `json:"platform,omitempty"`
	Platforms []string     `json:"platforms,omitempty"`
	Account   string       `json:"account,omitempty"`
	DryRun    bool         `json:"dry_run,omitempty"`
	Total     int          `json:"total"`
	Success   int          `json:"success"`
	Failed    int          `json:"failed"`
	Results   []FileResult `json:"results"`
	Error     string       `json:"error,omitempty"`
}

type PreviewResponse struct {
	OK       bool      `json:"ok"`
	Platform string    `json:"platform,omitempty"`
	Dir      string    `json:"dir"`
	Total    int       `json:"total"`
	Jobs     []FileJob `json:"jobs"`
	Error    string    `json:"error,omitempty"`
}

type AuthCheckResponse struct {
	OK       bool                  `json:"ok"`
	Accounts []platform.AuthStatus `json:"accounts"`
	Error    string                `json:"error,omitempty"`
}

type PostListResponse struct {
	OK     bool                       `json:"ok"`
	Posts  map[string][]platform.Post `json:"posts"`
	Errors map[string]string          `json:"errors,omitempty"`
}

type Collection struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

type CollectionList struct {
	OK          bool         `json:"ok"`
	Platform    string       `json:"platform,omitempty"`
	Account     string       `json:"account,omitempty"`
	Collections []Collection `json:"collections"`
	Error       string       `json:"error,omitempty"`
}

type DirConfig struct {
	Platform         string                      `json:"platform,omitempty"`
	Account          string                      `json:"account,omitempty"`
	MediaType        string                      `json:"media_type,omitempty"`
	Title            string                      `json:"title,omitempty"`
	Author           string                      `json:"author,omitempty"`
	Digest           string                      `json:"digest,omitempty"`
	Theme            string                      `json:"theme,omitempty"`
	Content          string                      `json:"content,omitempty"`
	ContentHTML      string                      `json:"content_html,omitempty"`
	CollectionTitle  string                      `json:"collection_title,omitempty"`
	Desc             string                      `json:"desc,omitempty"`
	Tag              string                      `json:"tag,omitempty"`
	Mode             string                      `json:"mode,omitempty"`
	ScheduleTime     string                      `json:"schedule_time,omitempty"`
	Visibility       string                      `json:"visibility,omitempty"`
	AIGenerated      bool                        `json:"ai_generated,omitempty"`
	Original         bool                        `json:"original,omitempty"`
	POI              string                      `json:"poi,omitempty"`
	Tid              int64                       `json:"tid,omitempty"`
	Copyright        int64                       `json:"copyright,omitempty"`
	Source           string                      `json:"source,omitempty"`
	CollectionID     int64                       `json:"collection_id,omitempty"`
	CollectionName   string                      `json:"collection_name,omitempty"`
	NoDisturbance    int64                       `json:"no_disturbance,omitempty"`
	CoverDir         string                      `json:"cover_dir,omitempty"`
	Cookie           string                      `json:"cookie,omitempty"`
	Titles           map[string]string           `json:"titles,omitempty"`
	CollectionTitles map[string]string           `json:"collection_titles,omitempty"`
	Platforms        map[string]PlatformOverride `json:"platforms,omitempty"`
}

func applyDefaults(req *UploadRequest) {
	if req.Platform == "" {
		req.Platform = PlatformBilibili
	}
	if req.Account == "" {
		req.Account = "default"
	}
	if req.Mode == "" {
		if req.DTime > 0 || req.ScheduleTime != "" {
			req.Mode = string(platform.ModeSchedule)
		} else {
			req.Mode = string(platform.ModePublish)
		}
	}
	if req.Tid == 0 {
		req.Tid = DefaultTid
	}
	if req.Tag == "" && shouldApplyDefaultTag(*req) {
		req.Tag = DefaultTag
	}
	if req.Copyright == 0 {
		req.Copyright = 1
	}
	if req.Threads <= 0 {
		req.Threads = DefaultThreads
	}
}

func shouldApplyDefaultTag(req UploadRequest) bool {
	if req.MediaType == string(platform.MediaArticle) || req.Content != "" || req.ContentHTML != "" || isArticleFile(req.File) {
		return false
	}
	targets := platform.ParseList(req.Platform)
	for _, t := range targets {
		if t == PlatformBilibili {
			return true
		}
	}
	return false
}

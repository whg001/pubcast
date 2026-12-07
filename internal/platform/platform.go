package platform

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	Bilibili    = "bilibili"
	Xiaohongshu = "xiaohongshu"
	Douyin      = "douyin"
	Wechat      = "wechat"
	Channels    = "channels"
)

type MediaType string

const (
	MediaVideo   MediaType = "video"
	MediaImages  MediaType = "images"
	MediaArticle MediaType = "article"
)

type PublishMode string

const (
	ModePublish  PublishMode = "publish"
	ModeSchedule PublishMode = "schedule"
	ModeDraft    PublishMode = "draft"
)

type Visibility string

const (
	VisibilityPublic  Visibility = "public"
	VisibilityPrivate Visibility = "private"
	VisibilityFriends Visibility = "friends"
)

// Account holds per-platform, per-account identity and runtime settings.
type Account struct {
	Platform   string `json:"platform"`
	Name       string `json:"name"`
	ProfileDir string `json:"profile_dir,omitempty"`
	CookiePath string `json:"cookie_path,omitempty"`
	CDPURL     string `json:"cdp_url,omitempty"`
	Proxy      string `json:"proxy,omitempty"`
	Headless   bool   `json:"headless,omitempty"`
	DebugDir   string `json:"debug_dir,omitempty"`
	Threads    int    `json:"threads,omitempty"`
}

// AuthStatus reports whether an account is currently authenticated on a platform.
type AuthStatus struct {
	Platform    string `json:"platform"`
	Account     string `json:"account"`
	LoggedIn    bool   `json:"logged_in"`
	AccountName string `json:"account_name,omitempty"`
	Detail      string `json:"detail,omitempty"`
}

// Draft is the normalized publishing payload passed to any platform adapter.
type Draft struct {
	MediaType       MediaType   `json:"media_type"`
	VideoPath       string      `json:"video_path,omitempty"`
	Images          []string    `json:"images,omitempty"`
	ArticlePath     string      `json:"article_path,omitempty"`
	ContentMarkdown string      `json:"content_markdown,omitempty"`
	ContentHTML     string      `json:"content_html,omitempty"`
	CoverPath       string      `json:"cover_path,omitempty"`
	CoverVertical   string      `json:"cover_vertical,omitempty"`
	Title           string      `json:"title"`
	Author          string      `json:"author,omitempty"`
	Digest          string      `json:"digest,omitempty"`
	Theme           string      `json:"theme,omitempty"`
	Desc            string      `json:"desc,omitempty"`
	Tags            []string    `json:"tags,omitempty"`
	Mode            PublishMode `json:"mode,omitempty"`
	ScheduleTime    *time.Time  `json:"schedule_time,omitempty"`
	Visibility      Visibility  `json:"visibility,omitempty"`
	AIGenerated     bool        `json:"ai_generated,omitempty"`
	Original        bool        `json:"original,omitempty"`
	POI             string      `json:"poi,omitempty"`
	CollectionID    int64       `json:"collection_id,omitempty"`
	CollectionName  string      `json:"collection_name,omitempty"`
	CollectionTitle string      `json:"collection_title,omitempty"`

	// Platform-specific optional controls.
	Tid           int64  `json:"tid,omitempty"`
	Copyright     int64  `json:"copyright,omitempty"`
	Source        string `json:"source,omitempty"`
	NoDisturbance int64  `json:"no_disturbance,omitempty"`
	SubmitAPI     string `json:"submit_api,omitempty"` // Bilibili submit endpoint: auto | web | app
	AllowComment  *bool  `json:"allow_comment,omitempty"`
	AllowSave     *bool  `json:"allow_save,omitempty"`
	DeclareSelf   string `json:"declare_self,omitempty"`
}

// PublishResult describes the outcome of publishing one Draft to one platform.
type PublishResult struct {
	Platform        string      `json:"platform"`
	Account         string      `json:"account,omitempty"`
	Mode            PublishMode `json:"mode,omitempty"`
	ID              string      `json:"id,omitempty"`
	URL             string      `json:"url,omitempty"`
	Aid             int         `json:"aid,omitempty"`
	Bvid            string      `json:"bvid,omitempty"`
	CollectionError string      `json:"collection_error,omitempty"`
	DebugScreenshot string      `json:"debug_screenshot,omitempty"`
}

// Collection is a platform-side grouping of published items (e.g. Bilibili 合集).
type Collection struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

// Post represents an already-published (or drafted/scheduled) item on a platform.
type Post struct {
	Platform string `json:"platform"`
	Title    string `json:"title"`
	Status   string `json:"status,omitempty"`
	Time     string `json:"time,omitempty"`
}

// Adapter is implemented by every content platform (bilibili, xiaohongshu, douyin, ...).
type Adapter interface {
	Name() string
	Login(ctx context.Context, acc Account) error
	CheckAuth(ctx context.Context, acc Account) (*AuthStatus, error)
	Validate(draft Draft) error
	Publish(ctx context.Context, acc Account, draft Draft) (*PublishResult, error)
}

// CollectionLister is optionally implemented by platforms that expose collections.
type CollectionLister interface {
	ListCollections(ctx context.Context, acc Account) ([]Collection, error)
}

// PostLister is optionally implemented by platforms that can list published works.
type PostLister interface {
	ListPosts(ctx context.Context, acc Account, limit int) ([]Post, error)
}

var (
	registryMu sync.RWMutex
	registry   = map[string]Adapter{}
)

// Normalize resolves common aliases (e.g. xhs -> xiaohongshu, dy -> douyin).
func Normalize(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "bili", "bilibili", "b站":
		return Bilibili
	case "xhs", "red", "rednote", "xiaohongshu", "小红书":
		return Xiaohongshu
	case "dy", "douyin", "抖音":
		return Douyin
	case "wx", "mp", "wechat", "wechat_mp", "weixin", "公众号", "微信公众号":
		return Wechat
	case "channels", "channel", "shipinhao", "sph", "wxvideo", "wechat_video", "wechat_channels", "视频号", "微信视频号":
		return Channels
	default:
		return strings.ToLower(strings.TrimSpace(name))
	}
}

// ParseList splits a comma-separated platform string and normalizes/deduplicates it.
func ParseList(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{Bilibili}
	}
	parts := strings.Split(raw, ",")
	seen := make(map[string]bool, len(parts))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		norm := Normalize(p)
		if !seen[norm] {
			seen[norm] = true
			out = append(out, norm)
		}
	}
	if len(out) == 0 {
		return []string{Bilibili}
	}
	return out
}

func Register(a Adapter) {
	registryMu.Lock()
	defer registryMu.Unlock()
	registry[Normalize(a.Name())] = a
}

func Get(name string) (Adapter, error) {
	norm := Normalize(name)
	registryMu.RLock()
	a, ok := registry[norm]
	registryMu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("尚未支持的平台: %s (已支持: %s)", name, strings.Join(List(), ", "))
	}
	return a, nil
}

func List() []string {
	registryMu.RLock()
	defer registryMu.RUnlock()
	out := make([]string, 0, len(registry))
	for k := range registry {
		out = append(out, k)
	}
	return out
}

// SplitTags splits comma/space/Chinese-comma separated tag strings into clean tags without leading #.
func SplitTags(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	replacer := strings.NewReplacer("，", ",", "、", ",", "\n", ",")
	parts := strings.Split(replacer.Replace(raw), ",")
	seen := make(map[string]bool, len(parts))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(p), "#"))
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

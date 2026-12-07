package app

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	_ "pubcast/internal/bilibili"
	_ "pubcast/internal/channels"
	_ "pubcast/internal/douyin"
	"pubcast/internal/platform"
	_ "pubcast/internal/wechat"
	_ "pubcast/internal/xiaohongshu"
)

func SupportedPlatforms() []string {
	return []string{platform.Bilibili, platform.Xiaohongshu, platform.Douyin, platform.Wechat, platform.Channels}
}

func Login(platformName, accountName, cookie, cdpURL, proxy string) error {
	norm := platform.Normalize(platformName)
	adapter, err := platform.Get(norm)
	if err != nil {
		return err
	}
	acc := ResolveAccount(norm, accountName, cookie, cdpURL, proxy, false, DefaultThreads)
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	return adapter.Login(ctx, acc)
}

func CheckAuth(platformsRaw, accountName, cookie, cdpURL, proxy string) AuthCheckResponse {
	targets := platform.ParseList(platformsRaw)
	if strings.TrimSpace(platformsRaw) == "" || strings.EqualFold(strings.TrimSpace(platformsRaw), "all") {
		targets = SupportedPlatforms()
	}
	resp := AuthCheckResponse{
		OK:       true,
		Accounts: make([]platform.AuthStatus, 0, len(targets)),
	}
	for _, p := range targets {
		adapter, err := platform.Get(p)
		if err != nil {
			resp.OK = false
			resp.Accounts = append(resp.Accounts, platform.AuthStatus{
				Platform: p,
				Account:  normalizeAccount(accountName),
				LoggedIn: false,
				Detail:   err.Error(),
			})
			continue
		}
		acc := ResolveAccount(p, accountName, cookie, cdpURL, proxy, true, DefaultThreads)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		st, err := adapter.CheckAuth(ctx, acc)
		cancel()
		if err != nil {
			resp.OK = false
			resp.Accounts = append(resp.Accounts, platform.AuthStatus{
				Platform: p,
				Account:  acc.Name,
				LoggedIn: false,
				Detail:   err.Error(),
			})
			continue
		}
		if st != nil {
			if !st.LoggedIn {
				resp.OK = false
			}
			resp.Accounts = append(resp.Accounts, *st)
		}
	}
	return resp
}

func ListPosts(platformsRaw, accountName, cookie, cdpURL, proxy string, limit int) PostListResponse {
	targets := platform.ParseList(platformsRaw)
	resp := PostListResponse{
		OK:    true,
		Posts: make(map[string][]platform.Post, len(targets)),
	}
	for _, p := range targets {
		adapter, err := platform.Get(p)
		if err != nil {
			resp.OK = false
			if resp.Errors == nil {
				resp.Errors = map[string]string{}
			}
			resp.Errors[p] = err.Error()
			continue
		}
		lister, ok := adapter.(platform.PostLister)
		if !ok {
			if resp.Errors == nil {
				resp.Errors = map[string]string{}
			}
			resp.Errors[p] = fmt.Sprintf("平台 %s 暂不支持查询作品列表", p)
			resp.OK = false
			continue
		}
		acc := ResolveAccount(p, accountName, cookie, cdpURL, proxy, true, DefaultThreads)
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		items, err := lister.ListPosts(ctx, acc, limit)
		cancel()
		if err != nil {
			if resp.Errors == nil {
				resp.Errors = map[string]string{}
			}
			resp.Errors[p] = err.Error()
			resp.OK = false
			continue
		}
		resp.Posts[p] = items
	}
	return resp
}

func Preview(req UploadRequest) PreviewResponse {
	req, cfg, err := prepare(req)
	if err != nil {
		return PreviewResponse{Dir: req.Dir, Platform: req.Platform, Error: err.Error()}
	}
	jobs, err := Scan(req, cfg)
	if err != nil {
		return PreviewResponse{Dir: req.Dir, Platform: req.Platform, Error: err.Error()}
	}
	return PreviewResponse{
		OK:       true,
		Platform: req.Platform,
		Dir:      req.Dir,
		Total:    len(jobs),
		Jobs:     jobs,
	}
}

func ListCollections(cookie string) CollectionList {
	return ListCollectionsForPlatform(platform.Bilibili, "default", cookie)
}

func ListCollectionsForPlatform(platformName, accountName, cookie string) CollectionList {
	norm := platform.Normalize(platformName)
	adapter, err := platform.Get(norm)
	if err != nil {
		return CollectionList{Platform: norm, Error: err.Error()}
	}
	lister, ok := adapter.(platform.CollectionLister)
	if !ok {
		return CollectionList{Platform: norm, Error: fmt.Sprintf("平台 %s 暂不支持查询合集列表", norm)}
	}
	acc := ResolveAccount(norm, accountName, cookie, "", "", true, DefaultThreads)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	items, err := lister.ListCollections(ctx, acc)
	if err != nil {
		return CollectionList{Platform: norm, Error: err.Error()}
	}
	out := CollectionList{
		OK:       true,
		Platform: norm,
		Account:  acc.Name,
	}
	for _, item := range items {
		out.Collections = append(out.Collections, Collection{ID: item.ID, Title: item.Title})
	}
	return out
}

func Upload(req UploadRequest) (resp UploadResponse) {
	defer func() {
		if r := recover(); r != nil {
			resp.OK = false
			resp.Error = fmt.Sprintf("上传崩溃: %v", r)
		}
	}()

	req, cfg, err := prepare(req)
	if err != nil {
		return UploadResponse{Error: err.Error()}
	}
	targets := platform.ParseList(req.Platform)
	resp.Platforms = targets
	if len(targets) == 1 {
		resp.Platform = targets[0]
	} else {
		resp.Platform = strings.Join(targets, ",")
	}
	resp.Account = req.Account
	resp.DryRun = req.DryRun

	// Pre-verify all requested platforms exist before starting any upload.
	adapters := make([]platform.Adapter, 0, len(targets))
	for _, p := range targets {
		ad, err := platform.Get(p)
		if err != nil {
			return UploadResponse{Platform: resp.Platform, Platforms: targets, Error: err.Error()}
		}
		adapters = append(adapters, ad)
	}

	jobs, err := Scan(req, cfg)
	if err != nil {
		return UploadResponse{Platform: resp.Platform, Platforms: targets, Error: err.Error()}
	}

	resp.Total = len(jobs) * len(targets)
	resp.Results = make([]FileResult, 0, resp.Total)

	for idx, p := range targets {
		adapter := adapters[idx]
		pReq := applyPlatformOverride(req, cfg, p)
		applyDefaults(&pReq)
		pJobs, err := Scan(pReq, cfg)
		if err != nil {
			pJobs = jobs
		}
		acc := ResolveAccount(p, pReq.Account, pReq.Cookie, pReq.CDPURL, pReq.Proxy, pReq.Headless, pReq.Threads)

		for _, job := range pJobs {
			draft, err := buildDraft(p, acc.Name, pReq, job)
			fileLabel := job.Video
			if fileLabel == "" && len(job.Images) > 0 {
				fileLabel = strings.Join(job.Images, ",")
			}
			if fileLabel == "" {
				if job.Article != "" {
					fileLabel = job.Article
				} else if job.ContentMarkdown != "" || job.ContentHTML != "" {
					fileLabel = "inline-article"
				}
			}
			item := FileResult{
				Platform: p,
				Account:  acc.Name,
				Mode:     string(draft.Mode),
				File:     fileLabel,
				Title:    draft.Title,
				Cover:    draft.CoverPath,
			}
			if err != nil {
				item.Error = err.Error()
				resp.Failed++
				resp.Results = append(resp.Results, item)
				continue
			}

			if err := adapter.Validate(draft); err != nil {
				item.Error = err.Error()
				resp.Failed++
				resp.Results = append(resp.Results, item)
				continue
			}

			if pReq.DryRun {
				item.Skipped = true
				resp.Success++
				resp.Results = append(resp.Results, item)
				continue
			}

			waitPublishCooldown(p, acc.Name, pReq.IntervalSeconds)

			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
			pubRes, pubErr := adapter.Publish(ctx, acc, draft)
			cancel()

			if pubRes != nil {
				if pubRes.Account != "" {
					item.Account = pubRes.Account
					if len(targets) == 1 {
						resp.Account = pubRes.Account
					}
				}
				item.ID = pubRes.ID
				item.URL = pubRes.URL
				item.Aid = pubRes.Aid
				item.Bvid = pubRes.Bvid
				item.CollectionError = pubRes.CollectionError
				item.DebugScreenshot = pubRes.DebugScreenshot
			}
			if pubErr != nil {
				item.Error = pubErr.Error()
				resp.Failed++
				resp.Results = append(resp.Results, item)
				if isRateLimitError(pubErr) {
					log.Printf("[%s] 检测到频控/风控错误，触发熔断停止后续上传", p)
					break
				}
				continue
			} else {
				resp.Success++
				recordPublishTime(p, acc.Name, time.Now())
				if draft.ScheduleTime != nil {
					recordScheduleTime(p, acc.Name, *draft.ScheduleTime)
					log.Printf("[%s] 定时发布已排期 (%s): %s %s", p, draft.ScheduleTime.Format("2006-01-02 15:04"), item.Title, item.URL)
				} else {
					log.Printf("[%s] 发布成功 (%s): %s %s", p, item.Mode, item.Title, item.URL)
				}
			}
			resp.Results = append(resp.Results, item)
		}
	}

	resp.OK = resp.Failed == 0
	return resp
}

func prepare(req UploadRequest) (UploadRequest, DirConfig, error) {
	dir := req.Dir
	if dir == "" {
		dir = req.File
	}
	cfg, err := LoadDirConfig(dir)
	if err != nil {
		return req, cfg, err
	}
	req = MergeDirConfig(req, cfg)
	applyDefaults(&req)
	return req, cfg, nil
}

func buildDraft(platformName, accountName string, req UploadRequest, job FileJob) (platform.Draft, error) {
	var sched *time.Time
	if req.ScheduleTime != "" {
		t, err := parseScheduleTime(req.ScheduleTime)
		if err != nil {
			return platform.Draft{}, err
		}
		sched = &t
	} else if req.DTime > 0 {
		t := time.Unix(req.DTime, 0)
		sched = &t
	}

	mode := platform.PublishMode(strings.ToLower(strings.TrimSpace(req.Mode)))
	if mode == "" {
		if sched != nil {
			mode = platform.ModeSchedule
		} else {
			mode = platform.ModePublish
		}
	}
	if mode == platform.ModeSchedule && sched == nil {
		t := nextAutoScheduleTime(platformName, accountName, time.Now())
		sched = &t
	}
	mediaType := job.MediaType
	if mediaType == "" {
		if job.Article != "" || job.ContentMarkdown != "" || job.ContentHTML != "" {
			mediaType = platform.MediaArticle
		} else if len(job.Images) > 0 && job.Video == "" {
			mediaType = platform.MediaImages
		} else {
			mediaType = platform.MediaVideo
		}
	}

	coverPath := job.Cover
	if req.Cover != "" {
		coverPath = req.Cover
	}

	author := strings.TrimSpace(req.Author)
	if author == "" {
		author = job.Author
	}
	digest := strings.TrimSpace(req.Digest)
	if digest == "" && mediaType == platform.MediaArticle && strings.TrimSpace(req.Desc) != "" {
		digest = strings.ReplaceAll(req.Desc, "{{name}}", job.Name)
	}
	if digest == "" {
		digest = job.Digest
	}
	source := strings.TrimSpace(req.Source)
	if source == "" {
		source = job.Source
	}
	original := req.Original || job.Original
	tags := platform.SplitTags(req.Tag)
	if len(tags) == 0 && len(job.Tags) > 0 {
		tags = job.Tags
	}
	contentMD := job.ContentMarkdown
	if req.Content != "" {
		contentMD = req.Content
	}
	contentHTML := job.ContentHTML
	if req.ContentHTML != "" {
		contentHTML = req.ContentHTML
	}

	return platform.Draft{
		MediaType:       mediaType,
		VideoPath:       job.Video,
		Images:          job.Images,
		ArticlePath:     job.Article,
		ContentMarkdown: contentMD,
		ContentHTML:     contentHTML,
		CoverPath:       coverPath,
		CoverVertical:   req.CoverVertical,
		Title:           job.Title,
		Author:          author,
		Digest:          digest,
		Theme:           req.Theme,
		Desc:            strings.ReplaceAll(req.Desc, "{{name}}", job.Name),
		Tags:            tags,
		Mode:            mode,
		ScheduleTime:    sched,
		Visibility:      platform.Visibility(strings.ToLower(strings.TrimSpace(req.Visibility))),
		AIGenerated:     req.AIGenerated,
		Original:        original,
		POI:             req.POI,
		CollectionID:    req.CollectionID,
		CollectionName:  req.CollectionName,
		CollectionTitle: job.CollectionTitle,
		Tid:             req.Tid,
		Copyright:       req.Copyright,
		Source:          source,
		NoDisturbance:   req.NoDisturbance,
		SubmitAPI:       req.SubmitAPI,
	}, nil
}

func parseScheduleTime(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	layouts := []string{
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
	}
	for _, layout := range layouts {
		if layout == time.RFC3339 {
			if t, err := time.Parse(layout, raw); err == nil {
				return t, nil
			}
		} else {
			if t, err := time.ParseInLocation(layout, raw, time.Local); err == nil {
				return t, nil
			}
		}
	}
	return time.Time{}, fmt.Errorf("无法解析定时发布时间 %q，请使用 \"2006-01-02 15:04\" 或 RFC3339 格式", raw)
}

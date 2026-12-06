package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"pubcast/internal/article"
	"pubcast/internal/platform"
)

var videoExts = map[string]bool{
	".mp4": true, ".flv": true, ".mkv": true, ".mov": true,
	".avi": true, ".webm": true, ".m4v": true,
}

var articleExts = map[string]bool{
	".md": true, ".markdown": true, ".html": true, ".htm": true,
}

func isArticleFile(path string) bool {
	if path == "" {
		return false
	}
	return articleExts[strings.ToLower(filepath.Ext(path))]
}

var coverExts = []string{".jpg", ".jpeg", ".png", ".bmp", ".webp"}

var imageExtSet = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".bmp": true, ".webp": true,
}

var skipNames = map[string]bool{
	"upload.json": true,
	"meta.json":   true,
}

func Scan(req UploadRequest, cfg DirConfig) ([]FileJob, error) {
	// Explicit image list (e.g., from CLI --images or MCP/HTTP API).
	if len(req.Images) > 0 {
		for _, img := range req.Images {
			if _, err := os.Stat(img); err != nil {
				return nil, fmt.Errorf("图片不存在 (%s): %w", img, err)
			}
		}
		name := strings.TrimSuffix(filepath.Base(req.Images[0]), filepath.Ext(req.Images[0]))
		title := resolveTitle(req.Title, cfg.Titles, name, true)
		return []FileJob{{
			MediaType: platform.MediaImages,
			Images:    req.Images,
			Title:     title,
			Name:      name,
		}}, nil
	}

	if req.File != "" {
		job, err := jobFromFile(req.File, req.CoverDir, req, cfg)
		if err != nil {
			return nil, err
		}
		return []FileJob{job}, nil
	}
	if req.Dir == "" && (req.Content != "" || req.ContentHTML != "") {
		title := strings.TrimSpace(req.Title)
		if title == "" {
			title = "未命名文章"
		}
		return []FileJob{{
			MediaType:       platform.MediaArticle,
			ContentMarkdown: req.Content,
			ContentHTML:     req.ContentHTML,
			Cover:           req.Cover,
			Title:           title,
			Author:          req.Author,
			Digest:          req.Digest,
			Source:          req.Source,
			Tags:            platform.SplitTags(req.Tag),
			Original:        req.Original,
			Name:            title,
		}}, nil
	}
	if req.Dir == "" {
		return nil, fmt.Errorf("请指定 dir、file、images 或 content")
	}
	info, err := os.Stat(req.Dir)
	if err != nil {
		return nil, fmt.Errorf("目录不存在: %w", err)
	}
	if !info.IsDir() {
		job, err := jobFromFile(req.Dir, req.CoverDir, req, cfg)
		if err != nil {
			return nil, err
		}
		return []FileJob{job}, nil
	}

	entries, err := os.ReadDir(req.Dir)
	if err != nil {
		return nil, err
	}
	coverDir := req.CoverDir
	if coverDir == "" {
		coverDir = req.Dir
	}

	var jobs []FileJob
	var articleJobs []FileJob
	var images []string
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if skipNames[strings.ToLower(entry.Name())] {
			continue
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if imageExtSet[ext] {
			images = append(images, filepath.Join(req.Dir, entry.Name()))
			continue
		}
		if articleExts[ext] {
			job, err := jobFromFile(filepath.Join(req.Dir, entry.Name()), coverDir, req, cfg)
			if err == nil {
				articleJobs = append(articleJobs, job)
			}
			continue
		}
		if !videoExts[ext] {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		jobs = append(jobs, FileJob{
			MediaType: platform.MediaVideo,
			Video:     filepath.Join(req.Dir, entry.Name()),
			Cover:     findCover(coverDir, name),
			Name:      name,
		})
	}

	// Article batch if explicitly requested, or directory has articles and no videos (and not explicitly images).
	if req.MediaType == string(platform.MediaArticle) || (len(jobs) == 0 && len(articleJobs) > 0 && req.MediaType != string(platform.MediaImages)) {
		if len(articleJobs) == 0 {
			return nil, fmt.Errorf("目录中没有可发布的文章文件 (.md/.html): %s", req.Dir)
		}
		sort.Slice(articleJobs, func(i, j int) bool { return articleJobs[i].Name < articleJobs[j].Name })
		if req.Limit > 0 && len(articleJobs) > req.Limit {
			articleJobs = articleJobs[:req.Limit]
		}
		return articleJobs, nil
	}

	// If explicitly requesting images, or directory contains only images and no videos, package as one image-note job.
	if req.MediaType == string(platform.MediaImages) || (len(jobs) == 0 && len(images) > 0) {
		if len(images) == 0 {
			return nil, fmt.Errorf("目录中没有可上传的图片: %s", req.Dir)
		}
		sort.Strings(images)
		name := filepath.Base(req.Dir)
		title := resolveTitle(req.Title, cfg.Titles, name, true)
		return []FileJob{{
			MediaType: platform.MediaImages,
			Images:    images,
			Title:     title,
			Name:      name,
		}}, nil
	}

	sort.Slice(jobs, func(i, j int) bool { return jobs[i].Name < jobs[j].Name })
	single := len(jobs) == 1
	for i := range jobs {
		jobs[i].Title = resolveTitle(req.Title, cfg.Titles, jobs[i].Name, single)
		jobs[i].CollectionTitle = resolveTitle(req.CollectionTitle, cfg.CollectionTitles, jobs[i].Name, single)
		if jobs[i].CollectionTitle == jobs[i].Name && req.CollectionTitle == "" && len(cfg.CollectionTitles) == 0 {
			jobs[i].CollectionTitle = jobs[i].Title
		}
	}
	if req.Limit > 0 && len(jobs) > req.Limit {
		jobs = jobs[:req.Limit]
	}
	if len(jobs) == 0 {
		return nil, fmt.Errorf("目录中没有可上传的视频或图片: %s", req.Dir)
	}
	return jobs, nil
}

func LoadDirConfig(dir string) (DirConfig, error) {
	var cfg DirConfig
	if dir == "" {
		return cfg, nil
	}
	info, err := os.Stat(dir)
	if err != nil {
		return cfg, nil
	}
	if !info.IsDir() {
		dir = filepath.Dir(dir)
	}
	for _, name := range []string{"upload.json", "meta.json"} {
		path := filepath.Join(dir, name)
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return cfg, fmt.Errorf("解析 %s 失败: %w", path, err)
		}
		return cfg, nil
	}
	return cfg, nil
}

func MergeDirConfig(req UploadRequest, cfg DirConfig) UploadRequest {
	if req.Platform == "" {
		req.Platform = cfg.Platform
	}
	if req.Account == "" {
		req.Account = cfg.Account
	}
	if req.MediaType == "" {
		req.MediaType = cfg.MediaType
	}
	if req.Title == "" {
		req.Title = cfg.Title
	}
	if req.Author == "" {
		req.Author = cfg.Author
	}
	if req.Digest == "" {
		req.Digest = cfg.Digest
	}
	if req.Theme == "" {
		req.Theme = cfg.Theme
	}
	if req.Content == "" {
		req.Content = cfg.Content
	}
	if req.ContentHTML == "" {
		req.ContentHTML = cfg.ContentHTML
	}
	if req.CollectionTitle == "" {
		req.CollectionTitle = cfg.CollectionTitle
	}
	if req.Desc == "" {
		req.Desc = cfg.Desc
	}
	if req.Tag == "" {
		req.Tag = cfg.Tag
	}
	if req.Mode == "" {
		req.Mode = cfg.Mode
	}
	if req.ScheduleTime == "" {
		req.ScheduleTime = cfg.ScheduleTime
	}
	if req.Visibility == "" {
		req.Visibility = cfg.Visibility
	}
	if !req.AIGenerated {
		req.AIGenerated = cfg.AIGenerated
	}
	if !req.Original {
		req.Original = cfg.Original
	}
	if req.POI == "" {
		req.POI = cfg.POI
	}
	if req.Tid == 0 {
		req.Tid = cfg.Tid
	}
	if req.Copyright == 0 {
		req.Copyright = cfg.Copyright
	}
	if req.Source == "" {
		req.Source = cfg.Source
	}
	if req.CollectionID == 0 {
		req.CollectionID = cfg.CollectionID
	}
	if req.CollectionName == "" {
		req.CollectionName = cfg.CollectionName
	}
	if req.NoDisturbance == 0 {
		req.NoDisturbance = cfg.NoDisturbance
	}
	if req.CoverDir == "" {
		req.CoverDir = cfg.CoverDir
	}
	if req.Cookie == "" {
		req.Cookie = cfg.Cookie
	}
	return req
}

func applyPlatformOverride(req UploadRequest, cfg DirConfig, platformName string) UploadRequest {
	if len(cfg.Platforms) == 0 {
		return req
	}
	ov, ok := cfg.Platforms[platformName]
	if !ok {
		return req
	}
	if ov.Account != "" {
		req.Account = ov.Account
	}
	if ov.Cover != "" {
		req.Cover = ov.Cover
	}
	if ov.Title != "" {
		req.Title = ov.Title
	}
	if ov.Author != "" {
		req.Author = ov.Author
	}
	if ov.Digest != "" {
		req.Digest = ov.Digest
	}
	if ov.Theme != "" {
		req.Theme = ov.Theme
	}
	if ov.Content != "" {
		req.Content = ov.Content
	}
	if ov.ContentHTML != "" {
		req.ContentHTML = ov.ContentHTML
	}
	if ov.Desc != "" {
		req.Desc = ov.Desc
	}
	if ov.Tag != "" {
		req.Tag = ov.Tag
	}
	if ov.Mode != "" {
		req.Mode = ov.Mode
	}
	if ov.ScheduleTime != "" {
		req.ScheduleTime = ov.ScheduleTime
	}
	if ov.Visibility != "" {
		req.Visibility = ov.Visibility
	}
	if ov.AIGenerated != nil {
		req.AIGenerated = *ov.AIGenerated
	}
	if ov.Original != nil {
		req.Original = *ov.Original
	}
	if ov.POI != "" {
		req.POI = ov.POI
	}
	if ov.Tid != 0 {
		req.Tid = ov.Tid
	}
	if ov.Copyright != 0 {
		req.Copyright = ov.Copyright
	}
	if ov.Source != "" {
		req.Source = ov.Source
	}
	if ov.CollectionID != 0 {
		req.CollectionID = ov.CollectionID
	}
	if ov.CollectionName != "" {
		req.CollectionName = ov.CollectionName
	}
	if ov.CollectionTitle != "" {
		req.CollectionTitle = ov.CollectionTitle
	}
	if ov.NoDisturbance != 0 {
		req.NoDisturbance = ov.NoDisturbance
	}
	if ov.Cookie != "" {
		req.Cookie = ov.Cookie
	}
	return req
}

func jobFromFile(filePath, coverDir string, req UploadRequest, cfg DirConfig) (FileJob, error) {
	info, err := os.Stat(filePath)
	if err != nil {
		return FileJob{}, fmt.Errorf("文件不存在: %w", err)
	}
	if info.IsDir() {
		return FileJob{}, fmt.Errorf("file 必须是视频、图片或文章文件: %s", filePath)
	}
	ext := strings.ToLower(filepath.Ext(info.Name()))
	name := strings.TrimSuffix(info.Name(), filepath.Ext(info.Name()))
	title := resolveTitle(req.Title, cfg.Titles, name, true)

	if imageExtSet[ext] {
		return FileJob{
			MediaType: platform.MediaImages,
			Images:    []string{filePath},
			Title:     title,
			Name:      name,
		}, nil
	}
	if articleExts[ext] {
		if coverDir == "" {
			coverDir = filepath.Dir(filePath)
		}
		art, err := article.ParseFile(filePath)
		if err != nil {
			return FileJob{}, err
		}
		resolvedTitle := resolveArticleTitle(req.Title, cfg.Titles, name, art.Meta.Title)
		cover := art.Meta.Cover
		if dirCover := findCover(coverDir, name); dirCover != "" {
			if cover == "" || (len(art.LocalImages) > 0 && cover == art.LocalImages[0]) {
				cover = dirCover
			}
		}
		if req.Cover != "" {
			cover = req.Cover
		}
		return FileJob{
			MediaType: platform.MediaArticle,
			Article:   filePath,
			Cover:     cover,
			Title:     resolvedTitle,
			Author:    art.Meta.Author,
			Digest:    art.Meta.Digest,
			Source:    art.Meta.Source,
			Tags:      art.Meta.Tags,
			Original:  art.Meta.Original,
			Name:      name,
		}, nil
	}
	if !videoExts[ext] {
		return FileJob{}, fmt.Errorf("不支持的文件格式: %s", ext)
	}
	if coverDir == "" {
		coverDir = filepath.Dir(filePath)
	}
	colTitle := resolveTitle(req.CollectionTitle, cfg.CollectionTitles, name, true)
	if req.CollectionTitle == "" && len(cfg.CollectionTitles) == 0 {
		colTitle = title
	}
	return FileJob{
		MediaType:       platform.MediaVideo,
		Video:           filePath,
		Cover:           findCover(coverDir, name),
		Title:           title,
		CollectionTitle: colTitle,
		Name:            name,
	}, nil
}

func resolveArticleTitle(template string, table map[string]string, name, metaTitle string) string {
	if table != nil {
		if v, ok := table[name]; ok && v != "" {
			return v
		}
	}
	if template != "" {
		if strings.Contains(template, "{{name}}") {
			return strings.ReplaceAll(template, "{{name}}", name)
		}
		return template
	}
	if metaTitle != "" {
		return metaTitle
	}
	return name
}

func resolveTitle(template string, table map[string]string, name string, single bool) string {
	if table != nil {
		if v, ok := table[name]; ok && v != "" {
			return v
		}
	}
	if template == "" {
		return name
	}
	if strings.Contains(template, "{{name}}") {
		return strings.ReplaceAll(template, "{{name}}", name)
	}
	if single {
		return template
	}
	return name
}

func findCover(dir, name string) string {
	for _, ext := range coverExts {
		path := filepath.Join(dir, name+ext)
		if _, err := os.Stat(path); err == nil {
			return path
		}
		path = filepath.Join(dir, name+strings.ToUpper(ext))
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}

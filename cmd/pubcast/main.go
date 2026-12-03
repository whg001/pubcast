package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"pubcast/internal/app"
	"pubcast/internal/mcp"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "login":
		os.Exit(runLogin(os.Args[2:]))
	case "check":
		os.Exit(runCheck(os.Args[2:]))
	case "posts":
		os.Exit(runPosts(os.Args[2:]))
	case "collections":
		os.Exit(runCollections(os.Args[2:]))
	case "preview":
		os.Exit(runPreview(os.Args[2:]))
	case "upload":
		os.Exit(runUpload(os.Args[2:]))
	case "serve":
		os.Exit(runServe(os.Args[2:]))
	case "mcp":
		os.Exit(runMCP())
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "未知命令: %s\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `pubcast — 多平台内容自动发布工具（B 站 / 小红书 / 抖音）

  pubcast login       --platform bilibili|xiaohongshu|douyin [--account default] [--cdp URL]
  pubcast check       [--platform all|bilibili,xiaohongshu,douyin] [--account default]
  pubcast collections [--platform bilibili] [--account default]
  pubcast preview     --dir DIR [--platform xiaohongshu]
  pubcast upload      --dir DIR --platform bilibili,xiaohongshu,douyin [--mode publish|schedule|draft]
  pubcast serve       [--listen 127.0.0.1:8787]
  pubcast mcp         (启动 stdio MCP Server，供 Cursor / Claude / AI Agent 调用)

账号与浏览器 Profile 默认存放在 ~/.config/pubcast/，可用 PUBCAST_CONFIG_DIR / PUBCAST_COOKIE / PUBCAST_CDP_URL 覆盖。
`)
}

func runLogin(args []string) int {
	fs := flag.NewFlagSet("login", flag.ExitOnError)
	plat := fs.String("platform", app.PlatformBilibili, "平台: bilibili, xiaohongshu(xhs), douyin(dy)")
	account := fs.String("account", "default", "账号别名")
	cookie := fs.String("cookie", "", "B 站账号文件路径（可选）")
	cdp := fs.String("cdp", "", "可选：本机 Chrome 远程调试地址，如 http://127.0.0.1:9222")
	proxy := fs.String("proxy", "", "可选：浏览器代理地址")
	_ = fs.Parse(args)
	if err := app.Login(*plat, *account, *cookie, *cdp, *proxy); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Fprintf(os.Stderr, "登录成功 [%s/%s]\n", *plat, *account)
	return 0
}

func runCheck(args []string) int {
	fs := flag.NewFlagSet("check", flag.ExitOnError)
	plat := fs.String("platform", "all", "平台列表，如 all 或 xiaohongshu,douyin")
	account := fs.String("account", "default", "账号别名")
	cookie := fs.String("cookie", "", "B 站账号文件路径（可选）")
	cdp := fs.String("cdp", "", "可选：本机 Chrome 远程调试地址")
	proxy := fs.String("proxy", "", "可选：浏览器代理地址")
	_ = fs.Parse(args)
	resp := app.CheckAuth(*plat, *account, *cookie, *cdp, *proxy)
	return printJSON(resp, resp.OK)
}

func runPosts(args []string) int {
	fs := flag.NewFlagSet("posts", flag.ExitOnError)
	plat := fs.String("platform", "xiaohongshu,douyin", "平台列表，如 xiaohongshu,douyin")
	account := fs.String("account", "default", "账号别名")
	cookie := fs.String("cookie", "", "账号文件")
	cdp := fs.String("cdp", "", "可选：本机 Chrome 远程调试地址")
	proxy := fs.String("proxy", "", "可选：浏览器代理地址")
	limit := fs.Int("limit", 30, "最多拉取条数")
	_ = fs.Parse(args)
	resp := app.ListPosts(*plat, *account, *cookie, *cdp, *proxy, *limit)
	return printJSON(resp, resp.OK)
}

func runCollections(args []string) int {
	fs := flag.NewFlagSet("collections", flag.ExitOnError)
	plat := fs.String("platform", app.PlatformBilibili, "平台")
	account := fs.String("account", "default", "账号别名")
	cookie := fs.String("cookie", "", "账号文件")
	_ = fs.Parse(args)
	resp := app.ListCollectionsForPlatform(*plat, *account, *cookie)
	return printJSON(resp, resp.OK)
}

func runPreview(args []string) int {
	req, err := parseUploadFlags("preview", args)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	resp := app.Preview(req)
	return printJSON(resp, resp.OK)
}

func runUpload(args []string) int {
	req, err := parseUploadFlags("upload", args)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	resp := app.Upload(req)
	return printJSON(resp, resp.OK)
}

func runServe(args []string) int {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	listen := fs.String("listen", app.DefaultListen, "仅本机")
	cookie := fs.String("cookie", app.DefaultCookiePath(), "默认 B 站账号文件")
	_ = fs.Parse(args)
	if err := app.ListenAndServe(*listen, *cookie); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func runMCP() int {
	if err := mcp.ServeStdio(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func parseUploadFlags(name string, args []string) (app.UploadRequest, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var req app.UploadRequest
	var imagesCSV string
	fs.StringVar(&req.Platform, "platform", "", "平台（支持逗号分隔多发）：bilibili,xiaohongshu,douyin")
	fs.StringVar(&req.Account, "account", "", "账号别名，默认 default")
	fs.StringVar(&req.Dir, "dir", "", "素材目录（视频或图文）")
	fs.StringVar(&req.File, "file", "", "单个视频或图片")
	fs.StringVar(&imagesCSV, "images", "", "图文模式：逗号分隔的图片路径列表")
	fs.StringVar(&req.MediaType, "media-type", "", "video 或 images（默认自动识别）")
	fs.StringVar(&req.Cover, "cover", "", "显式指定封面图片路径")
	fs.StringVar(&req.CoverVertical, "cover-vertical", "", "可选：竖版封面路径（如抖音 3:4 竖封面）")
	fs.StringVar(&req.CoverDir, "cover-dir", "", "封面目录")
	fs.StringVar(&req.Cookie, "cookie", "", "B 站账号文件")
	fs.StringVar(&req.CDPURL, "cdp", "", "本机 Chrome 远程调试地址，如 http://127.0.0.1:9222")
	fs.StringVar(&req.Proxy, "proxy", "", "浏览器代理地址")
	fs.BoolVar(&req.Headless, "headless", false, "无头模式运行浏览器")
	fs.StringVar(&req.Title, "title", "", "稿件标题，可用 {{name}}")
	fs.StringVar(&req.CollectionTitle, "collection-title", "", "合集内标题，可用 {{name}}")
	fs.StringVar(&req.Desc, "desc", "", "正文/简介")
	fs.StringVar(&req.Tag, "tag", "", "逗号分隔的话题标签")
	fs.StringVar(&req.Mode, "mode", "", "发布模式: publish | schedule | draft")
	fs.StringVar(&req.ScheduleTime, "schedule-time", "", "定时发布时间，如 \"2026-12-05 18:00\"")
	fs.StringVar(&req.Visibility, "visibility", "", "可见性: public | private | friends")
	fs.BoolVar(&req.AIGenerated, "ai-generated", false, "勾选 AI 生成内容声明")
	fs.BoolVar(&req.Original, "original", false, "勾选原创声明（小红书）")
	fs.StringVar(&req.POI, "poi", "", "地点打卡 POI（小红书/抖音）")
	fs.Int64Var(&req.Tid, "tid", 0, "B 站分区")
	fs.Int64Var(&req.Copyright, "copyright", 0, "B 站 1原创 2转载")
	fs.StringVar(&req.Source, "source", "", "B 站转载来源")
	fs.Int64Var(&req.CollectionID, "collection-id", 0, "B 站合集 id")
	fs.StringVar(&req.CollectionName, "collection-name", "", "抖音合集名称")
	fs.Int64Var(&req.NoDisturbance, "no-disturbance", 0, "B 站 1 不推送")
	fs.Int64Var(&req.DTime, "dtime", 0, "预约 unix 秒")
	fs.IntVar(&req.Threads, "threads", 0, "B 站上传线程")
	fs.IntVar(&req.Limit, "limit", 0, "最多几个文件")
	fs.IntVar(&req.IntervalSeconds, "interval", 0, "间隔秒")
	fs.BoolVar(&req.DryRun, "dry-run", false, "只校验与预览")
	if err := fs.Parse(args); err != nil {
		return req, err
	}
	if imagesCSV != "" {
		for _, p := range strings.Split(imagesCSV, ",") {
			if p = strings.TrimSpace(p); p != "" {
				req.Images = append(req.Images, p)
			}
		}
	}
	if req.Dir == "" && req.File == "" && len(req.Images) == 0 {
		return req, fmt.Errorf("必须指定 --dir、--file 或 --images")
	}
	return req, nil
}

func printJSON(v any, ok bool) int {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
	if !ok {
		return 1
	}
	return 0
}

package article

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Meta holds normalized article metadata parsed from YAML frontmatter or content fallback.
type Meta struct {
	Title    string   `json:"title,omitempty"`
	Author   string   `json:"author,omitempty"`
	Digest   string   `json:"digest,omitempty"`
	Cover    string   `json:"cover,omitempty"`
	Source   string   `json:"source,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	Original bool     `json:"original,omitempty"`
}

// Article represents a parsed Markdown or HTML article ready for publishing.
type Article struct {
	Path        string   `json:"path,omitempty"`
	BaseDir     string   `json:"base_dir,omitempty"`
	Meta        Meta     `json:"meta"`
	Markdown    string   `json:"markdown,omitempty"`
	HTML        string   `json:"html,omitempty"`
	PlainText   string   `json:"plain_text,omitempty"`
	LocalImages []string `json:"local_images,omitempty"`
}

type themePalette struct {
	Accent       string
	AccentSoft   string
	Text         string
	Muted        string
	Border       string
	QuoteBg      string
	CodeInlineBg string
	CodeInlineFg string
	CodeBlockBg  string
	CodeBlockFg  string
	TableHeadBg  string
	TableStripe  string
}

var themes = map[string]themePalette{
	"default": {
		Accent:       "#07c160",
		AccentSoft:   "#eefaf2",
		Text:         "#2b2b2b",
		Muted:        "#6b7280",
		Border:       "#e5e7eb",
		QuoteBg:      "#f7f9f8",
		CodeInlineBg: "#f3f4f6",
		CodeInlineFg: "#c7254e",
		CodeBlockBg:  "#f6f8fa",
		CodeBlockFg:  "#24292f",
		TableHeadBg:  "#f3faf6",
		TableStripe:  "#fafafa",
	},
	"tech": {
		Accent:       "#2563eb",
		AccentSoft:   "#eff6ff",
		Text:         "#1f2937",
		Muted:        "#64748b",
		Border:       "#dbeafe",
		QuoteBg:      "#f8fafc",
		CodeInlineBg: "#eff6ff",
		CodeInlineFg: "#1d4ed8",
		CodeBlockBg:  "#f8fafc",
		CodeBlockFg:  "#1e293b",
		TableHeadBg:  "#eff6ff",
		TableStripe:  "#f8fafc",
	},
	"warm": {
		Accent:       "#b45309",
		AccentSoft:   "#fef3c7",
		Text:         "#332b24",
		Muted:        "#78716c",
		Border:       "#e7e0d8",
		QuoteBg:      "#faf6f0",
		CodeInlineBg: "#f5efe6",
		CodeInlineFg: "#9a3412",
		CodeBlockBg:  "#faf6f0",
		CodeBlockFg:  "#332b24",
		TableHeadBg:  "#f7efe5",
		TableStripe:  "#fcfaf7",
	},
}

var (
	reHeading      = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*#*\s*$`)
	reFence        = regexp.MustCompile("^```([a-zA-Z0-9_+.-]*)\\s*$")
	reOrderedList  = regexp.MustCompile(`^(\d+)\.\s+(.*)$`)
	reUnordered    = regexp.MustCompile(`^[-*+]\s+(.*)$`)
	reHR           = regexp.MustCompile(`^(?:[-*_]\s*){3,}$`)
	reHTMLImgSrc   = regexp.MustCompile(`(?i)<img\b[^>]*\bsrc=["']([^"']+)["'][^>]*>`)
	reLocalSrcAttr = regexp.MustCompile(`\s*data-local-src=["']([^"']+)["']`)
	reHTMLTag      = regexp.MustCompile(`<[^>]+>`)
)

// ParseFile reads a .md/.markdown/.html/.htm file and extracts metadata, rendered HTML, and local images.
func ParseFile(path string) (*Article, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	rawBytes, err := os.ReadFile(absPath)
	if err != nil {
		return nil, fmt.Errorf("读取文章文件失败: %w", err)
	}
	raw := strings.ReplaceAll(string(rawBytes), "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	baseDir := filepath.Dir(absPath)
	ext := strings.ToLower(filepath.Ext(absPath))

	art := &Article{
		Path:    absPath,
		BaseDir: baseDir,
	}

	if ext == ".html" || ext == ".htm" {
		art.HTML = raw
		art.PlainText = stripHTMLText(raw)
		art.LocalImages = extractHTMLImages(raw, baseDir)
		art.Meta.Title = extractHTMLTitle(raw)
		if art.Meta.Digest == "" {
			art.Meta.Digest = buildDigest(art.PlainText, 110)
		}
		if art.Meta.Cover == "" && len(art.LocalImages) > 0 {
			art.Meta.Cover = art.LocalImages[0]
		}
		return art, nil
	}

	meta, body := parseFrontmatter(raw, baseDir)
	if meta.Title == "" {
		meta.Title = extractFirstH1(body)
	}
	body = stripDuplicateH1(body, meta.Title)

	renderedHTML, plain, imgs := RenderMarkdown(body, baseDir, "default", meta.Source)
	if meta.Digest == "" {
		meta.Digest = buildDigest(plain, 110)
	}
	if meta.Cover == "" && len(imgs) > 0 {
		meta.Cover = imgs[0]
	}

	art.Meta = meta
	art.Markdown = body
	art.HTML = renderedHTML
	art.PlainText = plain
	art.LocalImages = imgs
	return art, nil
}

// RenderMarkdown converts Markdown to WeChat-compatible inline-styled HTML.
func RenderMarkdown(md string, baseDir string, theme string, sourceURL string) (string, string, []string) {
	pal, ok := themes[strings.ToLower(strings.TrimSpace(theme))]
	if !ok {
		pal = themes["default"]
	}
	norm := strings.ReplaceAll(md, "\r\n", "\n")
	norm = strings.ReplaceAll(norm, "\r", "\n")
	// Strip frontmatter if RenderMarkdown is called directly with raw markdown text.
	_, body := parseFrontmatter(norm, baseDir)
	lines := strings.Split(body, "\n")

	ctx := &renderCtx{
		baseDir:   baseDir,
		pal:       pal,
		linkIndex: map[string]int{},
		imgSeen:   map[string]bool{},
	}

	var out strings.Builder
	out.WriteString(fmt.Sprintf(`<section style="font-family:-apple-system,BlinkMacSystemFont,'Helvetica Neue','PingFang SC','Hiragino Sans GB','Microsoft YaHei',sans-serif;font-size:16px;line-height:1.75;color:%s;word-break:break-word;text-align:left;">`, pal.Text))

	var plain strings.Builder
	i := 0
	for i < len(lines) {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			i++
			continue
		}

		// Fenced code block.
		if m := reFence.FindStringSubmatch(trimmed); m != nil {
			lang := strings.TrimSpace(m[1])
			i++
			var codeLines []string
			for i < len(lines) {
				if strings.TrimSpace(lines[i]) == "```" {
					i++
					break
				}
				codeLines = append(codeLines, lines[i])
				i++
			}
			out.WriteString(renderCodeBlock(lang, strings.Join(codeLines, "\n"), pal))
			continue
		}

		// Horizontal rule.
		if reHR.MatchString(trimmed) {
			out.WriteString(fmt.Sprintf(`<hr style="border:none;border-top:1px solid %s;margin:24px 0;"/>`, pal.Border))
			i++
			continue
		}

		// Heading.
		if m := reHeading.FindStringSubmatch(trimmed); m != nil {
			level := len(m[1])
			text := strings.TrimSpace(m[2])
			out.WriteString(renderHeading(level, text, ctx))
			plain.WriteString(stripMarkdownInline(text))
			plain.WriteByte(' ')
			i++
			continue
		}

		// Blockquote / Callout.
		if strings.HasPrefix(trimmed, ">") {
			var quoteLines []string
			for i < len(lines) {
				qt := strings.TrimSpace(lines[i])
				if !strings.HasPrefix(qt, ">") {
					break
				}
				content := strings.TrimPrefix(qt, ">")
				content = strings.TrimPrefix(content, " ")
				quoteLines = append(quoteLines, content)
				i++
			}
			qHTML, qPlain := renderBlockquote(quoteLines, ctx)
			out.WriteString(qHTML)
			plain.WriteString(qPlain)
			plain.WriteByte(' ')
			continue
		}

		// Table (header + separator row).
		if strings.Contains(trimmed, "|") && i+1 < len(lines) && isTableSeparator(lines[i+1]) {
			var tableLines []string
			for i < len(lines) && strings.Contains(strings.TrimSpace(lines[i]), "|") {
				tableLines = append(tableLines, lines[i])
				i++
			}
			tHTML, tPlain := renderTable(tableLines, ctx)
			out.WriteString(tHTML)
			plain.WriteString(tPlain)
			plain.WriteByte(' ')
			continue
		}

		// Unordered list (preserve nesting indent bucket).
		if reUnordered.MatchString(trimmed) {
			nested := leadingSpaces(line) >= 2
			var items []string
			for i < len(lines) {
				if (leadingSpaces(lines[i]) >= 2) != nested {
					break
				}
				lt := strings.TrimSpace(lines[i])
				m := reUnordered.FindStringSubmatch(lt)
				if m == nil {
					break
				}
				items = append(items, m[1])
				i++
			}
			lHTML, lPlain := renderList(false, items, 1, nested, ctx)
			out.WriteString(lHTML)
			plain.WriteString(lPlain)
			plain.WriteByte(' ')
			continue
		}

		// Ordered list (preserve start number and nesting indent bucket).
		if m0 := reOrderedList.FindStringSubmatch(trimmed); m0 != nil {
			nested := leadingSpaces(line) >= 2
			startNum, _ := strconv.Atoi(m0[1])
			if startNum < 1 {
				startNum = 1
			}
			var items []string
			for i < len(lines) {
				if (leadingSpaces(lines[i]) >= 2) != nested {
					break
				}
				lt := strings.TrimSpace(lines[i])
				m := reOrderedList.FindStringSubmatch(lt)
				if m == nil {
					break
				}
				items = append(items, m[2])
				i++
			}
			lHTML, lPlain := renderList(true, items, startNum, nested, ctx)
			out.WriteString(lHTML)
			plain.WriteString(lPlain)
			plain.WriteByte(' ')
			continue
		}

		// Standalone image line (standard or Obsidian wiki embed).
		if imgTag, ok := tryRenderStandaloneImage(trimmed, ctx); ok {
			out.WriteString(imgTag)
			i++
			continue
		}

		// Paragraph: accumulate contiguous normal lines.
		var paraLines []string
		for i < len(lines) {
			pt := strings.TrimSpace(lines[i])
			if pt == "" || reFence.MatchString(pt) || reHR.MatchString(pt) ||
				reHeading.MatchString(pt) || strings.HasPrefix(pt, ">") ||
				reUnordered.MatchString(pt) || reOrderedList.MatchString(pt) ||
				(strings.Contains(pt, "|") && i+1 < len(lines) && isTableSeparator(lines[i+1])) ||
				isStandaloneImageLine(pt) {
				break
			}
			paraLines = append(paraLines, pt)
			i++
		}
		joined := strings.Join(paraLines, " ")
		rendered := ctx.renderInline(joined)
		out.WriteString(fmt.Sprintf(`<p style="margin:0 0 16px 0;font-size:16px;line-height:1.75;color:%s;text-align:left;">%s</p>`, pal.Text, rendered))
		plain.WriteString(stripMarkdownInline(joined))
		plain.WriteByte(' ')
	}

	// Ensure sourceURL (only when it is an actual http/https URL) is preserved in reference links.
	if src := strings.TrimSpace(sourceURL); (strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://")) && !strings.Contains(src, "mp.weixin.qq.com") {
		if _, exists := ctx.linkIndex[src]; !exists {
			ctx.addRefLink("原文出处", src)
		}
	}

	if len(ctx.links) > 0 {
		out.WriteString(renderReferences(ctx.links, pal))
	}

	out.WriteString(`</section>`)
	return out.String(), strings.TrimSpace(plain.String()), ctx.localImages
}

// ReplaceLocalImages replaces local image srcs in rendered HTML with uploaded CDN URLs.
func ReplaceLocalImages(htmlStr string, uploaded map[string]string) string {
	if len(uploaded) == 0 {
		return htmlStr
	}
	reImgTag := regexp.MustCompile(`(?i)<img\b[^>]*>`)
	return reImgTag.ReplaceAllStringFunc(htmlStr, func(tag string) string {
		m := reLocalSrcAttr.FindStringSubmatch(tag)
		var localPath string
		if len(m) > 1 {
			localPath = html.UnescapeString(m[1])
		} else {
			sm := reHTMLImgSrc.FindStringSubmatch(tag)
			if len(sm) > 1 {
				localPath = html.UnescapeString(sm[1])
			}
		}
		cdnURL, ok := uploaded[localPath]
		if !ok || cdnURL == "" {
			return tag
		}
		updated := reLocalSrcAttr.ReplaceAllString(tag, "")
		safeURL := strings.Replace(cdnURL, "http://mmbiz.qpic.cn/", "https://mmbiz.qpic.cn/", 1)
		updated = reHTMLImgSrc.ReplaceAllStringFunc(updated, func(s string) string {
			// Replace src="..." inside the <img ...> tag and add WeChat's data-src attribute.
			reSrcOnly := regexp.MustCompile(`(?i)\bsrc=["'][^"']*["']`)
			esc := html.EscapeString(safeURL)
			return reSrcOnly.ReplaceAllString(s, fmt.Sprintf(`src="%s" data-src="%s"`, esc, esc))
		})
		return updated
	})
}

type refLink struct {
	Index int
	Label string
	URL   string
}

type renderCtx struct {
	baseDir     string
	pal         themePalette
	links       []refLink
	linkIndex   map[string]int
	localImages []string
	imgSeen     map[string]bool
}

func (c *renderCtx) addRefLink(label, url string) int {
	if idx, ok := c.linkIndex[url]; ok {
		return idx
	}
	idx := len(c.links) + 1
	c.linkIndex[url] = idx
	if label == "" {
		label = url
	}
	c.links = append(c.links, refLink{Index: idx, Label: label, URL: url})
	return idx
}

func (c *renderCtx) recordLocalImage(rawPath string) (absPath string, isRemote bool) {
	p := strings.TrimSpace(rawPath)
	p = strings.Trim(p, "<>")
	if strings.HasPrefix(p, "http://") || strings.HasPrefix(p, "https://") || strings.HasPrefix(p, "data:") {
		return p, true
	}
	if idx := strings.IndexAny(p, "?#"); idx > 0 && !fileExists(p) {
		p = p[:idx]
	}
	if !filepath.IsAbs(p) && c.baseDir != "" {
		p = filepath.Join(c.baseDir, p)
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	if !c.imgSeen[p] {
		c.imgSeen[p] = true
		c.localImages = append(c.localImages, p)
	}
	return p, false
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func parseFrontmatter(raw, baseDir string) (Meta, string) {
	var meta Meta
	if !strings.HasPrefix(raw, "---\n") {
		return meta, raw
	}
	rest := raw[4:]
	endIdx := strings.Index(rest, "\n---\n")
	sepLen := 5
	if endIdx < 0 {
		if strings.HasSuffix(rest, "\n---") {
			endIdx = len(rest) - 4
			sepLen = 4
		} else {
			return meta, raw
		}
	}
	yamlBlock := rest[:endIdx]
	body := rest[endIdx+sepLen:]

	lines := strings.Split(yamlBlock, "\n")
	var currentListKey string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "- ") && currentListKey != "" {
			val := cleanYAMLValue(strings.TrimPrefix(trimmed, "- "))
			switch currentListKey {
			case "tags":
				if val != "" {
					meta.Tags = append(meta.Tags, val)
				}
			case "author":
				if meta.Author == "" && val != "" {
					meta.Author = val
				}
			}
			continue
		}
		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			currentListKey = ""
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:colon]))
		valRaw := strings.TrimSpace(line[colon+1:])
		if valRaw == "" {
			currentListKey = key
			continue
		}
		currentListKey = ""
		val := cleanYAMLValue(valRaw)
		switch key {
		case "title":
			meta.Title = val
		case "author":
			if strings.HasPrefix(valRaw, "[") && strings.HasSuffix(valRaw, "]") {
				items := parseYAMLInlineList(valRaw)
				if len(items) > 0 {
					meta.Author = items[0]
				}
			} else {
				meta.Author = val
			}
		case "digest", "summary", "description", "desc":
			if meta.Digest == "" {
				meta.Digest = val
			}
		case "cover", "image", "thumbnail":
			if meta.Cover == "" && val != "" {
				meta.Cover = resolveAssetPath(val, baseDir)
			}
		case "source", "source_url", "origin_url":
			if meta.Source == "" {
				meta.Source = val
			}
		case "tags":
			if strings.HasPrefix(valRaw, "[") && strings.HasSuffix(valRaw, "]") {
				meta.Tags = append(meta.Tags, parseYAMLInlineList(valRaw)...)
			} else if val != "" {
				for _, part := range strings.Split(val, ",") {
					if p := strings.TrimSpace(part); p != "" {
						meta.Tags = append(meta.Tags, p)
					}
				}
			}
		case "original":
			meta.Original = strings.EqualFold(val, "true") || val == "1" || val == "yes"
		}
	}
	return meta, strings.TrimLeft(body, "\n")
}

func cleanYAMLValue(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 {
		if (v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'') {
			v = v[1 : len(v)-1]
		}
	}
	return strings.TrimSpace(v)
}

func parseYAMLInlineList(v string) []string {
	inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(v, "["), "]"))
	if inner == "" {
		return nil
	}
	parts := strings.Split(inner, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if cleaned := cleanYAMLValue(p); cleaned != "" {
			out = append(out, cleaned)
		}
	}
	return out
}

func resolveAssetPath(p, baseDir string) string {
	p = strings.TrimSpace(p)
	if strings.HasPrefix(p, "![[") && strings.HasSuffix(p, "]]") {
		p = strings.TrimSuffix(strings.TrimPrefix(p, "![["), "]]")
		if bar := strings.IndexByte(p, '|'); bar >= 0 {
			p = p[:bar]
		}
	}
	if strings.HasPrefix(p, "http://") || strings.HasPrefix(p, "https://") {
		return p
	}
	if !filepath.IsAbs(p) && baseDir != "" {
		p = filepath.Join(baseDir, p)
	}
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

func extractFirstH1(body string) string {
	inFence := false
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if reFence.MatchString(trimmed) {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if strings.HasPrefix(trimmed, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
		}
	}
	return ""
}

func stripDuplicateH1(body, title string) string {
	if title == "" {
		return body
	}
	lines := strings.Split(body, "\n")
	for idx, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "# ") {
			h1 := strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
			if strings.EqualFold(h1, strings.TrimSpace(title)) {
				lines = append(lines[:idx], lines[idx+1:]...)
				return strings.TrimLeft(strings.Join(lines, "\n"), "\n")
			}
		}
		break
	}
	return body
}

func renderHeading(level int, text string, ctx *renderCtx) string {
	pal := ctx.pal
	inner := ctx.renderInline(text)
	switch level {
	case 1:
		return fmt.Sprintf(`<h1 style="font-size:22px;font-weight:700;color:%s;margin:28px 0 16px 0;padding-bottom:8px;border-bottom:2px solid %s;line-height:1.4;">%s</h1>`, pal.Text, pal.Accent, inner)
	case 2:
		return fmt.Sprintf(`<h2 style="font-size:19px;font-weight:700;color:%s;margin:26px 0 14px 0;padding-left:10px;border-left:4px solid %s;line-height:1.4;">%s</h2>`, pal.Text, pal.Accent, inner)
	case 3:
		return fmt.Sprintf(`<h3 style="font-size:17px;font-weight:700;color:%s;margin:20px 0 10px 0;line-height:1.45;">%s</h3>`, pal.Text, inner)
	default:
		return fmt.Sprintf(`<h4 style="font-size:16px;font-weight:700;color:%s;margin:16px 0 8px 0;line-height:1.45;">%s</h4>`, pal.Muted, inner)
	}
}

func renderCodeBlock(lang, code string, pal themePalette) string {
	escaped := html.EscapeString(code)
	header := ""
	if lang != "" {
		header = fmt.Sprintf(`<section style="padding:5px 14px;background:%s;border-bottom:1px solid %s;text-align:right;"><span style="font-size:12px;color:%s;font-family:Menlo,Monaco,Consolas,monospace;">%s</span></section>`, pal.TableHeadBg, pal.Border, pal.Muted, html.EscapeString(lang))
	}
	return fmt.Sprintf(`<section style="margin:18px 0;border-radius:8px;overflow:hidden;background:%s;border:1px solid %s;text-align:left;">%s<pre style="margin:0;padding:12px 14px;overflow-x:auto;font-family:Menlo,Monaco,Consolas,'Courier New',monospace;font-size:13px;line-height:1.6;color:%s;white-space:pre;word-wrap:normal;text-align:left;"><code style="white-space:pre;text-align:left;color:%s;">%s</code></pre></section>`, pal.CodeBlockBg, pal.Border, header, pal.CodeBlockFg, pal.CodeBlockFg, escaped)
}

func renderBlockquote(quoteLines []string, ctx *renderCtx) (string, string) {
	pal := ctx.pal
	if len(quoteLines) == 0 {
		return "", ""
	}
	calloutTitle := ""
	borderColor := pal.Accent
	bgColor := pal.QuoteBg
	first := strings.TrimSpace(quoteLines[0])
	if strings.HasPrefix(first, "[!") && strings.Contains(first, "]") {
		end := strings.IndexByte(first, ']')
		kind := strings.ToUpper(strings.TrimSpace(first[2:end]))
		rest := strings.TrimSpace(first[end+1:])
		if rest != "" {
			calloutTitle = kind + " · " + rest
		} else {
			calloutTitle = kind
		}
		if kind == "WARNING" || kind == "CAUTION" {
			borderColor = "#d97706"
			bgColor = "#fffbeb"
		}
		quoteLines = quoteLines[1:]
	}

	var b strings.Builder
	var plain strings.Builder
	b.WriteString(fmt.Sprintf(`<section style="margin:18px 0;padding:12px 16px;border-left:4px solid %s;background:%s;border-radius:0 6px 6px 0;color:%s;font-size:15px;line-height:1.7;text-align:left;">`, borderColor, bgColor, pal.Muted))
	if calloutTitle != "" {
		b.WriteString(fmt.Sprintf(`<p style="margin:0 0 6px 0;font-weight:700;color:%s;text-align:left;">%s</p>`, borderColor, html.EscapeString(calloutTitle)))
		plain.WriteString(calloutTitle + " ")
	}
	for idx, l := range quoteLines {
		t := strings.TrimSpace(l)
		if t == "" {
			continue
		}
		margin := "0 0 6px 0"
		if idx == len(quoteLines)-1 {
			margin = "0"
		}
		b.WriteString(fmt.Sprintf(`<p style="margin:%s;text-align:left;">%s</p>`, margin, ctx.renderInline(t)))
		plain.WriteString(stripMarkdownInline(t) + " ")
	}
	b.WriteString(`</section>`)
	return b.String(), strings.TrimSpace(plain.String())
}

func leadingSpaces(line string) int {
	n := 0
	for _, r := range line {
		if r == ' ' {
			n++
		} else if r == '\t' {
			n += 2
		} else {
			break
		}
	}
	return n
}

func renderList(ordered bool, items []string, startNum int, nested bool, ctx *renderCtx) (string, string) {
	pal := ctx.pal
	tag := "ul"
	listStyle := "disc"
	if ordered {
		tag = "ol"
		listStyle = "decimal"
	} else if nested {
		listStyle = "circle"
	}
	startAttr := ""
	if ordered && startNum > 1 {
		startAttr = fmt.Sprintf(` start="%d"`, startNum)
	}
	margin := "0 0 16px 0"
	if nested {
		margin = "0 0 12px 18px"
	}
	var b strings.Builder
	var plain strings.Builder
	b.WriteString(fmt.Sprintf(`<%s%s style="margin:%s;padding-left:22px;list-style-type:%s;color:%s;text-align:left;">`, tag, startAttr, margin, listStyle, pal.Text))
	for _, item := range items {
		b.WriteString(fmt.Sprintf(`<li style="margin:6px 0;line-height:1.7;text-align:left;"><p style="margin:0;text-align:left;">%s</p></li>`, ctx.renderInline(item)))
		plain.WriteString(stripMarkdownInline(item) + " ")
	}
	b.WriteString(fmt.Sprintf(`</%s>`, tag))
	return b.String(), strings.TrimSpace(plain.String())
}

func isTableSeparator(line string) bool {
	t := strings.TrimSpace(line)
	if !strings.Contains(t, "|") || !strings.Contains(t, "-") {
		return false
	}
	cells := splitTableRow(t)
	if len(cells) == 0 {
		return false
	}
	for _, c := range cells {
		c = strings.Trim(strings.TrimSpace(c), ":")
		if len(c) < 3 || strings.Trim(c, "-") != "" {
			return false
		}
	}
	return true
}

func splitTableRow(line string) []string {
	t := strings.TrimSpace(line)
	t = strings.TrimPrefix(t, "|")
	t = strings.TrimSuffix(t, "|")
	parts := strings.Split(t, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func renderTable(lines []string, ctx *renderCtx) (string, string) {
	pal := ctx.pal
	if len(lines) < 2 {
		return "", ""
	}
	headers := splitTableRow(lines[0])
	var b strings.Builder
	var plain strings.Builder
	b.WriteString(fmt.Sprintf(`<section style="margin:18px 0;overflow-x:auto;"><table style="width:100%%;border-collapse:collapse;font-size:14.5px;border:1px solid %s;">`, pal.Border))
	b.WriteString("<thead><tr>")
	for _, h := range headers {
		b.WriteString(fmt.Sprintf(`<th style="padding:10px 12px;border:1px solid %s;background:%s;font-weight:700;text-align:left;color:%s;">%s</th>`, pal.Border, pal.TableHeadBg, pal.Text, ctx.renderInline(h)))
		plain.WriteString(stripMarkdownInline(h) + " ")
	}
	b.WriteString("</tr></thead><tbody>")
	for rowIdx, line := range lines[2:] {
		cells := splitTableRow(line)
		bg := "#ffffff"
		if rowIdx%2 == 1 {
			bg = pal.TableStripe
		}
		b.WriteString(fmt.Sprintf(`<tr style="background:%s;">`, bg))
		for col := 0; col < len(headers); col++ {
			val := ""
			if col < len(cells) {
				val = cells[col]
			}
			b.WriteString(fmt.Sprintf(`<td style="padding:9px 12px;border:1px solid %s;color:%s;">%s</td>`, pal.Border, pal.Text, ctx.renderInline(val)))
			if val != "" {
				plain.WriteString(stripMarkdownInline(val) + " ")
			}
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</tbody></table></section>")
	return b.String(), strings.TrimSpace(plain.String())
}

func isStandaloneImageLine(trimmed string) bool {
	if strings.HasPrefix(trimmed, "![[") && strings.HasSuffix(trimmed, "]]") && !strings.Contains(trimmed[3:len(trimmed)-2], "\n") {
		return true
	}
	if strings.HasPrefix(trimmed, "![") && strings.HasSuffix(trimmed, ")") {
		closeBracket := strings.Index(trimmed, "](")
		return closeBracket > 1 && strings.LastIndex(trimmed, ")")==len(trimmed)-1
	}
	return false
}

func tryRenderStandaloneImage(trimmed string, ctx *renderCtx) (string, bool) {
	if !isStandaloneImageLine(trimmed) {
		return "", false
	}
	var alt, rawPath string
	if strings.HasPrefix(trimmed, "![[") && strings.HasSuffix(trimmed, "]]") {
		inner := trimmed[3 : len(trimmed)-2]
		if bar := strings.IndexByte(inner, '|'); bar >= 0 {
			rawPath = strings.TrimSpace(inner[:bar])
			alt = strings.TrimSpace(inner[bar+1:])
		} else {
			rawPath = strings.TrimSpace(inner)
		}
	} else {
		sep := strings.Index(trimmed, "](")
		if sep < 0 {
			return "", false
		}
		alt = trimmed[2:sep]
		rawPath = trimmed[sep+2 : len(trimmed)-1]
	}
	resolved, isRemote := ctx.recordLocalImage(rawPath)
	localAttr := ""
	if !isRemote {
		localAttr = fmt.Sprintf(` data-local-src="%s"`, html.EscapeString(resolved))
	}
	caption := ""
	if strings.TrimSpace(alt) != "" {
		caption = fmt.Sprintf(`<p style="margin:6px 0 0 0;font-size:13px;color:%s;text-align:center;">%s</p>`, ctx.pal.Muted, html.EscapeString(alt))
	}
	return fmt.Sprintf(`<section style="margin:18px 0;text-align:center;"><img src="%s"%s alt="%s" style="max-width:100%%;height:auto;border-radius:6px;display:block;margin:0 auto;"/>%s</section>`, html.EscapeString(resolved), localAttr, html.EscapeString(alt), caption), true
}

func renderReferences(links []refLink, pal themePalette) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf(`<section style="margin-top:28px;padding-top:16px;border-top:1px dashed %s;text-align:left;"><p style="margin:0 0 10px 0;font-size:14px;font-weight:700;color:%s;text-align:left;">参考链接</p>`, pal.Border, pal.Muted))
	for _, l := range links {
		b.WriteString(fmt.Sprintf(`<p style="margin:0 0 6px 0;font-size:13px;line-height:1.6;color:%s;word-break:break-word;overflow-wrap:anywhere;text-align:left;">[%d] %s：%s</p>`, pal.Muted, l.Index, html.EscapeString(l.Label), html.EscapeString(l.URL)))
	}
	b.WriteString(`</section>`)
	return b.String()
}

func (c *renderCtx) renderInline(text string) string {
	var b strings.Builder
	i := 0
	n := len(text)
	for i < n {
		// Inline code: `code`
		if text[i] == '`' {
			if end := strings.IndexByte(text[i+1:], '`'); end >= 0 {
				code := text[i+1 : i+1+end]
				b.WriteString(fmt.Sprintf(`<code style="padding:2px 6px;margin:0 2px;border-radius:4px;background:%s;color:%s;font-family:Menlo,Monaco,Consolas,monospace;font-size:13.5px;">%s</code>`, c.pal.CodeInlineBg, c.pal.CodeInlineFg, html.EscapeString(code)))
				i = i + 1 + end + 1
				continue
			}
		}

		// Obsidian image embed: ![[path]]
		if strings.HasPrefix(text[i:], "![[") {
			if end := strings.Index(text[i+3:], "]]"); end >= 0 {
				inner := text[i+3 : i+3+end]
				rawPath, alt := inner, ""
				if bar := strings.IndexByte(inner, '|'); bar >= 0 {
					rawPath = strings.TrimSpace(inner[:bar])
					alt = strings.TrimSpace(inner[bar+1:])
				}
				resolved, isRemote := c.recordLocalImage(rawPath)
				localAttr := ""
				if !isRemote {
					localAttr = fmt.Sprintf(` data-local-src="%s"`, html.EscapeString(resolved))
				}
				b.WriteString(fmt.Sprintf(`<img src="%s"%s alt="%s" style="max-width:100%%;height:auto;border-radius:6px;"/>`, html.EscapeString(resolved), localAttr, html.EscapeString(alt)))
				i = i + 3 + end + 2
				continue
			}
		}

		// Inline Markdown image: ![alt](src)
		if strings.HasPrefix(text[i:], "![") {
			if sep := strings.Index(text[i+2:], "]("); sep >= 0 {
				if end := strings.IndexByte(text[i+2+sep+2:], ')'); end >= 0 {
					alt := text[i+2 : i+2+sep]
					rawPath := text[i+2+sep+2 : i+2+sep+2+end]
					resolved, isRemote := c.recordLocalImage(rawPath)
					localAttr := ""
					if !isRemote {
						localAttr = fmt.Sprintf(` data-local-src="%s"`, html.EscapeString(resolved))
					}
					b.WriteString(fmt.Sprintf(`<img src="%s"%s alt="%s" style="max-width:100%%;height:auto;border-radius:6px;"/>`, html.EscapeString(resolved), localAttr, html.EscapeString(alt)))
					i = i + 2 + sep + 2 + end + 1
					continue
				}
			}
		}

		// Markdown link: [label](url)
		if text[i] == '[' {
			if sep := strings.Index(text[i+1:], "]("); sep >= 0 {
				if end := strings.IndexByte(text[i+1+sep+2:], ')'); end >= 0 {
					label := text[i+1 : i+1+sep]
					target := strings.TrimSpace(text[i+1+sep+2 : i+1+sep+2+end])
					if strings.Contains(target, "mp.weixin.qq.com") {
						b.WriteString(fmt.Sprintf(`<a href="%s" style="color:%s;text-decoration:underline;">%s</a>`, html.EscapeString(target), c.pal.Accent, c.renderInline(label)))
					} else if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") {
						idx := c.addRefLink(stripMarkdownInline(label), target)
						b.WriteString(fmt.Sprintf(`<span style="color:%s;border-bottom:1px dashed %s;">%s</span><sup style="color:%s;font-size:12px;">[%d]</sup>`, c.pal.Accent, c.pal.Accent, c.renderInline(label), c.pal.Accent, idx))
					} else {
						b.WriteString(c.renderInline(label))
					}
					i = i + 1 + sep + 2 + end + 1
					continue
				}
			}
		}

		// Bold: **text**
		if strings.HasPrefix(text[i:], "**") {
			if end := strings.Index(text[i+2:], "**"); end >= 0 {
				inner := text[i+2 : i+2+end]
				b.WriteString(fmt.Sprintf(`<strong style="font-weight:700;color:%s;">%s</strong>`, c.pal.Text, c.renderInline(inner)))
				i = i + 2 + end + 2
				continue
			}
		}

		// Strikethrough: ~~text~~
		if strings.HasPrefix(text[i:], "~~") {
			if end := strings.Index(text[i+2:], "~~"); end >= 0 {
				inner := text[i+2 : i+2+end]
				b.WriteString(fmt.Sprintf(`<del style="color:%s;">%s</del>`, c.pal.Muted, c.renderInline(inner)))
				i = i + 2 + end + 2
				continue
			}
		}

		// Italic: *text*
		if text[i] == '*' && !strings.HasPrefix(text[i:], "**") {
			if end := strings.IndexByte(text[i+1:], '*'); end > 0 {
				inner := text[i+1 : i+1+end]
				b.WriteString(fmt.Sprintf(`<em style="font-style:italic;">%s</em>`, c.renderInline(inner)))
				i = i + 1 + end + 1
				continue
			}
		}

		_, size := utf8.DecodeRuneInString(text[i:])
		b.WriteString(html.EscapeString(text[i : i+size]))
		i += size
	}
	return b.String()
}

func stripMarkdownInline(s string) string {
	reWikiImg := regexp.MustCompile(`!\[\[[^\]]+\]\]`)
	reStdImg := regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	reLink := regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	s = reWikiImg.ReplaceAllString(s, "")
	s = reStdImg.ReplaceAllString(s, "")
	s = reLink.ReplaceAllString(s, "$1")
	s = strings.NewReplacer("**", "", "~~", "", "`", "", "*", "").Replace(s)
	return strings.TrimSpace(s)
}

func buildDigest(plain string, maxRunes int) string {
	cleaned := strings.Join(strings.Fields(plain), " ")
	runes := []rune(cleaned)
	if len(runes) <= maxRunes {
		return cleaned
	}
	return strings.TrimSpace(string(runes[:maxRunes])) + "…"
}

func extractHTMLImages(raw, baseDir string) []string {
	matches := reHTMLImgSrc.FindAllStringSubmatch(raw, -1)
	seen := map[string]bool{}
	var out []string
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		src := strings.TrimSpace(m[1])
		if src == "" || strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") || strings.HasPrefix(src, "data:") {
			continue
		}
		resolved := resolveAssetPath(src, baseDir)
		if !seen[resolved] {
			seen[resolved] = true
			out = append(out, resolved)
		}
	}
	return out
}

func extractHTMLTitle(raw string) string {
	reTitle := regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	if m := reTitle.FindStringSubmatch(raw); len(m) > 1 {
		return strings.TrimSpace(html.UnescapeString(m[1]))
	}
	reH1 := regexp.MustCompile(`(?is)<h1[^>]*>(.*?)</h1>`)
	if m := reH1.FindStringSubmatch(raw); len(m) > 1 {
		return strings.TrimSpace(html.UnescapeString(reHTMLTag.ReplaceAllString(m[1], "")))
	}
	return ""
}

func stripHTMLText(raw string) string {
	txt := reHTMLTag.ReplaceAllString(raw, " ")
	txt = html.UnescapeString(txt)
	return strings.Join(strings.Fields(txt), " ")
}

// RenderMobilePreviewHTML wraps rendered WeChat body HTML in a 390px mobile shell
// simulating WeChat's .rich_media_content (including default text-align: justify)
// so formatting issues can be caught locally before pushing to Drafts.
func RenderMobilePreviewHTML(title, bodyHTML string) string {
	return fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8"/>
<meta name="viewport" content="width=device-width,initial-scale=1"/>
<title>%s</title>
<style>
  body { margin: 0; padding: 24px 0; background: #f1f5f9; font-family: -apple-system, BlinkMacSystemFont, "PingFang SC", "Helvetica Neue", sans-serif; }
  .phone { width: 390px; margin: 0 auto; background: #fff; border-radius: 16px; box-shadow: 0 8px 30px rgba(15,23,42,0.12); overflow: hidden; }
  .rich_media_area { padding: 20px; }
  .rich_media_title { font-size: 22px; font-weight: 600; line-height: 1.4; margin: 0 0 18px 0; color: #111827; }
  .rich_media_content { text-align: justify; word-wrap: break-word; overflow-wrap: break-word; }
</style>
</head>
<body>
  <div class="phone">
    <div class="rich_media_area">
      <h1 class="rich_media_title">%s</h1>
      <div class="rich_media_content">%s</div>
    </div>
  </div>
</body>
</html>`, html.EscapeString(title), html.EscapeString(title), bodyHTML)
}

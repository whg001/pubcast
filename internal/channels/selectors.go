package channels

const (
	LoginURL        = "https://channels.weixin.qq.com/login.html"
	HomeURL         = "https://channels.weixin.qq.com/platform"
	PublishVideoURL = "https://channels.weixin.qq.com/platform/post/create"
	PostListURL     = "https://channels.weixin.qq.com/platform/post/list"
)

// Locator describes a Shadow-DOM-aware element lookup candidate.
// WeChat Channels Creator Studio renders its forms inside <wujie-app> open ShadowRoots,
// so selectors are evaluated recursively across document and all nested shadowRoots.
type Locator struct {
	CSS       string
	TextTag   string // optional tag filter when matching by TextRegex (e.g. "button", "span", "div", "*")
	TextRegex string // JS RegExp pattern matched against trimmed textContent / innerText
	Visible   bool   // when true, require non-zero bounding box / not display:none
}

// Selectors centralizes all WeChat Channels (视频号助手) DOM locators.
var Selectors = struct {
	AccountName       []Locator
	FileInput         []Locator
	UploadDoneMarker  []Locator
	UploadProgress    []Locator
	DescEditor        []Locator
	TopicDropdownItem []Locator
	ShortTitleInput   []Locator
	CoverEditBtn      []Locator
	CoverUploadTab    []Locator
	CoverFileInput    []Locator
	CoverConfirmBtn   []Locator
	OriginalCheckbox  []Locator
	OriginalAgreeChk  []Locator
	OriginalConfirm   []Locator
	CollectionTrigger []Locator
	POITrigger        []Locator
	POIInput          []Locator
	POIFirstOption    []Locator
	LinkInput         []Locator
	ScheduleRadio     []Locator
	ScheduleInput     []Locator
	SubmitPublish     []Locator
	SubmitDraft       []Locator
	PublishSuccess    []Locator
	PostItem          []Locator
}{
	AccountName: []Locator{
		{CSS: ".finder-nickname"},
		{CSS: ".account-info .name"},
		{CSS: "[class*='nickname']"},
	},
	FileInput: []Locator{
		{CSS: "input[type='file'][accept*='video']"},
		{CSS: ".upload-wrap input[type='file']"},
		{CSS: "input[type='file']"},
	},
	UploadDoneMarker: []Locator{
		{TextTag: "span", TextRegex: "^删除$|^更换视频$|^重新上传$", Visible: true},
		{TextTag: "div", TextRegex: "^删除$|^更换视频$|^重新上传$", Visible: true},
		{TextTag: "button", TextRegex: "^删除$|^更换视频$|^重新上传$", Visible: true},
		{CSS: "video[src]"},
	},
	UploadProgress: []Locator{
		{CSS: ".ant-progress-text"},
		{CSS: "[class*='upload-progress']"},
		{TextTag: "div", TextRegex: "上传中|转码中|正在上传", Visible: true},
	},
	DescEditor: []Locator{
		{CSS: ".input-editor[contenteditable]"},
		{CSS: "[data-placeholder*='添加描述']"},
		{CSS: "textarea[placeholder*='添加描述']"},
		{CSS: "textarea[placeholder*='描述']"},
		{CSS: "[contenteditable='true']"},
		{CSS: "[contenteditable='plaintext-only']"},
		{CSS: "[contenteditable]"},
	},
	TopicDropdownItem: []Locator{
		{CSS: ".topic-item"},
		{CSS: "[class*='topic'] [class*='item']"},
		{CSS: "[class*='mention'] [class*='item']"},
	},
	ShortTitleInput: []Locator{
		{CSS: "input[placeholder*='填写短标题']"},
		{CSS: "input[placeholder*='概括视频主要内容']"},
		{CSS: "input[placeholder*='短标题']"},
		{CSS: ".short-title-wrap input"},
	},
	CoverEditBtn: []Locator{
		{TextTag: "div", TextRegex: "^更换封面$|^编辑封面$|^修改封面$|^设置封面$|^编辑$", Visible: true},
		{TextTag: "span", TextRegex: "^更换封面$|^编辑封面$|^修改封面$|^设置封面$|^编辑$", Visible: true},
		{TextTag: "button", TextRegex: "更换封面|编辑封面|修改封面|设置封面", Visible: true},
	},
	CoverUploadTab: []Locator{
		{TextTag: "div", TextRegex: "^上传封面$|^本地上传$|^自定义封面$", Visible: true},
		{TextTag: "span", TextRegex: "^上传封面$|^本地上传$|^自定义封面$", Visible: true},
	},
	CoverFileInput: []Locator{
		{CSS: ".cover-set-dialog input[type='file']"},
		{CSS: ".weui-desktop-dialog input[type='file'][accept*='image']"},
		{CSS: "input[type='file'][accept*='image']"},
	},
	CoverConfirmBtn: []Locator{
		{CSS: ".cover-set-dialog button.weui-desktop-btn_primary"},
		{TextTag: "button", TextRegex: "^确认$|^确定$|^完成$|^保存$", Visible: true},
	},
	OriginalCheckbox: []Locator{
		{CSS: ".declare-original-checkbox input[type='checkbox']"},
		{TextTag: "label", TextRegex: "声明原创", Visible: true},
		{TextTag: "span", TextRegex: "^声明原创$", Visible: true},
	},
	OriginalAgreeChk: []Locator{
		{CSS: ".original-proto-wrapper input[type='checkbox']"},
		{TextTag: "label", TextRegex: "我已阅读并同意", Visible: true},
	},
	OriginalConfirm: []Locator{
		{CSS: ".weui-desktop-dialog button.weui-desktop-btn_primary"},
		{TextTag: "button", TextRegex: "^声明原创$|^确定$", Visible: true},
	},
	CollectionTrigger: []Locator{
		{CSS: ".post-album-display-wrap"},
		{TextTag: "div", TextRegex: "添加到合集|选择合集", Visible: true},
		{TextTag: "span", TextRegex: "添加到合集|选择合集", Visible: true},
	},
	POITrigger: []Locator{
		{CSS: ".position-display-wrap"},
		{TextTag: "div", TextRegex: "^位置$|不显示位置|添加位置", Visible: true},
		{TextTag: "span", TextRegex: "^位置$|不显示位置|添加位置", Visible: true},
	},
	POIInput: []Locator{
		{CSS: "input[placeholder*='搜索附近位置']"},
		{CSS: "input[placeholder*='搜索位置']"},
	},
	POIFirstOption: []Locator{
		{CSS: ".position-list .position-item"},
		{CSS: "[class*='location'] [class*='item']"},
	},
	LinkInput: []Locator{
		{CSS: "input[placeholder*='公众号文章链接']"},
		{CSS: "input[placeholder*='扩展链接']"},
	},
	ScheduleRadio: []Locator{
		{TextTag: "label", TextRegex: "^定时$", Visible: true},
		{TextTag: "span", TextRegex: "^定时$", Visible: true},
	},
	ScheduleInput: []Locator{
		{CSS: "input[placeholder*='请选择发表时间']"},
		{CSS: "input[placeholder*='请选择时间']"},
		{CSS: ".weui-desktop-picker__date-time input"},
	},
	SubmitPublish: []Locator{
		{TextTag: "button", TextRegex: "^发表$", Visible: true},
		{TextTag: "button", TextRegex: "^定时发表$", Visible: true},
		{TextTag: "button", TextRegex: "^发布$", Visible: true},
	},
	SubmitDraft: []Locator{
		{TextTag: "button", TextRegex: "^保存草稿$", Visible: true},
		{TextTag: "button", TextRegex: "^存草稿$", Visible: true},
	},
	PublishSuccess: []Locator{
		{TextTag: "div", TextRegex: "发表成功|发布成功|保存成功|已保存至草稿|草稿保存成功|已保存|草稿已保存"},
		{TextTag: "span", TextRegex: "发表成功|发布成功|保存成功|已保存至草稿|草稿保存成功|已保存|草稿已保存"},
		{TextTag: "p", TextRegex: "发表成功|发布成功|保存成功|已保存至草稿|草稿保存成功|已保存|草稿已保存"},
	},
	PostItem: []Locator{
		{CSS: ".post-feed-item"},
		{CSS: "[class*='post-list'] [class*='item']"},
	},
}

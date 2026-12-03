package douyin

import "pubcast/internal/browser"

const (
	LoginURL         = "https://creator.douyin.com/"
	HomeURL          = "https://creator.douyin.com/creator-micro/home"
	PublishVideoURL  = "https://creator.douyin.com/creator-micro/content/upload"
	PublishImagesURL = "https://creator.douyin.com/creator-micro/content/upload?default-tab=3"
)

// Selectors centralizes all Douyin creator studio DOM locators for easy community maintenance.
var Selectors = struct {
	TabVideo          []browser.Selector
	TabImages         []browser.Selector
	FileInput         []browser.Selector
	TitleInput        []browser.Selector
	ContentEditor     []browser.Selector
	TopicDropdown     []browser.Selector
	CoverEditBtn      []browser.Selector
	CoverUploadTab    []browser.Selector
	CoverFileInput    []browser.Selector
	CoverConfirmBtn   []browser.Selector
	POITrigger        []browser.Selector
	POIInput          []browser.Selector
	POIFirstOption    []browser.Selector
	CollectionTrigger []browser.Selector
	AIGeneratedOpt    []browser.Selector
	VisibilityPublic  []browser.Selector
	VisibilitySelf    []browser.Selector
	VisibilityFriends []browser.Selector
	ScheduleToggle    []browser.Selector
	ScheduleInput     []browser.Selector
	SubmitPublish     []browser.Selector
	SubmitDraft       []browser.Selector
	PublishSuccess    []browser.Selector
	AccountName       []browser.Selector
}{
	TabVideo: []browser.Selector{
		{TextTag: "span", TextRegex: "^发布视频$"},
		{TextTag: "div", TextRegex: "^发布视频$"},
	},
	TabImages: []browser.Selector{
		{TextTag: "span", TextRegex: "^发布图文$"},
		{TextTag: "div", TextRegex: "^发布图文$"},
	},
	FileInput: []browser.Selector{
		{CSS: "input[type='file'][accept*='video']"},
		{CSS: "input[type='file'][accept*='image']"},
		{CSS: "input[type='file']"},
	},
	TitleInput: []browser.Selector{
		{CSS: "input[placeholder*='填写作品标题']"},
		{CSS: "input[placeholder*='好的标题可以获得更多浏览']"},
		{CSS: "input[placeholder*='标题']"},
	},
	ContentEditor: []browser.Selector{
		{CSS: ".zone-container[contenteditable='true']"},
		{CSS: ".notranslate[contenteditable='true']"},
		{CSS: "[contenteditable='true']"},
	},
	TopicDropdown: []browser.Selector{
		{CSS: "[class*='mention'] [class*='item']"},
		{CSS: ".semi-popover-content [class*='item']"},
	},
	CoverEditBtn: []browser.Selector{
		{TextTag: "div", TextRegex: "选择封面|修改封面|设置封面"},
		{TextTag: "span", TextRegex: "选择封面|修改封面|设置封面"},
	},
	CoverUploadTab: []browser.Selector{
		{TextTag: "div", TextRegex: "^上传封面$|^上传图片$"},
		{TextTag: "span", TextRegex: "^上传封面$|^上传图片$"},
	},
	CoverFileInput: []browser.Selector{
		{CSS: ".semi-upload[class*='upload-'] input.semi-upload-hidden-input"},
		{XPath: "//div[contains(text(),'上传封面')]/ancestor::div[1]/following-sibling::div//input[@type='file'][1]"},
		{CSS: ".semi-modal input[type='file'][accept*='image']"},
	},
	CoverConfirmBtn: []browser.Selector{
		{TextTag: "button", TextRegex: "^保存$|^完成$|^确定$"},
		{TextTag: "div", TextRegex: "^保存$|^完成$|^确定$"},
	},
	POITrigger: []browser.Selector{
		{CSS: "input[placeholder*='地理位置']"},
		{TextTag: "span", TextRegex: "添加位置|地理位置"},
	},
	POIInput: []browser.Selector{
		{CSS: "input[placeholder*='搜索地理位置']"},
		{CSS: "input[placeholder*='地理位置']"},
	},
	POIFirstOption: []browser.Selector{
		{CSS: ".semi-select-option"},
		{CSS: "[class*='poi'] [class*='item']"},
	},
	CollectionTrigger: []browser.Selector{
		{TextTag: "span", TextRegex: "选择合集|添加到合集"},
		{CSS: "input[placeholder*='合集']"},
	},
	AIGeneratedOpt: []browser.Selector{
		{TextTag: "span", TextRegex: "AI生成|内容由AI生成"},
		{TextTag: "label", TextRegex: "AI生成|内容由AI生成"},
	},
	VisibilityPublic: []browser.Selector{
		{TextTag: "span", TextRegex: "^公开$"},
	},
	VisibilitySelf: []browser.Selector{
		{TextTag: "span", TextRegex: "^私密$|^仅自己可见$"},
	},
	VisibilityFriends: []browser.Selector{
		{TextTag: "span", TextRegex: "^好友可见$|^互关朋友可见$"},
	},
	ScheduleToggle: []browser.Selector{
		{TextTag: "label", TextRegex: "定时发布"},
		{TextTag: "span", TextRegex: "^定时发布$"},
	},
	ScheduleInput: []browser.Selector{
		{CSS: "input[placeholder*='日期和时间']"},
		{CSS: "input[placeholder*='发布时间']"},
		{CSS: ".semi-datepicker input"},
	},
	SubmitPublish: []browser.Selector{
		{TextTag: "button", TextRegex: "^发布$|^定时发布$"},
	},
	SubmitDraft: []browser.Selector{
		{TextTag: "button", TextRegex: "暂存离开|存草稿"},
		{TextTag: "span", TextRegex: "暂存离开|存草稿"},
	},
	PublishSuccess: []browser.Selector{
		{TextTag: "div", TextRegex: "发布成功|已暂存|存草稿成功|作品管理"},
		{TextTag: "span", TextRegex: "发布成功|已暂存|存草稿成功"},
	},
	AccountName: []browser.Selector{
		{CSS: "[class*='name-']"},
		{CSS: ".header-right-name"},
	},
}

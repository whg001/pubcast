package xiaohongshu

import "pubcast/internal/browser"

const (
	LoginURL   = "https://creator.xiaohongshu.com/login"
	HomeURL    = "https://creator.xiaohongshu.com/creator/home"
	PublishURL = "https://creator.xiaohongshu.com/publish/publish"
)

// Selectors centralizes all Xiaohongshu creator studio DOM locators.
// Keeping selectors decoupled makes community PR fixes trivial when the platform updates its UI.
var Selectors = struct {
	TabVideo         []browser.Selector
	TabImages        []browser.Selector
	FileInput        []browser.Selector
	UploadDone       []browser.Selector
	TitleInput       []browser.Selector
	ContentEditor    []browser.Selector
	TopicDropdown    []browser.Selector
	CoverEditBtn     []browser.Selector
	CoverUploadTab   []browser.Selector
	CoverFileInput   []browser.Selector
	CoverConfirmBtn  []browser.Selector
	POITrigger       []browser.Selector
	POIInput         []browser.Selector
	POIFirstOption   []browser.Selector
	AIGeneratedOpt   []browser.Selector
	OriginalOpt      []browser.Selector
	VisibilityPublic []browser.Selector
	VisibilitySelf   []browser.Selector
	ScheduleToggle   []browser.Selector
	ScheduleInput    []browser.Selector
	SubmitPublish    []browser.Selector
	SubmitDraft      []browser.Selector
	PublishSuccess   []browser.Selector
	AccountName      []browser.Selector
}{
	TabVideo: []browser.Selector{
		{TextTag: "span", TextRegex: "^上传视频$"},
		{TextTag: "div", TextRegex: "^上传视频$"},
	},
	TabImages: []browser.Selector{
		{TextTag: "span", TextRegex: "^上传图文$"},
		{TextTag: "div", TextRegex: "^上传图文$"},
	},
	FileInput: []browser.Selector{
		{CSS: "input.upload-input[type='file']"},
		{CSS: "input[type='file']"},
	},
	UploadDone: []browser.Selector{
		{TextTag: "div", TextRegex: "重新上传"},
		{TextTag: "span", TextRegex: "重新上传"},
	},
	TitleInput: []browser.Selector{
		{CSS: "input[placeholder*='填写标题']"},
		{CSS: "input[placeholder*='标题']"},
		{CSS: ".titleInput input"},
	},
	ContentEditor: []browser.Selector{
		{CSS: "#quillEditor .ql-editor"},
		{CSS: ".ql-editor[contenteditable='true']"},
		{CSS: "[contenteditable='true'][role='textbox']"},
		{CSS: "[contenteditable='true']"},
	},
	TopicDropdown: []browser.Selector{
		{CSS: "#creator-editor-topic-container .item"},
		{CSS: ".topic-list .topic-item"},
		{CSS: "[class*='topic'] [class*='item']"},
	},
	CoverEditBtn: []browser.Selector{
		{CSS: ".cover-edit-entry"},
		{TextTag: "span", TextRegex: "编辑封面"},
		{TextTag: "div", TextRegex: "编辑封面|修改封面|更换封面"},
	},
	CoverUploadTab: []browser.Selector{
		{TextTag: "div", TextRegex: "上传封面|上传图片|本地上传"},
		{TextTag: "span", TextRegex: "上传封面|上传图片|本地上传"},
	},
	CoverFileInput: []browser.Selector{
		{CSS: ".cover-upload input[type='file']"},
		{CSS: "input[type='file'][accept*='image']"},
		{CSS: "input[type='file'][accept*='png']"},
		{CSS: "input[type='file'][accept*='jpg']"},
	},
	CoverConfirmBtn: []browser.Selector{
		{TextTag: "button", TextRegex: "^确定$|^完成$"},
	},
	POITrigger: []browser.Selector{
		{TextTag: "span", TextRegex: "添加地点"},
		{CSS: "input[placeholder*='地点']"},
	},
	POIInput: []browser.Selector{
		{CSS: "input[placeholder*='搜索地点']"},
		{CSS: "input[placeholder*='地点']"},
	},
	POIFirstOption: []browser.Selector{
		{CSS: ".poi-list .poi-item"},
		{CSS: "[class*='poi'] [class*='item']"},
	},
	AIGeneratedOpt: []browser.Selector{
		{TextTag: "span", TextRegex: "AI合成|AI生成"},
		{TextTag: "label", TextRegex: "AI合成|AI生成"},
	},
	OriginalOpt: []browser.Selector{
		{TextTag: "span", TextRegex: "原创声明"},
		{TextTag: "label", TextRegex: "原创声明"},
	},
	VisibilityPublic: []browser.Selector{
		{TextTag: "span", TextRegex: "^公开可见$"},
	},
	VisibilitySelf: []browser.Selector{
		{TextTag: "span", TextRegex: "^仅自己可见$"},
	},
	ScheduleToggle: []browser.Selector{
		{TextTag: "span", TextRegex: "^定时发布$"},
		{TextTag: "label", TextRegex: "^定时发布$"},
	},
	ScheduleInput: []browser.Selector{
		{CSS: "input[placeholder*='选择日期和时间']"},
		{CSS: "input[placeholder*='定时']"},
		{CSS: ".date-picker input"},
	},
	SubmitPublish: []browser.Selector{
		{CSS: "button.publishBtn"},
		{TextTag: "button", TextRegex: "^发布$|^定时发布$"},
	},
	SubmitDraft: []browser.Selector{
		{TextTag: "button", TextRegex: "暂存离开|存草稿"},
		{TextTag: "span", TextRegex: "暂存离开|存草稿"},
	},
	PublishSuccess: []browser.Selector{
		{TextTag: "div", TextRegex: "发布成功|已暂存|定时发布成功"},
		{TextTag: "span", TextRegex: "发布成功|已暂存|定时发布成功"},
	},
	AccountName: []browser.Selector{
		{CSS: ".account-name"},
		{CSS: ".user-name"},
		{CSS: "[class*='userName']"},
	},
}

package wechat

import "pubcast/internal/browser"

const (
	LoginURL          = "https://mp.weixin.qq.com/"
	HomeURL           = "https://mp.weixin.qq.com/"
	NewArticleURLFmt   = "https://mp.weixin.qq.com/cgi-bin/appmsg?t=media/appmsg_edit_v2&action=edit&isNew=1&type=77&createType=0&token=%s&lang=zh_CN"
	NewImagePostURLFmt = "https://mp.weixin.qq.com/cgi-bin/appmsg?t=media/appmsg_edit_v2&action=edit&isNew=1&type=77&createType=8&token=%s&lang=zh_CN"
	PublishListURLFmt  = "https://mp.weixin.qq.com/cgi-bin/appmsgpublish?sub=list&begin=0&count=10&token=%s&lang=zh_CN"
)

// Selectors centralizes all WeChat Official Account (mp.weixin.qq.com) DOM locators.
var Selectors = struct {
	AccountName           []browser.Selector
	TitleInput            []browser.Selector
	AuthorInput           []browser.Selector
	DigestInput           []browser.Selector
	ContentEditor         []browser.Selector
	ImagePostFileInput    []browser.Selector
	ImagePostDescInput    []browser.Selector
	ContentLinkTrigger    []browser.Selector
	ContentLinkMenuItem   []browser.Selector
	CoverTrigger          []browser.Selector
	CoverUploadTab        []browser.Selector
	CoverFileInput        []browser.Selector
	CoverNextBtn          []browser.Selector
	CoverConfirmBtn       []browser.Selector
	OriginalToggle        []browser.Selector
	OriginalConfirmBtn    []browser.Selector
	SourceCheckbox        []browser.Selector
	SourceInput           []browser.Selector
	SourceConfirmBtn      []browser.Selector
	CollectionTrigger     []browser.Selector
	AIGeneratedOpt        []browser.Selector
	SubmitDraft           []browser.Selector
	OpenPublishBtn        []browser.Selector
	MassSendToggle        []browser.Selector
	ScheduleToggle        []browser.Selector
	ScheduleDateInput     []browser.Selector
	ScheduleTimeInput     []browser.Selector
	ScheduleDateTimeInput []browser.Selector
	ConfirmPublishBtn     []browser.Selector
	QRVerifyDialog        []browser.Selector
	DraftSavedToast       []browser.Selector
	PublishSuccess        []browser.Selector
}{
	AccountName: []browser.Selector{
		{CSS: ".weui-desktop-account__nickname"},
		{CSS: ".account_setting_item .meta_content"},
		{CSS: "[class*='nickname']"},
	},
	TitleInput: []browser.Selector{
		{CSS: ".title-editor__input .ProseMirror[contenteditable='true']"},
		{CSS: ".title-editor-overlay [contenteditable='true']"},
		{CSS: "#title"},
		{CSS: "textarea#title"},
		{CSS: "input[placeholder*='请在这里输入标题']"},
		{CSS: "textarea[placeholder*='请在这里输入标题']"},
	},
	AuthorInput: []browser.Selector{
		{CSS: "#author"},
		{CSS: "input[placeholder*='请输入作者']"},
	},
	DigestInput: []browser.Selector{
		{CSS: "#js_description"},
		{CSS: "textarea[placeholder*='选填']"},
		{CSS: "textarea[name='digest']"},
	},
	ContentEditor: []browser.Selector{
		{CSS: ".rich_media_content .ProseMirror[contenteditable='true']"},
		{CSS: ".mock-iframe-body .ProseMirror[contenteditable='true']"},
		{CSS: ".ProseMirror[contenteditable='true']"},
		{CSS: "#edui1_contentplaceholder"},
		{CSS: "[contenteditable='true'].ProseMirror"},
		{CSS: "[contenteditable='true']"},
	},
	ImagePostFileInput: []browser.Selector{
		{CSS: ".pop-opr__group-select-image input[type='file']"},
		{CSS: ".js_upload_btn_container input[type='file']"},
		{CSS: ".weui-desktop-upload input[type='file']"},
		{CSS: "input[type='file'][accept*='image/bmp']"},
		{CSS: "input[type='file'][multiple]"},
		{CSS: "input[type='file']"},
	},
	ImagePostDescInput: []browser.Selector{
		{CSS: "#guide_words_main .share-text__input .ProseMirror[contenteditable='true']"},
		{CSS: ".share-text__input .ProseMirror[contenteditable='true']"},
		{CSS: "#guide_words_main .ProseMirror[contenteditable='true']"},
		{CSS: "textarea[placeholder*='填写描述信息']"},
	},
	ContentLinkTrigger: []browser.Selector{
		{CSS: "#js_btm-card-link_wording"},
		{CSS: "#js_btm-card-link_switch"},
		{CSS: "#js_card_link_setting_area"},
		{TextTag: "div", TextRegex: "添加内容链接"},
	},
	ContentLinkMenuItem: []browser.Selector{
		{CSS: ".btm-card-link_item", TextTag: "div", TextRegex: "^内容链接$"},
		{TextTag: "div", TextRegex: "^内容链接$"},
		{TextTag: "li", TextRegex: "^内容链接$"},
	},
	CoverTrigger: []browser.Selector{
		{CSS: "#js_cover_area a.js_imagedialog"},
		{CSS: "#js_cover_area .js_cover_btn_area"},
		{CSS: "#js_cover_area"},
		{CSS: ".select-cover__btn"},
		{TextTag: "a", TextRegex: "从图片库选择|本地上传|选择封面"},
	},
	CoverUploadTab: []browser.Selector{
		{TextTag: "span", TextRegex: "^本地上传$|^上传图片$|^上传文件$"},
		{TextTag: "a", TextRegex: "^本地上传$|^上传图片$|^上传文件$"},
		{TextTag: "button", TextRegex: "^本地上传$|^上传图片$|^上传文件$"},
	},
	CoverFileInput: []browser.Selector{
		{CSS: ".weui-desktop-dialog input[type='file']"},
		{CSS: "#js_cover_area input[type='file']"},
	},
	CoverNextBtn: []browser.Selector{
		{TextTag: "button", TextRegex: "^下一步$"},
	},
	CoverConfirmBtn: []browser.Selector{
		{TextTag: "button", TextRegex: "^完成$|^确定$|^确认$"},
	},
	OriginalToggle: []browser.Selector{
		{CSS: "#js_original"},
		{TextTag: "span", TextRegex: "^原创$|未声明原创"},
		{TextTag: "label", TextRegex: "原创声明"},
	},
	OriginalConfirmBtn: []browser.Selector{
		{TextTag: "button", TextRegex: "^确定$|^确认声明$|^下一步$"},
	},
	SourceCheckbox: []browser.Selector{
		{TextTag: "label", TextRegex: "原文链接|阅读原文"},
		{TextTag: "span", TextRegex: "原文链接|阅读原文"},
	},
	SourceInput: []browser.Selector{
		{CSS: "input[placeholder*='原文链接']"},
		{CSS: "input[placeholder*='http']"},
	},
	SourceConfirmBtn: []browser.Selector{
		{TextTag: "button", TextRegex: "^确定$|^保存$"},
	},
	CollectionTrigger: []browser.Selector{
		{TextTag: "span", TextRegex: "添加合集|合集"},
		{TextTag: "div", TextRegex: "添加合集"},
	},
	AIGeneratedOpt: []browser.Selector{
		{TextTag: "label", TextRegex: "AI生成|内容由AI生成"},
		{TextTag: "span", TextRegex: "AI生成|内容由AI生成"},
	},
	SubmitDraft: []browser.Selector{
		{CSS: "#js_submit button"},
		{CSS: "#js_submit"},
		{TextTag: "button", TextRegex: "保存为草稿"},
	},
	OpenPublishBtn: []browser.Selector{
		{CSS: "#js_send button"},
		{CSS: "#js_send"},
		{TextTag: "button", TextRegex: "^发表$"},
	},
	MassSendToggle: []browser.Selector{
		{CSS: "[class*='mass'] input[type='checkbox']"},
		{TextTag: "label", TextRegex: "群发通知"},
		{TextTag: "span", TextRegex: "群发通知"},
	},
	ScheduleToggle: []browser.Selector{
		{TextTag: "label", TextRegex: "定时发表"},
		{TextTag: "span", TextRegex: "定时发表"},
		{TextTag: "button", TextRegex: "定时发表"},
	},
	ScheduleDateInput: []browser.Selector{
		{CSS: "input[placeholder*='选择日期']"},
		{CSS: "input[placeholder*='日期']"},
		{CSS: ".weui-desktop-picker__date input"},
	},
	ScheduleTimeInput: []browser.Selector{
		{CSS: "input[placeholder*='选择时间']"},
		{CSS: "input[placeholder*='时间']"},
		{CSS: ".weui-desktop-picker__time input"},
	},
	ScheduleDateTimeInput: []browser.Selector{
		{CSS: "input[placeholder*='日期和时间']"},
		{CSS: "input[placeholder*='定时发表时间']"},
		{CSS: "input[name='schedule_time']"},
	},
	ConfirmPublishBtn: []browser.Selector{
		{CSS: ".weui-desktop-dialog button.weui-desktop-btn_primary"},
		{TextTag: "button", TextRegex: "^发表$|^继续群发$|^定时发表$|^确认发表$"},
	},
	QRVerifyDialog: []browser.Selector{
		{CSS: ".weui-desktop-dialog img[src*='qrcode']"},
		{CSS: "[class*='qrcode']"},
		{TextTag: "div", TextRegex: "微信扫码|扫码确认|手机微信扫描"},
	},
	DraftSavedToast: []browser.Selector{
		{TextTag: "div", TextRegex: "已保存|保存成功"},
		{TextTag: "span", TextRegex: "已保存|保存成功"},
		{TextTag: "p", TextRegex: "已保存|保存成功"},
	},
	PublishSuccess: []browser.Selector{
		{TextTag: "div", TextRegex: "发表成功|群发成功|已群发|定时发表成功|已设置定时发表|已进入发表流程"},
		{TextTag: "span", TextRegex: "发表成功|群发成功|已群发|定时发表成功|已设置定时发表|已进入发表流程"},
		{TextTag: "p", TextRegex: "发表成功|群发成功|已群发|定时发表成功|已设置定时发表|已进入发表流程"},
	},
}

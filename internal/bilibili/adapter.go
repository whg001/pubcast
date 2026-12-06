package bilibili

import (
	"context"
	"fmt"
	"os"
	"strings"

	"pubcast/internal/platform"
)

func init() {
	platform.Register(&Adapter{})
}

type Adapter struct{}

func (a *Adapter) Name() string {
	return platform.Bilibili
}

func (a *Adapter) Login(_ context.Context, acc platform.Account) error {
	if acc.CookiePath == "" {
		return fmt.Errorf("未指定 B 站账号文件路径")
	}
	return Login(acc.CookiePath)
}

func (a *Adapter) CheckAuth(_ context.Context, acc platform.Account) (*platform.AuthStatus, error) {
	status := &platform.AuthStatus{
		Platform: platform.Bilibili,
		Account:  acc.Name,
	}
	if _, err := os.Stat(acc.CookiePath); err != nil {
		status.Detail = "账号文件不存在，请先运行 pubcast login --platform bilibili"
		return status, nil
	}
	client, err := Open(acc.CookiePath, acc.Threads)
	if err != nil {
		status.Detail = err.Error()
		return status, nil
	}
	status.LoggedIn = true
	status.AccountName = client.Uname
	return status, nil
}

func (a *Adapter) Validate(draft platform.Draft) error {
	if draft.MediaType == platform.MediaImages {
		return fmt.Errorf("B 站适配器暂不支持纯图文投稿，请使用视频文件")
	}
	if draft.VideoPath == "" {
		return fmt.Errorf("B 站投稿必须提供视频文件")
	}
	if _, err := os.Stat(draft.VideoPath); err != nil {
		return fmt.Errorf("视频文件不存在: %w", err)
	}
	if draft.Copyright == 2 && strings.TrimSpace(draft.Source) == "" {
		return fmt.Errorf("B 站转载稿件必须填写 source")
	}
	if len([]rune(draft.Title)) > 80 {
		return fmt.Errorf("B 站稿件标题不能超过 80 字 (当前 %d 字)", len([]rune(draft.Title)))
	}
	if draft.Mode == platform.ModeDraft {
		return fmt.Errorf("B 站 API 投稿暂不支持草稿箱模式，请使用 publish 或 schedule")
	}
	return nil
}

func (a *Adapter) Publish(_ context.Context, acc platform.Account, draft platform.Draft) (*platform.PublishResult, error) {
	if err := a.Validate(draft); err != nil {
		return nil, err
	}
	if _, err := os.Stat(acc.CookiePath); err != nil {
		return nil, fmt.Errorf("账号文件不存在，请先运行 pubcast login --platform bilibili")
	}
	client, err := Open(acc.CookiePath, acc.Threads)
	if err != nil {
		return nil, err
	}
	var dtime int64
	if draft.ScheduleTime != nil {
		dtime = draft.ScheduleTime.Unix()
	}
	tag := strings.Join(draft.Tags, ",")
	if tag == "" {
		tag = "影视剪辑"
	}
	tid := draft.Tid
	if tid == 0 {
		tid = 183
	}
	copyright := draft.Copyright
	if copyright == 0 {
		copyright = 1
	}

	res, err := client.Submit(SubmitInput{
		VideoPath:       draft.VideoPath,
		CoverPath:       draft.CoverPath,
		Title:           draft.Title,
		Desc:            draft.Desc,
		Tag:             tag,
		Tid:             tid,
		Copyright:       copyright,
		Source:          draft.Source,
		NoDisturbance:   draft.NoDisturbance,
		DTime:           dtime,
		CollectionID:    draft.CollectionID,
		CollectionTitle: draft.CollectionTitle,
		SubmitAPI:       draft.SubmitAPI,
	})
	out := &platform.PublishResult{
		Platform: platform.Bilibili,
		Account:  client.Uname,
		Mode:     draft.Mode,
	}
	if res != nil {
		out.Aid = res.Aid
		out.Bvid = res.Bvid
		out.ID = res.Bvid
		if res.Bvid != "" {
			out.URL = "https://www.bilibili.com/video/" + res.Bvid
		}
	}
	if err != nil {
		if res != nil && res.Bvid != "" {
			out.CollectionError = err.Error()
			return out, nil
		}
		return out, err
	}
	return out, nil
}

func (a *Adapter) ListCollections(_ context.Context, acc platform.Account) ([]platform.Collection, error) {
	client, err := Open(acc.CookiePath, acc.Threads)
	if err != nil {
		return nil, err
	}
	items, err := client.ListCollections()
	if err != nil {
		return nil, err
	}
	out := make([]platform.Collection, 0, len(items))
	for _, it := range items {
		out = append(out, platform.Collection{ID: it.ID, Title: it.Title})
	}
	return out, nil
}

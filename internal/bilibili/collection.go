package bilibili

import (
	"fmt"
	"strconv"
	"time"

	"github.com/tidwall/gjson"
)

func (c *Client) ListCollections() ([]struct {
	ID    int64
	Title string
}, error) {
	var out []struct {
		ID    int64
		Title string
	}
	for page := 1; page <= 20; page++ {
		resp, err := c.http.R().SetQueryParams(map[string]string{
			"pn":    strconv.Itoa(page),
			"ps":    "30",
			"order": "mtime",
			"sort":  "desc",
			"draft": "1",
		}).Get("https://member.bilibili.com/x2/creative/web/seasons")
		if err != nil {
			return nil, err
		}
		parsed := gjson.ParseBytes(resp.Bytes())
		if parsed.Get("code").Int() != 0 {
			return nil, fmt.Errorf("查询合集失败: %s", parsed.Get("message").String())
		}
		seasons := parsed.Get("data.seasons")
		if !seasons.Exists() || len(seasons.Array()) == 0 {
			break
		}
		countBefore := len(out)
		seasons.ForEach(func(_, season gjson.Result) bool {
			title := season.Get("season.title").String()
			season.Get("sections.sections").ForEach(func(_, section gjson.Result) bool {
				id := section.Get("id").Int()
				if id == 0 {
					return true
				}
				if title == "" {
					title = section.Get("title").String()
				}
				out = append(out, struct {
					ID    int64
					Title string
				}{ID: id, Title: title})
				return true
			})
			return true
		})
		if len(out) == countBefore {
			break
		}
	}
	return out, nil
}

func (c *Client) AddToCollection(sectionID, aid, cid int64, title string) error {
	if sectionID == 0 {
		return nil
	}
	type episode struct {
		Title string `json:"title"`
		Cid   int64  `json:"cid"`
		Aid   int    `json:"aid"`
	}
	type body struct {
		SectionID int       `json:"sectionId"`
		Episodes  []episode `json:"episodes"`
		Csrf      string    `json:"csrf"`
	}
	resp, err := c.http.R().SetQueryParams(map[string]string{
		"csrf": c.csrf,
		"t":    strconv.FormatInt(time.Now().UnixNano(), 10),
	}).SetBodyJsonMarshal(body{
		SectionID: int(sectionID),
		Episodes: []episode{{
			Title: title,
			Cid:   cid,
			Aid:   int(aid),
		}},
		Csrf: c.csrf,
	}).Post("https://member.bilibili.com/x2/creative/web/season/section/episodes/add")
	if err != nil {
		return err
	}
	parsed := gjson.ParseBytes(resp.Bytes())
	if parsed.Get("code").Int() != 0 {
		return fmt.Errorf("加入合集失败: %s", parsed.Get("message").String())
	}
	return nil
}

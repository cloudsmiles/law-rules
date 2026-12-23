package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

const rollURL = "https://www.bjd.com.cn/common/v2/news_scroll.shtml"
const account = "最高人民法院微信公众号"

var storyURL = regexp.MustCompile(`^https://news\.bjd\.com\.cn/20[0-9]{2}/[0-9]{2}/[0-9]{2}/[0-9]+\.shtml$`)

type story struct{ URL, Title string }
type report struct {
	Scanned int    `json:"scanned"`
	Matched int    `json:"matched"`
	Added   int    `json:"added"`
	Skipped int    `json:"skipped"`
	Failed  int    `json:"failed"`
	Message string `json:"message"`
}

func headlines(raw []byte) (int, []story, error) {
	doc, e := goquery.NewDocumentFromReader(bytes.NewReader(raw))
	if e != nil {
		return 0, nil, e
	}
	var matched []story
	seen := map[string]bool{}
	count := 0
	doc.Find("li .s-list--title a[href]").Each(func(_ int, link *goquery.Selection) {
		row := link.Closest("li")
		if row.Find(".s-list--source").Length() != 1 {
			return
		}
		count++
		if strings.TrimSpace(row.Find(".s-list--source").Text()) != account {
			return
		}
		u := link.AttrOr("href", "")
		if strings.HasPrefix(u, "//") {
			u = "https:" + u
		}
		if seen[u] {
			return
		}
		seen[u] = true
		matched = append(matched, story{u, strings.TrimSpace(link.Text())})
	})
	if count == 0 {
		return 0, nil, fmt.Errorf("未找到带来源的新闻列表")
	}
	return count, matched, nil
}

func resolve(r story, raw []byte) (item, error) {
	doc, e := goquery.NewDocumentFromReader(bytes.NewReader(raw))
	if e != nil {
		return item{}, e
	}
	byline := doc.Find(".article-meta .source a")
	src := byline.AttrOr("href", "")
	if byline.Length() != 1 || strings.TrimSpace(byline.Text()) != account || !bjdLink.MatchString(src) || strings.TrimSpace(doc.Find(".article-title").Text()) != r.Title {
		return item{}, fmt.Errorf("京报网标题、署名或转载链接未能核实")
	}
	return item{Title: r.Title, Source: src, automatic: true}, nil
}

// 仅请求公开新闻滚动列表和署名匹配的京报网条目。回源到北京日报客户端时再次核对标题及署名。
func checkRoll(save bool, delay time.Duration) (out report, err error) {
	raw, e := fetch(rollURL, "")
	if e != nil {
		return out, e
	}
	n, stories, e := headlines(raw)
	if e != nil {
		return out, e
	}
	out.Scanned = n
	out.Matched = len(stories)
	if len(stories) > 10 {
		return out, fmt.Errorf("单次匹配超过十篇，请核对页面结构")
	}
	for _, r := range stories {
		if !storyURL.MatchString(r.URL) || r.Title == "" {
			return out, fmt.Errorf("列表文章地址或标题异常")
		}
		exists, e := existing(item{Title: r.Title})
		if e != nil {
			return out, e
		}
		if exists {
			out.Skipped++
			continue
		}
		time.Sleep(delay)
		raw, e = fetch(r.URL, "")
		if e != nil {
			return out, e
		}
		it, e := resolve(r, raw)
		if e != nil {
			return out, e
		}
		time.Sleep(delay)
		if e = process(it, "", save); e != nil {
			return out, e
		}
		if save {
			out.Added++
		}
	}
	return out, nil
}

func reportDiscovery(save bool) int {
	var out report
	var err error
	if os.Getenv("ADMIN_PASSWORD") == "" {
		err = fmt.Errorf("未设置本机服务认证信息")
	} else {
		out, err = checkRoll(save, 5*time.Second)
	}
	code := 0
	out.Message = fmt.Sprintf("检查 %d 条，匹配 %d 篇，新增 %d 篇，跳过 %d 篇", out.Scanned, out.Matched, out.Added, out.Skipped)
	if !save {
		out.Message = "预览 · " + out.Message
	}
	if err != nil {
		code = 1
		out.Failed = 1
		out.Message += "，停止检查：" + err.Error()
		fmt.Fprintln(os.Stderr, err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		return 1
	}
	return code
}

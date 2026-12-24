package main

import (
	"database/sql"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

const courtIndex = "https://www.court.gov.cn/zixun/gengduo/104"

var courtURL = regexp.MustCompile("^https://www\\.court\\.gov\\.cn/zixun/xiangqing/[0-9]+\\.html$")
var dateTime = regexp.MustCompile("[0-9]{4}-[0-9]{2}-[0-9]{2}( [0-9:]{8})?")
var publicClient = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func readPage(u string) (string, error) {
	r, e := publicClient.Get(u)
	if e != nil {
		return "", fmt.Errorf("请求失败，请检查网络和入口")
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return "", fmt.Errorf("HTTP %d", r.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, 8<<20+1))
	if e != nil || len(b) > 8<<20 {
		return "", fmt.Errorf("读取失败或页面过大")
	}
	return string(b), nil
}

func courtList(raw string, now time.Time) (links []string, older bool, err error) {
	doc, e := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if e != nil {
		return nil, false, e
	}
	cutoff := now.AddDate(-3, 0, 0).Format("2006-01-02")
	doc.Find("a[href]").Each(func(_ int, a *goquery.Selection) {
		href := a.AttrOr("href", "")
		if strings.HasPrefix(href, "/") {
			href = "https://www.court.gov.cn" + href
		}
		if !courtURL.MatchString(href) {
			return
		}
		date := strings.TrimSpace(a.SiblingsFiltered(".date").First().Text())
		if _, e := time.Parse("2006-01-02", date); e != nil {
			return
		}
		if date < cutoff {
			older = true
			return
		}
		if date <= now.Format("2006-01-02") {
			links = append(links, href)
		}
	})
	if len(links) == 0 && !older {
		return nil, false, fmt.Errorf("未识别到带日期的案例目录")
	}
	return
}

func parseCourt(raw string) (a Article, reason string) {
	doc, e := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if e != nil {
		return a, "官网解析失败"
	}
	a.Title = strings.TrimSpace(doc.Find(".detail .title").First().Text())
	meta := doc.Find(".detail_mes")
	a.Published = dateTime.FindString(meta.Text())
	a.Author = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(meta.Find("li:contains('来源：')").First().Text()), "来源："))
	body := doc.Find("#zoom")
	body.Find("script,style,noscript").Remove()
	body.Find("p,br,div,li,strong,h2,h3").AfterHtml("\n")
	body.Find("img[src]").Each(func(_ int, img *goquery.Selection) {
		base, _ := url.Parse(courtIndex)
		if u, e := base.Parse(img.AttrOr("src", "")); e == nil && u.Scheme == "https" {
			a.Images = append(a.Images, u.String())
		}
	})
	a.Original = strings.TrimSpace(body.Text())
	if a.Title == "" || a.Published == "" || len([]rune(a.Original)) < 80 {
		return a, "官网文章缺少标题、日期或正文"
	}
	extract(&a)
	return a, ""
}

type feedEntry struct {
	Links []struct {
		Text string `xml:",chardata"`
		Href string `xml:"href,attr"`
	} `xml:"link"`
}

func rssLinks(raw string) ([]string, error) {
	var f struct {
		Items   []feedEntry `xml:"channel>item"`
		Entries []feedEntry `xml:"entry"`
	}
	if e := xml.Unmarshal([]byte(raw), &f); e != nil {
		return nil, fmt.Errorf("无法解析 RSS/Atom")
	}
	var links []string
	for _, item := range append(f.Items, f.Entries...) {
		for _, l := range item.Links {
			if u := first(l.Text, l.Href); valid(u) && len(u) <= 4096 {
				links = append(links, u)
				break
			}
		}
		if len(links) >= 300 {
			break
		}
	}
	if len(links) == 0 {
		return nil, fmt.Errorf("订阅中没有微信原文链接")
	}
	return links, nil
}
func rssAddress() string {
	if s := os.Getenv("WECHAT_FEED_URL"); s != "" {
		return s
	}
	if f := os.Getenv("FEED_FILE"); f != "" {
		b, _ := os.ReadFile(filepath.Join(filepath.Dir(f), "wechat.url"))
		return strings.TrimSpace(strings.TrimPrefix(string(b), "\ufeff"))
	}
	return ""
}

// 每个来源独立维护检查时间，翻页回补不会影响新增检查。
func scanSource(source int) {
	var page int
	err := db.QueryRow("SELECT d.page_no FROM discovery d JOIN sources s ON s.id=d.source_id WHERE (s.enabled OR (s.id=1 AND s.failure='访问验证' AND d.errors<3)) AND d.source_id=? AND (d.due IS NULL OR d.due<=NOW())", source).Scan(&page)
	if err == sql.ErrNoRows {
		return
	}
	check(err)
	address := rssAddress()
	label := "微信订阅"
	if source == 2 {
		label = "官网典型案例"
		address = courtIndex + ".html"
		if page > 1 {
			address = fmt.Sprintf("%s_%d.html", courtIndex, page)
		}
	} else if address == "" {
		exec(db, "UPDATE discovery SET message='未配置订阅地址',due=NOW()+INTERVAL 5 MINUTE WHERE source_id=1")
		return
	}
	exec(db, "UPDATE discovery SET due=NOW()+INTERVAL 1 HOUR WHERE source_id=?", source)
	var links []string
	var older bool
	u, e := url.Parse(address)
	if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		e = fmt.Errorf("订阅入口需要 HTTPS 地址")
	} else {
		var raw string
		raw, e = readPage(address)
		if e == nil {
			if source == 2 {
				links, older, e = courtList(raw, time.Now())
			} else {
				links, e = rssLinks(raw)
			}
		}
	}
	if e != nil {
		exec(db, "UPDATE discovery SET checked=NOW(),message=?,errors=errors+1 WHERE source_id=?", e.Error(), source)
		exec(db, "UPDATE sources s JOIN discovery d ON d.source_id=s.id SET s.enabled=0,s.failure=d.message WHERE s.id=? AND d.errors>=3", source)
		return
	}
	transaction(func(tx *sql.Tx) {
		count := enqueueSource(tx, source, label, links)
		delay := 3600
		if source == 2 {
			delay = 21600
			if page < 100 && !older {
				page++
				delay = 180
			} else {
				page = 1
			}
		}
		exec(tx, "UPDATE discovery SET checked=NOW(),due=TIMESTAMPADD(SECOND,?,NOW()),page_no=?,message=?,errors=0 WHERE source_id=?", delay, page, fmt.Sprintf("检查 %d 条，新增 %d 条", len(links), count), source)
	})
}

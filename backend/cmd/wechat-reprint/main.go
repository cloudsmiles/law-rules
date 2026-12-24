// 仅导入明确注明原公众号的公开转载。缺少独立核对的微信链接时，保留转载地址。
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

var bjdLink = regexp.MustCompile(`^https://xinwen\.bjd\.com\.cn/content/s[0-9a-f]+\.html$`)
var wechatLink = regexp.MustCompile(`^https://mp\.weixin\.qq\.com/s/[-a-zA-Z0-9_]+$`)
var client = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
var progress io.Writer = os.Stdout

type article struct {
	Title, Author, Published, Original, Cleaned, Kind, URL string
	Laws                                                   []string
	Cases                                                  []map[string]any
}

func parse(r io.Reader, title, src, original string) (article, error) {
	var a article
	if !bjdLink.MatchString(src) || (original != "" && !wechatLink.MatchString(original)) || strings.TrimSpace(title) == "" {
		return a, fmt.Errorf("需要已核对的北京日报转载地址和标题，微信短链可选")
	}
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return a, err
	}
	meta := doc.Find(".infomation")
	if strings.TrimSpace(meta.ChildrenFiltered("span").First().Text()) != "最高人民法院微信公众号" || strings.TrimSpace(doc.Find(".title").First().Text()) != title {
		return a, fmt.Errorf("标题或公众号署名不符，未导入")
	}
	a.Published = strings.TrimSpace(meta.Find("p span").First().Text())
	if _, err := time.Parse("2006-01-02 15:04", a.Published); err != nil {
		return a, fmt.Errorf("转载时间无效")
	}
	body := doc.Find(".storyContent")
	if body.Length() != 1 {
		return a, fmt.Errorf("未识别到唯一正文")
	}
	body.Find("script,style,noscript").Remove()
	body.Find("p,div,br,li,h1,h2,h3").AfterHtml("\n")
	a.Original = strings.TrimSpace(body.Text())
	if len([]rune(a.Original)) < 80 {
		return a, fmt.Errorf("正文过短，未导入")
	}
	a.Title = "【转载】" + title
	a.URL = original
	if a.URL == "" {
		a.URL = src
	}
	a.Author = "最高人民法院微信公众号（北京日报客户端转载）"
	byline := strings.TrimSpace(meta.ChildrenFiltered("span").Eq(1).Text())
	if strings.HasPrefix(byline, "| 作者") && len([]rune(byline)) <= 80 {
		a.Author += " " + byline
	}
	return a, nil
}

func call(action string, data, result any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	api := "http://127.0.0.1:5173/api/"
	if os.Getenv("REPRINT_API_PORT") == "8080" {
		api = "http://127.0.0.1:8080/api/"
	}
	req, err := http.NewRequest("POST", api+action, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth("admin", os.Getenv("ADMIN_PASSWORD"))
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("%s 失败，HTTP %d，检查登录或重复链接", action, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(result)
}

type item struct {
	Source    string
	Title     string
	Wechat    string
	Cases     int
	automatic bool
}

func fetch(src, file string) ([]byte, error) {
	var page io.ReadCloser
	if file != "" {
		f, e := os.Open(file)
		if e != nil {
			return nil, e
		}
		page = f
	} else {
		resp, e := client.Get(src)
		if e != nil {
			return nil, e
		}
		if resp.StatusCode != 200 {
			resp.Body.Close()
			return nil, fmt.Errorf("转载页返回 %d，已停止", resp.StatusCode)
		}
		page = resp.Body
	}
	defer page.Close()
	raw, e := io.ReadAll(io.LimitReader(page, 8<<20+1))
	if e != nil || len(raw) > 8<<20 {
		return nil, fmt.Errorf("页面过大或无法读取")
	}
	return raw, nil
}

func existing(it item) (bool, error) {
	var results []struct{ URL, Article string }
	err := call("search", map[string]any{"Filter": map[string]any{"Query": it.Title, "Record": false}}, &results)
	if err != nil {
		return false, err
	}
	for _, r := range results {
		if r.Article == "【转载】"+it.Title || it.Source != "" && r.URL == it.Source || it.Wechat != "" && r.URL == it.Wechat {
			return true, nil
		}
	}
	return false, nil
}

func process(it item, file string, save bool) error {
	if !bjdLink.MatchString(it.Source) || it.Title == "" || it.Wechat != "" && !wechatLink.MatchString(it.Wechat) {
		return fmt.Errorf("转载信息不合法")
	}
	if save && !it.automatic {
		exists, err := existing(it)
		if err != nil {
			return err
		}
		if exists {
			fmt.Fprintln(progress, "跳过已入库转载", it.Title)
			return nil
		}
	}
	raw, err := fetch(it.Source, file)
	if err != nil {
		return err
	}
	a, err := parse(bytes.NewReader(raw), it.Title, it.Source, it.Wechat)
	if err != nil {
		return err
	}
	if it.automatic && !withinYear(a.Published[:10], time.Now().In(time.FixedZone("北京时间", 8*3600))) {
		return fmt.Errorf("转载时间不在近一年内")
	}
	var parsed article
	if err := call("extract", map[string]article{"Article": a}, &parsed); err != nil {
		return err
	}
	fmt.Fprintf(progress, "%s，转载于 %s，正文 %d 字符，提取 %d 案、%d 条引用\n", parsed.Title, parsed.Published, len([]rune(parsed.Original)), len(parsed.Cases), len(parsed.Laws))
	for _, c := range parsed.Cases {
		c["Origin"] = "最高人民法院微信公众号 · 北京日报客户端转载 " + it.Source
		// 转载汇编常在“典型意义”中泛指人民法院，仅保留有审理法院标签的字段。
		name, _ := c["Court"].(string)
		if !strings.Contains(parsed.Original, "审理法院："+name) && !strings.Contains(parsed.Original, "【审理法院】"+name) {
			c["Court"] = ""
		}
		fmt.Fprintf(progress, "%s，案号 %s，法院 %s\n", c["Title"], c["Docket"], c["Court"])
	}
	if it.automatic {
		// 自动查新无法提前确认案例数。缺结构时仍保留完整文章，防止误建案例或覆盖已有案号。
		for _, c := range parsed.Cases {
			if c["Facts"] == "" || c["Outcome"] == "" || c["Docket"] != "" {
				parsed.Cases = nil
				parsed.Kind = "实务文章"
				break
			}
		}
		it.Cases = len(parsed.Cases)
	}
	if (save || it.Cases >= 0) && len(parsed.Cases) != it.Cases {
		return fmt.Errorf("案例数与核对数量不一致，未入库")
	}
	for _, c := range parsed.Cases {
		if c["Facts"] == "" || c["Outcome"] == "" {
			return fmt.Errorf("案例缺少基本案情或裁判结果，未入库")
		}
	}
	if !save {
		return nil
	}
	var id int
	action := "save"
	if it.automatic {
		action = "saveReprint"
	}
	if err := call(action, map[string]article{"Article": parsed}, &id); err != nil {
		return err
	}
	var saved article
	if err := call("detail", map[string]int{"ID": id}, &saved); err != nil {
		return err
	}
	if saved.URL != a.URL || saved.Original != a.Original || len(saved.Cases) != it.Cases || saved.Author != a.Author {
		return fmt.Errorf("文章 %d 回读不一致，请检查", id)
	}
	fmt.Fprintf(progress, "已入库并核对，文章 ID %d\n", id)
	return nil
}

func main() {
	var single item
	flag.StringVar(&single.Source, "source", "", "北京日报客户端转载页")
	flag.StringVar(&single.Wechat, "wechat", "", "已核对的微信原文短链，可选")
	flag.StringVar(&single.Title, "title", "", "已核对的完整标题")
	flag.IntVar(&single.Cases, "cases", -1, "经核对的结构化案例数量，普通文章填 0")
	file := flag.String("file", "", "复用已保存的单篇公开转载页 HTML")
	manifest := flag.String("manifest", "", "批量导入的 JSON 清单")
	dir := flag.String("dir", "", "仅从本地文件夹读取清单对应的 HTML")
	save := flag.Bool("save", false, "确认无误后保存，默认仅预览")
	discover := flag.Bool("discover", false, "单次检查京报网公开新闻滚动列表")
	flag.Parse()
	if *discover {
		progress = os.Stderr
		if *file != "" || *manifest != "" || *dir != "" || single.Source != "" || single.Wechat != "" || single.Title != "" {
			log.Print("-discover 仅可与 -save 搭配")
			os.Exit(2)
		}
		os.Exit(reportDiscovery(*save))
	}
	if os.Getenv("ADMIN_PASSWORD") == "" {
		log.Fatal("请设置本地 ADMIN_PASSWORD")
	}
	list := []item{single}
	if *manifest != "" {
		b, err := os.ReadFile(*manifest)
		if err != nil {
			log.Fatal(err)
		}
		list = nil
		if err = json.Unmarshal(b, &list); err != nil || len(list) == 0 || len(list) > 50 || *file != "" {
			log.Fatal("清单应包含 1 至 50 条记录，不能与 -file 同用")
		}
	}
	for i, it := range list {
		path := *file
		if *dir != "" {
			path = filepath.Join(*dir, filepath.Base(it.Source))
		}
		if i > 0 && path == "" {
			time.Sleep(10 * time.Second)
		}
		if err := process(it, path, *save); err != nil {
			log.Fatalf("%s: %v", it.Title, err)
		}
	}
}

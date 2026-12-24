package main

import (
	"crypto/sha256"
	"fmt"
	"github.com/PuerkitoBio/goquery"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const account = "最高人民法院"

type Article struct {
	Structure                                              string            `json:"-"`
	Formatted                                              string            `json:",omitempty"`
	CaseAliases                                            map[int]int       `json:",omitempty"`
	LawNames                                               map[string]string `json:",omitempty"`
	ID, Revision                                           int
	URL, Title, Author, Published, Original, Cleaned, Kind string
	Images, Links, Laws                                    []string
	Cases                                                  []Case
	Reviewed                                               bool
}
type Case struct {
	ReadingPart                                                                                                  string `json:",omitempty"`
	sourceText                                                                                                   string // 仅用于按案例补齐历史关联，不写入响应。
	ID, Revision                                                                                                 int
	Title, Docket, Court, Cause, Category, Decided, Facts, Focus, Reasoning, Outcome, Holding, Attribute, Origin string
	Verified, AI                                                                                                 bool
	Laws                                                                                                         []string
}

func hash(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func wechat(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && u.Scheme == "https" && u.Host == "mp.weixin.qq.com" && u.User == nil
}
func valid(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && wechat(raw) && (strings.HasPrefix(u.Path, "/s/") || u.Path == "/s" && u.RawQuery != "")
}
func first(values ...string) string {
	for _, s := range values {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	return ""
}
func parse(raw, final string) (a Article, reason string) {
	doc, e := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if e != nil {
		return a, "无法解析页面"
	}
	content := doc.Find("#js_content")
	if strings.Contains(final, "wappoc_appmsgcaptcha") || content.Length() == 0 && (strings.Contains(raw, "访问验证") || strings.Contains(raw, "环境异常") || strings.Contains(raw, "wappoc_appmsgcaptcha")) {
		return a, "访问验证"
	}
	if content.Length() == 0 {
		return a, "未找到正文"
	}
	script := doc.Find("script").Text()
	variable := func(k string) string {
		m := regexp.MustCompile(`\b` + k + `\s*=\s*['"]?([^'";\n]+)`).FindStringSubmatch(script)
		if m != nil {
			return html.UnescapeString(m[1])
		}
		return ""
	}
	meta := func(s string) string {
		return doc.Find("meta[property='"+s+"'],meta[name='"+s+"']").AttrOr("content", "")
	}
	name := first(doc.Find("#js_name").Text(), variable("nickname"), meta("og:article:author"))
	if name != account {
		return a, "来源待核实"
	}
	a.Title = first(doc.Find("#activity-name").Text(), meta("og:title"), variable("msg_title"))
	a.Author = first(meta("author"), doc.Find("#js_author_name").Text(), variable("author"), name)
	a.Published = first(doc.Find("#publish_time").Text(), meta("article:published_time"))
	if n, e := strconv.ParseInt(variable("ct"), 10, 64); e == nil && n > 0 {
		a.Published = time.Unix(n, 0).In(time.FixedZone("CST", 28800)).Format("2006-01-02 15:04:05")
	}
	content.Find("script,style,noscript").Remove()
	content.Find("img").Each(func(_ int, s *goquery.Selection) {
		if src := s.AttrOr("data-src", s.AttrOr("src", "")); src != "" {
			a.Images = append(a.Images, src)
		}
	})
	content.Find("a").Each(func(_ int, s *goquery.Selection) {
		if href := s.AttrOr("href", ""); valid(href) {
			a.Links = append(a.Links, href)
		}
	})
	a.Structure, _ = content.Html()
	content.Find("p,div,section,br,li,h1,h2,h3,h4,h5,h6,tr,blockquote").BeforeHtml("\n").AfterHtml("\n")
	a.Original = strings.TrimSpace(content.Text())
	if a.Title == "" || a.Original == "" {
		return a, "缺少标题或正文"
	}
	extract(&a)
	return a, ""
}

var promo = regexp.MustCompile(`^(欢迎|点击|长按|请)?(扫码关注(我们|本公众号)?|关注公众号|添加微信领取资料|课程推广|获取更多课程)[！!。 ]*$`)
var split = regexp.MustCompile(`(?m)^[ \t　\x{00a0}]*(?:案例|典型案例|指导案例|案例编号|改革案例第|案事例)[ \t　\x{00a0}]*[一二三四五六七八九十百零〇0-9]+(?:号)?(?:[：:、. 　\x{00a0}]|$)`)

// 带括号的小标题可能在各组中重新编号，仅接受紧接案情栏的正文标题，忽略目录。
var subcase = regexp.MustCompile(`(?m)^[（(][一二三四五六七八九十百0-9]+[）)][^\n]{2,200}案(?:例)?\n【?(?:基本情况|基本案情|案情简介)(?:】|：|:|$)`)
var markedCase = regexp.MustCompile(`(?m)^(?:【案例[一二三四五六七八九十百零0-9]+】|案例[一二三四五六七八九十百零0-9]+（入库编号[：:][^）\n]+）)`)
var numberedCase = regexp.MustCompile(`(?m)^[一二三四五六七八九十百]+、[^\n]{2,180}案(?:——[^\n]{1,150})?\n(?:（一）案件基本情况|【基本案情】|一、基本案情|基本案情|【基本情况】)`)

// 目录常用相同的编号，只有后接案情（允许中间有审级案号）才是正文起点。
var decimalCase = regexp.MustCompile(`(?m)^[1-9][0-9]{0,2}[.．、][^\n]{1,220}案[^\n]{0,200}\n(?:(?:一审|二审|再审|原审)[：:][^\n]{1,180}\n){0,4}(?:【基本案情】|基本案情|一、基本案情|【基本情况】)$`)
var groupEnding = regexp.MustCompile(`\n[一二三四五六七八九十]+、[^\n]{1,70}典型案\s*例\s*$`)
var docket = regexp.MustCompile(`[（(]\d{4}[）)][\p{Han}\dA-Za-z]{1,32}号`)
var docketHeading = regexp.MustCompile(`(?m)^【[\s　 ]*案[\s　 ]*号[\s　 ]*】[：:]?[ 　\t]*$`)
var docketLine = regexp.MustCompile(`^(?:一审|二审|再审|原审|执行|再审审查|一审重审|重审)[：:]\s*(.{1,80}?法院)\s*(` + docket.String() + `)$`)

// 案号栏的各审级属于同一个案例，遇到普通段落或下一案即止。
func docketRows(text string) (string, []string) {
	var name string
	var ids []string
	for line := range strings.SplitSeq(text, "\n") {
		m := docketLine.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			break
		}
		if len(ids) == 0 {
			name = m[1]
		}
		ids = append(ids, strings.NewReplacer("(", "（", ")", "）").Replace(m[2]))
	}
	return name, ids
}

var court = regexp.MustCompile(`(?:最高|[\p{Han}]{2,22}(?:高级|中级|基层)?)人民法院`)

const numberChars = "[一二三四五六七八九十百千万零〇0-9]+"
const clausePattern = "第" + numberChars + "条(?:之" + numberChars + ")?"
const lawHead = `《([^《》\n]{1,120})》[\s　 ]*`
const joinedClause = `[\s　 ]*(?:第` + numberChars + `款)?[\s　 ]*(?:、|，|,|以及|和|及|或)[\s　 ]*` + clausePattern

var law = regexp.MustCompile(lawHead + "(" + clausePattern + ")")
var citationGroup = regexp.MustCompile(lawHead + "(" + clausePattern + "(?:" + joinedClause + ")*)")
var clauseRef = regexp.MustCompile(clausePattern)
var fields = regexp.MustCompile(`(?m)^[ 　【]*(?:[一二三四五六七八九十]+、)?(案号|法院|审理法院|案由|案件类型|裁判日期|基本情况|基本案情|案情简介|争议焦点|裁判理由|处理结果|裁判结果|裁判要旨|裁判观点|典型意义|案例来源|原始出处|相关法条|法律依据)(?:[】 ：:\t　]+|$)`)

func citations(s string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, group := range citationGroup.FindAllStringSubmatch(s, -1) {
		for _, num := range clauseRef.FindAllString(group[2], -1) {
			v := "《" + group[1] + "》" + num
			if !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
	}
	return out
}

// 无法确定边界的短字段留给审核，完整正文仍可检索。
func shortField(s string, n int) string {
	if len([]rune(s)) > n || strings.Contains(s, "\n") {
		return ""
	}
	return s
}
func extract(a *Article) {
	lines := []string{}
	for _, s := range strings.Split(a.Original, "\n") {
		if s = strings.TrimSpace(s); s != "" && !promo.MatchString(s) {
			lines = append(lines, s)
		}
	}
	lines = trimAccountFooter(a.Author, lines)
	a.Cleaned = docketHeading.ReplaceAllString(strings.Join(lines, "\n"), "【案号】")
	if a.Structure != "" {
		a.Formatted = readingMarkup(a.Structure, a.Cleaned)
	}
	a.Laws = citations(a.Cleaned)
	a.Kind = "实务文章"
	if paired := pairedCases(a.Cleaned); len(paired) > 0 {
		a.Kind, a.Cases = "案例", paired
		return
	}
	starts := split.FindAllStringIndex(a.Cleaned, -1)
	// 发布稿通常先列目录再逐案展开，遇到重复的第一案时跳过目录。
	if len(starts) > 1 {
		firstCase := regexp.MustCompile("^案例(?:一|1)(?:[：:、. 　\u00a0]|$)")
		for i := len(starts) - 1; i > 0; i-- {
			if firstCase.MatchString(a.Cleaned[starts[i][0]:starts[i][1]]) {
				starts = starts[i:]
				break
			}
		}
	}
	grouped := false
	if len(starts) == 0 {
		if matches := subcase.FindAllStringIndex(a.Cleaned, -1); len(matches) > 1 {
			starts = matches
			grouped = true
		}
	}
	if matches := markedCase.FindAllStringIndex(a.Cleaned, -1); len(matches) > 1 && (len(starts) == 0 || len(matches) == len(starts) && matches[0][0] > starts[len(starts)-1][0]) {
		starts = matches
	}
	if len(starts) == 0 || strings.Contains(a.Cleaned, "目录") {
		if matches := numberedCase.FindAllStringIndex(a.Cleaned, -1); len(matches) > 1 && (len(starts) == 0 || len(matches) == len(starts) && matches[0][0] > starts[len(starts)-1][0]) {
			starts = matches
			for _, m := range starts {
				m[1] = m[0] + 1
			}
		}
	}
	if len(starts) == 0 {
		if numbered := decimalCase.FindAllStringIndex(a.Cleaned, -1); len(numbered) > 1 {
			for _, m := range numbered {
				m[1] = m[0] + 1
			}
			starts = numbered
		}
	}
	if len(starts) == 0 {
		if !docket.MatchString(a.Cleaned) && !fields.MatchString(a.Cleaned) && !strings.Contains(a.Title, "案例") {
			return
		}
		starts = [][]int{{0, 0}}
	}
	a.Kind = "案例"
	a.Cases = nil
	for i, pos := range starts {
		end := len(a.Cleaned)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		part := strings.TrimSpace(a.Cleaned[pos[0]:end])
		if grouped {
			part = groupEnding.ReplaceAllString(part, "")
		}
		data := map[string]string{}
		matches := fields.FindAllStringSubmatchIndex(part, -1)
		for j, m := range matches {
			stop := len(part)
			if j+1 < len(matches) {
				stop = matches[j+1][0]
			}
			data[part[m[2]:m[3]]] = strings.TrimSpace(part[m[1]:stop])
		}
		title := a.Title
		if pos[1] > 0 {
			header := strings.SplitN(part, "\n", 3)
			title = header[0]
			if !grouped && len(header) > 1 && len(title) <= pos[1]-pos[0] && !fields.MatchString(header[1]) && len([]rune(header[1])) < 150 {
				title += " · " + header[1]
			}
		}
		attr := ""
		for _, v := range []string{"指导性", "典型", "参考"} {
			if strings.Contains(title+a.Title, v+"案例") {
				attr = v
			}
		}
		c := Case{sourceText: part, Title: title, Docket: first(docket.FindString(part), data["案号"]), Court: first(data["审理法院"], data["法院"], inferredCourt(first(data["裁判结果"], data["处理结果"], data["裁判理由"])), inferredCourt(part)), Cause: data["案由"], Category: data["案件类型"], Decided: data["裁判日期"], Facts: first(data["基本案情"], data["基本情况"], data["案情简介"]), Focus: data["争议焦点"], Reasoning: data["裁判理由"], Outcome: first(data["裁判结果"], data["处理结果"]), Holding: first(data["裁判要旨"], data["裁判观点"]), Origin: first(data["案例来源"], data["原始出处"]), Attribute: attr, Laws: citations(part)}
		c.Title = first(shortField(c.Title, 512), a.Title)
		_, afterTitle, _ := strings.Cut(part, "\n")
		if name, ids := docketRows(first(data["案号"], afterTitle)); len(ids) > 0 {
			c.Docket = ids[0]
			c.Court = first(data["审理法院"], data["法院"], name)
		}
		if c.Court != "" && data["法院"] == "" && data["审理法院"] == "" {
			if full := priorInferredCourt(part); full != "" && !strings.HasPrefix(full, "原") && !suspect.MatchString(strings.TrimSuffix(full, "人民法院")) && strings.HasSuffix(full, c.Court) && !strings.Contains(c.Court, "自由贸易") {
				c.Court = full
			}
			if full := inferredCourt(part); strings.HasSuffix(full, c.Court) {
				c.Court = full
			}
		}
		c.Court = shortField(c.Court, 200)
		if grouped {
			c.Court = shortField(first(data["审理法院"], data["法院"]), 200)
		}
		c.Docket = shortField(c.Docket, 160)
		c.Cause = shortField(c.Cause, 200)
		c.Category = shortField(c.Category, 60)
		c.Decided = shortField(c.Decided, 40)
		if c.Facts == "" && c.Holding == "" && c.Reasoning == "" && c.Outcome == "" {
			c.Facts = part
		}
		a.Cases = append(a.Cases, c)
	}
}

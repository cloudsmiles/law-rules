package main

import (
	"encoding/json"
	"fmt"
	"github.com/PuerkitoBio/goquery"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// 固定来源及版本。采集法规与用户搜索、案件数据完全独立。
type publication struct {
	Name, URL, Source, Edition string
	Total                      int
	anchor, last               string
	tail                       int
}

var publications = []publication{
	{"中华人民共和国仲裁法", "https://legalinfo.moj.gov.cn/pub/sfbzhfx/zt/2025nzt0120/xcgvxxddzcf/202509/t20250915_525094.html", "司法部智慧普法平台", "2025 年修订", 96, "2025年9月12日", "第九十六条", 1},
	{"中华人民共和国黄河保护法", "https://www.mee.gov.cn/ywgz/fgbz/fl/202210/t20221030_998324.shtml", "生态环境部", "2022 年通过", 122, "2022年10月30日", "第一百二十二条", 1},
	{"保障中小企业款项支付条例", "https://www.mee.gov.cn/zcwj/gwywj/202503/t20250325_1104643.shtml", "生态环境部", "2025 年修订", 37, "2025年3月17日", "第三十七条", 1},
	{"最高人民法院、最高人民检察院关于办理诈骗刑事案件具体应用法律若干问题的解释", "https://www.court.gov.cn/zixun/xiangqing/2486.html", "最高人民法院", "2011 年公布", 11, "2011年2月21日", "第十一条", 1},
	{"最高人民法院关于审理建设工程施工合同纠纷案件适用法律问题的解释（二）", "https://www.court.gov.cn/zixun/xiangqing/504221.html", "最高人民法院", "2026 年公布", 23, "2026年3月17日", "第二十三条", 3},
	{"中华人民共和国人民法院组织法", "https://fgw.sh.gov.cn/ys-syjf-ss-3.1.1/20240408/57cef7e0079e42818f93cfa65a8ed767.html", "上海市发展和改革委员会", "2018 年修订", 59, "2018年10月26日", "第五十九条", 1},
	{"中华人民共和国民法典", "https://www.samr.gov.cn/zw/zfxxgk/fdzdgknr/bgt/art/2023/art_60fb3863b7364b759123a42d1df568ca.html", "国家市场监督管理总局", "2020 年通过", 1260, "2020年5月28日", "第一千二百六十条", 1},
	{"中华人民共和国刑法", "https://fgk.chinatax.gov.cn/zcfgk/c100009/c5212248/content.html", "国家税务总局", "2023 年修正（修正案十二）", 505, "中华人民共和国刑法修正案（十二）", "第四百五十二条", 3},
	{"中华人民共和国民事诉讼法", "https://cicc.court.gov.cn/html/1/218/62/83/443.html", "最高人民法院国际商事法庭", "2023 年修正", 306, "2023年9月1日", "第三百零六条", 1},
	{"中华人民共和国刑事诉讼法", "https://www.samr.gov.cn/zw/zfxxgk/fdzdgknr/bgt/art/2025/art_48b3b0c3f954448e996602a71fc6f878.html", "国家市场监督管理总局", "2018 年修正", 308, "2018年10月26日", "第三百零八条", 4},
	{"中华人民共和国行政诉讼法", "https://gdca.miit.gov.cn/zwgk/zcwj/flfg/art/2020/art_58ff765df1624075b6da5507fe438b38.html", "广东省通信管理局", "2017 年修正", 103, "2017", "第一百零三条", 1},
	{"中华人民共和国安全生产法", "https://www.mem.gov.cn/fw/flfgbz/fg/202107/t20210716_416558.shtml", "应急管理部", "2021 年修正", 119, "2021年6月10日", "第一百一十九条", 1},
	{"最高人民法院关于审理物业服务纠纷案件适用法律若干问题的解释", "https://www.court.gov.cn/zixun/xiangqing/282621.html", "最高人民法院", "2020 年修正", 5, "关于审理物业服务纠纷案件适用法律若干问题的解释", "第五条", 2},
	{"最高人民法院关于审理劳动争议案件适用法律问题的解释（二）", "https://www.court.gov.cn/zixun/xiangqing/472691.html", "最高人民法院", "2025 年公布", 21, "关于审理劳动争议案件适用法律问题的解释（二）", "第二十一条", 1},
	{"国务院关于渐进式延迟法定退休年龄的办法", "https://www.beijing.gov.cn/zhengce/zhengcefagui/qtwj/202501/t20250102_3979012.html", "北京市人民政府", "2024 年通过", 9, "国务院关于渐进式延迟法定退休年龄的办法", "第九条", 1},
	{"中华人民共和国立法法", "https://hubca.miit.gov.cn/zwgk/zcwj/flfg/art/2023/art_617433c825534c34a1104d67a6254ba2.html", "湖北省通信管理局", "2023 年修正", 120, "2023年3月13日", "第一百二十条", 1},
	{"中华人民共和国老年人权益保障法", "https://www.samr.gov.cn/zw/zfxxgk/fdzdgknr/bgt/art/2023/art_3c63a2ea4deb48c3810cfe7390a591e8.html", "国家市场监督管理总局", "2018 年修正", 85, "2018年12月29日", "第八十五条", 1},
	{"中华人民共和国农村土地承包法", "https://www.sdcourt.gov.cn/dyzy/zzfwz/flkt/8349819/index.html", "东营市中级人民法院", "2018 年修正", 70, "2018年12月29日", "第七十条", 1},
	{"上海市浦东新区完善市场化法治化企业破产制度若干规定", "https://fgw.sh.gov.cn/ys-blpc-1.1.3.3/20240307/0ac046a747034bf5b8276ccbbb339621.html", "上海市发展和改革委员会", "2021 年通过", 20, "2021年11月25日", "第二十条", 1},
	{"保障农民工工资支付条例", "https://www.beijing.gov.cn/zhengce/gwywj/202001/t20200108_1566187.html", "北京市人民政府", "2019 年公布", 64, "2019年12月4日", "第六十四条", 1},
	{"最高人民法院、最高人民检察院关于办理拒不执行判决、裁定刑事案件适用法律若干问题的解释", "https://www.court.gov.cn/zixun/xiangqing/447931.html", "最高人民法院", "2024 年公布", 16, "2024年1月8日", "第十六条", 1},
	{"最高人民法院、最高人民检察院关于办理受贿刑事案件适用法律若干问题的意见", "https://www.spp.gov.cn/zdgz/200707/t20070709_26825.shtml", "最高人民检察院", "2007 年印发", 12, "二○○七年七月八日", "十二、", 2},
}

type clause struct {
	No       string
	Body     string
	Headings []string
}
type statuteBook struct {
	publication
	Clauses             []clause
	Downloaded          string
	Checked, Due, Issue string
}

var opinionItem = regexp.MustCompile(`^[一二三四五六七八九十]+、`)
var articleNo = regexp.MustCompile(`^第[零〇一二三四五六七八九十百千万0-9]+条(?:之[一二三四五六七八九十0-9]+)?`)
var chapterNo = regexp.MustCompile(`^(第[零〇一二三四五六七八九十百千万0-9]+(?:分编|编|章|节)|附[\s　 ]*则$)`)

func parseStatute(raw string, src publication) ([]clause, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if err != nil {
		return nil, err
	}
	doc.Find("script,style,noscript").Remove()
	doc.Find("p,br,li,div,h1,h2,h3,tr").AfterHtml("\n")
	text := doc.Find("body").Text()
	pos := strings.Index(text, src.anchor)
	if strings.HasPrefix(src.anchor, "关于审理") {
		pos = strings.LastIndex(text, src.anchor)
	}
	if pos < 0 {
		return nil, fmt.Errorf("未找到版本标识")
	}
	numberPattern := articleNo
	if strings.HasSuffix(src.last, "、") {
		numberPattern = opinionItem
	}
	var result []clause
	var headings, body []string
	var num string
	seen := map[string]bool{}
	flush := func() {
		if num != "" {
			result = append(result, clause{num, strings.Join(body, "\n"), headings})
			num = ""
			body = nil
			headings = nil
		}
	}
	for _, line := range strings.Split(text[pos:], "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if chapterNo.MatchString(line) && len([]rune(line)) < 85 {
			flush()
			// 页面前部的目录止于正文的第一编或第一章。
			if len(result) == 0 && (strings.HasPrefix(line, "第一编") || strings.HasPrefix(line, "第一章") && (len(headings) == 0 || !strings.HasPrefix(headings[len(headings)-1], "第一编"))) {
				headings = nil
			}
			if strings.HasPrefix(line, "附") {
				line = "附则"
			}
			headings = append(headings, strings.Join(strings.Fields(line), " "))
			continue
		}
		if next := numberPattern.FindString(line); next != "" {
			flush()
			if seen[next] {
				return nil, fmt.Errorf("条号重复 %s", next)
			}
			seen[next] = true
			num = next
			line = strings.TrimSpace(strings.TrimPrefix(line, num))
		}
		if num != "" && line != "" {
			body = append(body, line)
		}
		if num == src.last && len(body) == src.tail {
			flush()
			break
		}
	}
	if len(result) != src.Total || (result[0].No != "第一条" && result[0].No != "一、") || result[len(result)-1].No != src.last {
		return nil, fmt.Errorf("条数不符 %d/%d", len(result), src.Total)
	}
	main, extra := 0, 0
	for _, c := range result {
		want := ""
		switch {
		case strings.HasSuffix(c.No, "、"):
			main++
			want = ordinal(main) + "、"
		case strings.Contains(c.No, "条之"):
			extra++
			want = "第" + ordinal(main) + "条之" + ordinal(extra)
		default:
			main++
			extra = 0
			want = "第" + ordinal(main) + "条"
		}
		if c.No != want {
			return nil, fmt.Errorf("条号顺序不符，应为%s，实际为%s", want, c.No)
		}
		if c.Body == "" {
			return nil, fmt.Errorf("缺少内容 %s", c.No)
		}
	}
	return result, nil
}
func ordinal(n int) string {
	const digits = "零一二三四五六七八九"
	out := ""
	zero := false
	for i, unit := range []int{1000, 100, 10, 1} {
		d := n / unit % 10
		if d == 0 {
			zero = out != ""
			continue
		}
		if zero {
			out += "零"
		}
		if !(unit == 10 && d == 1 && out == "") {
			out += string([]rune(digits)[d])
		}
		out += []string{"千", "百", "十", ""}[i]
		zero = false
	}
	return out
}
func (p publication) key() string { return hash("law-v2" + p.URL + p.Edition) }
func catalogue() []statuteBook {
	var out []statuteBook
	checks := map[string]map[string]string{}
	for _, r := range rows(db, "SELECT * FROM statute_checks") {
		checks[r["cache_key"]] = r
	}
	cached := map[string]string{}
	for _, r := range rows(db, "SELECT cache_key,checked FROM statute_cache") {
		cached[r["cache_key"]] = r["checked"]
	}
	for _, src := range publications {
		r := checks[src.key()]
		out = append(out, statuteBook{publication: src, Downloaded: cached[src.key()], Checked: r["checked"], Due: r["due"], Issue: r["issue"]})
	}
	return out
}
func statute(name string) statuteBook {
	for _, src := range publications {
		if src.Name != name && src.Name != "中华人民共和国"+name {
			continue
		}
		book := statuteBook{publication: src}
		var data []byte
		err := db.QueryRow("SELECT content,checked FROM statute_cache WHERE cache_key=?", src.key()).Scan(&data, &book.Downloaded)
		require(err == nil, "此版本正在等待下载，可先查看官方发布页")
		check(json.Unmarshal(data, &book.Clauses))
		return book
	}
	panic(problem("本地法规库暂未收录此法规"))
}

// 同一版本只自动更新版式。正文、版本或编号有变化时保留原文，提示核对。
func statuteText(clauses []clause) string {
	var b strings.Builder
	for _, c := range clauses {
		for _, h := range c.Headings {
			b.WriteString(h)
		}
		b.WriteString(c.No)
		b.WriteString(c.Body)
	}
	return strings.Join(strings.Fields(b.String()), "")
}
func cacheStatute(src publication, raw string) error {
	clauses, err := parseStatute(raw, src)
	if err != nil {
		return err
	}
	b, err := json.Marshal(clauses)
	if err != nil {
		return err
	}
	key := src.key()
	prev := rows(db, "SELECT content FROM statute_cache WHERE cache_key=?", key)
	if len(prev) > 0 {
		var old []clause
		if e := json.Unmarshal([]byte(prev[0]["content"]), &old); e == nil && len(old) > 0 && statuteText(old) != statuteText(clauses) {
			return fmt.Errorf("发布页的正文有变化，已保留原版")
		}
	}
	_, err = db.Exec("INSERT INTO statute_cache(cache_key,content,checked) VALUES(?,?,NOW()) ON DUPLICATE KEY UPDATE checked=IF(content=CAST(? AS JSON),checked,NOW()), content=?", key, b, string(b), b)
	return err
}
func recordCheck(src publication, issue string, retry bool) {
	days := 7
	if retry {
		days = 1
	}
	exec(db, "INSERT INTO statute_checks(cache_key,checked,due,issue) VALUES(?,NOW(),DATE_ADD(NOW(),INTERVAL ? DAY),?) ON DUPLICATE KEY UPDATE checked=NOW(),due=DATE_ADD(NOW(),INTERVAL ? DAY),issue=?", src.key(), days, issue, days, issue)
}

func importStatutes(dir string) {
	for _, src := range publications {
		b, e := os.ReadFile(filepath.Join(dir, src.Name+".html"))
		if os.IsNotExist(e) {
			continue
		}
		check(e)
		check(cacheStatute(src, string(b)))
		recordCheck(src, "", false)
		log.Printf("%s 已导入 %d 条", src.Name, src.Total)
	}
}
func maintainStatutes() {
	for {
		safe(syncStatutes)
		time.Sleep(time.Hour)
	}
}
func syncStatutes() {
	// 到期时间保存在数据库。短时占用避免多个实例并发下载同一份文献。
	for _, src := range publications {
		key := src.key()
		exec(db, "INSERT IGNORE INTO statute_checks(cache_key,due) VALUES(?,NOW())", key)
		r := exec(db, "UPDATE statute_checks SET due=DATE_ADD(NOW(),INTERVAL 10 MINUTE) WHERE cache_key=? AND due<=NOW()", key)
		if n, _ := r.RowsAffected(); n == 0 {
			continue
		}
		raw, e := readPage(src.URL)
		retry := e != nil
		if e == nil {
			e = cacheStatute(src, raw)
		}
		issue := ""
		if e != nil {
			issue = e.Error()
			log.Printf("%s 检查失败：%v", src.Name, e)
		}
		recordCheck(src, issue, retry)
		time.Sleep(3 * time.Second)
	}
}

package main

import (
	"strings"
	"testing"
	"time"
)

func TestCourtParagraph(t *testing.T) {
	a := Article{Title: "典型案例", Original: "案例一：测试\n一、基本案情\n法院经审理认为" + strings.Repeat("测试", 200)}
	extract(&a)
	if len(a.Cases) != 1 || a.Cases[0].Court != "" || len(a.Cases[0].Facts) < 200 {
		t.Fatal(a.Cases)
	}
}

func TestDiscovery(t *testing.T) {
	now := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	boundary, reached, boundaryErr := courtList(`<li><a href="/zixun/xiangqing/101.html">边界</a><i class="date">2023-12-24</i></li><li><a href="/zixun/xiangqing/102.html">过期</a><i class="date">2023-12-23</i></li>`, now)
	if boundaryErr != nil || !reached || len(boundary) != 1 || !strings.HasSuffix(boundary[0], "/101.html") {
		t.Fatal(boundary, reached, boundaryErr)
	}
	links, old, err := courtList(`<li><a href="/zixun/xiangqing/123.html">典型案例</a><i class="date">2026-12-22</i></li><li><a href="/zixun/xiangqing/124.html">旧文</a><i class="date">2024-01-01</i></li>`, time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC))
	if err != nil || old || len(links) != 2 || links[0] != "https://www.court.gov.cn/zixun/xiangqing/123.html" {
		t.Fatal(links, old, err)
	}
	for _, input := range []string{`<rss><channel><item><link>https://mp.weixin.qq.com/s/test</link></item><item><link>https://example.com/s/other</link></item></channel></rss>`, `<feed><entry><link href="https://mp.weixin.qq.com/s/test"/></entry></feed>`} {
		l, e := rssLinks(input)
		if e != nil || len(l) != 1 || l[0] != link {
			t.Fatal(e, l)
		}
	}
	raw := `<div class="detail"><div class="title">最高人民法院典型案例</div><div class="detail_mes">发布时间：2026-12-22</div><div id="zoom">案例一：甲案<br>案例二：乙案<br><strong>案例一</strong><strong>甲案</strong>一、基本案情<br>` + strings.Repeat("资料", 50) + `<br>二、裁判结果<br>一审<br>三、典型意义<br>评述<br><strong>案例二</strong><strong>乙案</strong>一、基本案情<br>其他</div></div>`
	a, reason := parseCourt(raw)
	if reason != "" || len(a.Cases) != 2 || a.Cases[0].Outcome != "一审" || !strings.Contains(a.Cases[1].Title, "乙案") {
		t.Fatal(reason, a.Cases)
	}
}

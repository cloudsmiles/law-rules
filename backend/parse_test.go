package main

import "testing"

func TestKeepEditorialSentence(t *testing.T) {
	a := Article{
		Original: "裁判结果\n被告应向原告返还编辑部",
	}
	extract(&a)
	if a.Cleaned != a.Original {
		t.Fatal(a.Cleaned)
	}
}

func TestRecommendationInsideCase(t *testing.T) {
	a := Article{
		Original: "被告发布以下推广信息\n精彩推荐\n▲点击文字查看精彩推荐\n二审：维持原判。",
	}
	extract(&a)
	if a.Cleaned != a.Original {
		t.Fatal(a.Cleaned)
	}
}

func TestReadingMarkup(t *testing.T) {
	a, reason := parse(`<a id="js_name">最高人民法院</a><h1 id="activity-name">案例</h1><div id="js_content"><h1>专题</h1><h2><span>审理</span></h2><p><strong>重点</strong>内容</p><blockquote><p>引文</p></blockquote><ol><li>第一项</li></ol><table><tr><td>甲</td><td>乙</td></tr></table><p>精彩推荐</p></div>`, "")
	if reason != "" || a.Formatted != "# 专题\n## 审理\n**重点**内容\n> 引文\n1. 第一项\n|甲|乙|" || a.Cleaned != "专题\n审理\n重点内容\n引文\n第一项\n甲乙" {
		t.Fatalf("%s %q %q", reason, a.Formatted, a.Cleaned)
	}
}

func TestWechatFooter(t *testing.T) {
	const body = "扫码领取积分被骗\n一审：驳回诉请\n二审：维持原判"
	for _, tail := range []string{"", "\n精彩推荐\n▲点击文字查看精彩推荐\n中山中院编辑部\n一审：刘颖清\n二审：王   念\n三审：罗嘉浩\n来源：市第一法院\n- END -\n点击“阅读原文” 领取\n积分兑换礼品", "\n来源\n最高人民法院微信公众号\n人民法院报\n精彩推荐\n▲点击文字查看精彩推荐", "\n编辑：王某\n审核：刘某"} {
		a := Article{
			Original: body + tail,
		}
		extract(&a)
		if a.Cleaned != body || a.Original != body+tail {
			t.Errorf("清洗结果 %q", a.Cleaned)
		}
	}
}

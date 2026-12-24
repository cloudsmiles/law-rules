package main

import "testing"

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

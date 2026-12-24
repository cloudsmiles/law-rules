package main

import "testing"

func TestReadingRebuild(t *testing.T) {
	const body = "基本案情\n一审：驳回诉请"
	a := Article{
		Original: body + "\n精彩推荐\n▲点击文字查看精彩推荐\n中山中院编辑部\n一审：\n朱静漪\n来源：《\n人民司法\n》\n- END -\n点击“阅读原文”\n领取\n积分兑换礼品",
		Revision: 1,
	}
	a.Cleaned = a.Original
	before := a
	if !rebuildReading(&a) || a.Cleaned != body || a.Formatted != "## 基本案情\n一审：驳回诉请" || rebuildReading(&a) {
		t.Fatalf("重建不正确 %q %q", a.Cleaned, a.Formatted)
	}
	before.Reviewed = true
	if rebuildReading(&before) {
		t.Fatal("不能覆盖已审核文章")
	}
	before.Reviewed = false
	before.Revision = 2
	if rebuildReading(&before) {
		t.Fatal("不能覆盖修订版")
	}
}

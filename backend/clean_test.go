package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChannelFooter(t *testing.T) {
	const keep = "法院认为\n审判长 王某\n书记员 陈某\n入库编号：2024-17-5-203-060"
	for name, tail := range map[string]string{
		"广东省高级人民法院": "\n点击图片查看全部案例\n来源：最高人民法院\n审核：黄慧辰\n编校：余淑娴\n采写：陈虹伶 王\n美玲\n图片：摄图网",
		"山东高法":      "\n▼\n更多信息，长按|扫描二维码\n关注\n©山东高法",
		"人民法院报":     "\n来源\n天平阳光客户端\n记者\n周蕤\n通讯员\n钟亚兰\n编辑\n周蕤",
		"上海一中法院":    "\n文：李蕾 李欣泽\n图：方君仪",
		"最高人民法院":    "\n来源\n最高人民法院新闻局\n编辑\n周蕤",
		"最高裁判研究":    "",
	} {
		a := Article{
			Author:   name,
			Original: keep + tail,
		}
		extract(&a)
		if a.Cleaned != keep || a.Original != keep+tail {
			t.Errorf("%s: %q", name, a.Cleaned)
		}
	}
}

func TestAdminCleanOnly(t *testing.T) {
	t.Setenv("LAW_PUBLIC_ACCESS", "1")
	for _, action := range []string{"cleanApply", "checkCourt"} {
		req := httptest.NewRequest("POST", "/api/"+action, strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		result := httptest.NewRecorder()
		handler("not-a-real-password")(result, req)
		if result.Code != 401 {
			t.Errorf("%s: %d", action, result.Code)
		}
	}
}

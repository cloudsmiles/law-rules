package main

import (
	"os"
	"testing"
)

func TestLive(t *testing.T) {
	if os.Getenv("LIVE_WECHAT") != "1" {
		t.Skip("仅显式启用时请求一次公开样例")
	}
	a, raw, final, reason := download("https://mp.weixin.qq.com/s/NRNSA48fAUXDua-I8oKHBA")
	t.Logf("响应 %d 字节，正文 %d 字节，标题 %s，状态 %s", len(raw), len(a.Original), a.Title, reason)
	if final == "" || (reason != "" && reason != "访问验证") {
		t.Fatal(reason)
	}
}

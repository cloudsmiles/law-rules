package main

import (
	"regexp"
	"strings"
)

var footerCredit = regexp.MustCompile(`^(?:来源|记者|通讯员|编辑|责任编辑|联系电话|电子邮箱|新媒体编辑|审核|编校|采写|图片|出品|统筹|文案|特邀专家|策划|摄影|图|文|值班编辑)(?:[：:].{0,45})?$`)
var creditValue = regexp.MustCompile(`^[\p{Han}0-9a-zA-Z·@.（）()、-]{1,28}$`)

func trimAccountFooter(author string, lines []string) []string {
	if author == "山东高法" && len(lines) > 4 && strings.Join(lines[len(lines)-4:], "") == "▼更多信息，长按|扫描二维码关注©山东高法" {
		lines = lines[:len(lines)-4]
	}
	switch author {
	case "广东省高级人民法院", "人民法院报", "最高人民法院", "上海一中法院":
		credits := 0
		for i := len(lines) - 1; i > 0 && i >= len(lines)-28; i-- {
			s := strings.Join(strings.Fields(lines[i]), "")
			if legalSection.MatchString(s) || strings.ContainsAny(s, "。；！？") {
				break
			}
			if !footerCredit.MatchString(s) {
				if !creditValue.MatchString(s) {
					break
				}
				continue
			}
			credits++
			if credits >= 2 && (strings.HasPrefix(s, "来源") || author == "上海一中法院" && strings.HasPrefix(s, "文：")) {
				if i > 1 && lines[i-1] == "点击图片查看全部案例" {
					i--
				}
				lines = lines[:i]
				break
			}
		}
	}
	return trimWechatFooter(lines)
}

var footerMarker = regexp.MustCompile(`^(?:[▲▼△▽👉·-]*(?:精彩推荐|往期推荐|精彩回顾|往期回顾|猜你喜欢|点击文字查看精彩推荐)|[-—·]*(?i:END)[-—·]*|点击[“”「」"]?阅读原文[“”「」"]?(?:领取|查看详情)?|积分兑换礼品|.{1,12}编辑部|(?:责任编辑|编辑|校对|审签|供稿|审核|通讯员|责编|策划|编审|美编)[：:][\p{Han}、·]{2,24}|点赞[、，]?在看[、，]?分享[！!]?)$`)
var footerStage = regexp.MustCompile(`^[一二三]审[：:][\p{Han}·]{2,4}$`)
var footerSource = regexp.MustCompile(`^(?:来源|转自|原载)[：:][^。！？；]{1,60}$`)
var sourceName = regexp.MustCompile(`^.{1,25}(?:法院|报|公众号|检察院|新闻网)$`)
var deskCredit = regexp.MustCompile(`^(?:值班编辑|文|撰稿|执行编辑|文字|审核人)[：:][\p{Han}、·]{2,12}$`)

// 从末尾向前匹配，审级署名必须紧邻编辑部，不能把判决结果当作姓名。
func trimWechatFooter(lines []string) []string {
	compact := func(s string) string {
		return strings.Join(strings.Fields(s), "")
	}
	end := len(lines)
	// 推荐区可能夹杂标题、换行姓名和拆开的来源。只接受靠近末尾的成对导航标识。
	for i := len(lines) - 1; i > 0 && i >= len(lines)-25; i-- {
		s := compact(lines[i])
		if !strings.HasSuffix(s, "▲点击文字查看精彩推荐") {
			continue
		}
		if i+1 >= len(lines) {
			continue
		}
		next := compact(lines[i+1])
		if !strings.HasSuffix(next, "编辑部") && !footerStage.MatchString(next) &&
			!footerMarker.MatchString(next) && !footerSource.MatchString(next) &&
			!strings.HasPrefix(next, "本文转自") {
			continue
		}
		if !footerMarker.MatchString(compact(lines[len(lines)-1])) {
			continue
		}
		safe := true
		for _, line := range lines[i+1:] {
			if strings.ContainsAny(line, "。！？；") || legalSection.MatchString(compact(line)) {
				safe = false
				break
			}
		}
		if !safe {
			continue
		}
		if s == "▲点击文字查看精彩推荐" && compact(lines[i-1]) == "精彩推荐" && i > 1 {
			end = i - 1
		} else if strings.HasPrefix(s, "图片精彩推荐") || strings.HasPrefix(s, "精彩推荐") {
			end = i
		}
		break
	}
	for end > 1 {
		s := compact(lines[end-1])
		if strings.HasSuffix(s, "编辑部") {
			break
		}
		switch {
		case footerMarker.MatchString(s), deskCredit.MatchString(s), footerSource.MatchString(s) && end < len(lines):
			end--
		case footerStage.MatchString(s):
			i := end - 1
			for i > 0 && footerStage.MatchString(compact(lines[i])) {
				i--
			}
			if i == 0 || !strings.HasSuffix(compact(lines[i]), "编辑部") {
				return lines[:end]
			}
			end = i
		case end < len(lines) && sourceName.MatchString(s):
			i := end - 1
			for i > 0 && sourceName.MatchString(compact(lines[i])) {
				i--
			}
			if i == 0 || strings.TrimRight(compact(lines[i]), "：:") != "来源" {
				return lines[:end]
			}
			end = i
		default:
			return lines[:end]
		}
	}
	return lines[:end]
}

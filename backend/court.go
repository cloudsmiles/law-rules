package main

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// 不将“人民法院”“某区法院”、法条标题和发布单位当作审理法院。
// 专门法院不一定以“人民法院”结尾，保留原文用名。
var courtCandidate = regexp.MustCompile(`(?m)(?:^|[，。；：、（）\s]|向|由|移送|诉至|经|提交至|提请|所在地的|住所地的)(最高人民法院|[\p{Han}]{2,24}?(?:人民法院|(?:铁路运输|海事|知识产权|金融|互联网|军事|林区|森林|矿区|垦区|环境资源|破产)(?:中级|高级)?法院))(经审理|经审查|审理|执行裁定|立案执行|在执行程序中|经调查|依法|作出|判决|审查|裁定|受理|一审|二审|再审|认为|于|对|结合|驳回|决定|准许|提起|申请|诉讼|管辖|[（(，：。\s]|$)`)
var siteName = regexp.MustCompile(`(?:省|市|区|县|旗|州|盟|高级|中级|基层|新区|新城|开发区|自治区|自由贸易试验区)$|^(?:北京|天津|上海|重庆|[\p{Han}]{2,7}(?:省|自治区))[\p{Han}]{2,12}$`)
var suspect = regexp.MustCompile(`限于|平台|服务对象|包括|涉及|所在地|分别|联系|通过|提出|申请|经审|人民法院|原告|被告|公司|依法|上述|当地|本案|移送|提交|诉至|提起|提请|决定|执行|判决|上诉|裁定|某|程序|人民检察院|原审|基层|两地|一审|二审|辖区|相关|各级|其他|指定|受理|审理|负责|调解|管辖|案件|^该|^其|^在|^与|^后|^本|^对|^经|^被|^当|^若|^遂|^为|^区$`)

func inferredCourt(part string) string {
	best, score := "", 0
	for _, m := range courtCandidate.FindAllStringSubmatch(part, -1) {
		name, action := strings.TrimPrefix(m[1], "原"), m[2]
		for _, prefix := range []string{"住所地的", "所在地的", "诉至", "移送", "提请", "提交至", "由", "向"} {
			if _, tail, ok := strings.Cut(name, prefix); ok && utf8.RuneCountInString(tail) >= 6 && (prefix != "由" || !strings.Contains(name, "自由贸易")) {
				name = tail
			}
		}
		if name != "最高人民法院" {
			base, ordinary := strings.CutSuffix(name, "人民法院")
			if ordinary && (utf8.RuneCountInString(base) < 3 || !siteName.MatchString(base)) {
				continue
			}
			if suspect.MatchString(base) {
				continue
			}
		}
		weight := 2
		switch action {
		case "一审":
			weight = 6
		case "经审理", "经审查", "执行裁定", "立案执行", "在执行程序中", "判决", "审理", "认为", "裁定", "作出", "结合", "受理", "准许":
			weight = 5
		case "二审", "再审", "驳回":
			weight = 1
		case "依法", "决定", "管辖":
			weight = 4
		case "", "（", "(", "，", "：", "。", "\n", " ":
			if name == "最高人民法院" {
				continue
			}
			weight = 1
		}
		if strings.HasSuffix(name, best) && best != "" {
			best = name
		}
		if weight > score {
			score, best = weight, name
		}
	}
	return best
}

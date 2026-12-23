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
	{"中华人民共和国食品安全法", "https://www.beijing.gov.cn/zhengce/zhengcefagui/qtwj/202603/t20260325_4565776.html", "北京市人民政府", "2025 年修正", 154, "2025年9月12日", "第一百五十四条", 1},
	{"最高人民法院关于审理食品安全民事纠纷案件适用法律若干问题的解释（一）", "https://www.court.gov.cn/zixun/xiangqing/278191.html", "最高人民法院", "2020 年公布", 14, "法释〔2020〕14号", "第十四条", 1},
	{"中华人民共和国婚姻法", "https://mzj.sh.gov.cn/MZ_zhuzhan255_0-2-8-15-55-239/20200629/MZ_zhuzhan255_7813.html", "上海市民政局", "2001 年修正 · 已废止", 51, "2001年4月28日", "第五十一条", 1},
	{"最高人民法院关于民事执行中变更、追加当事人若干问题的规定", "https://www.court.gov.cn/fabu/xiangqing/282661.html", "最高人民法院", "2020 年修正", 35, "为正确处理民事执行中变更、追加当事人问题", "第三十五条", 1},
	{"最高人民法院关于在审判工作中促进提质增效 推动实质性化解矛盾纠纷的指导意见", "https://www.court.gov.cn/zixun/xiangqing/451431.html", "最高人民法院", "2024 年印发", 17, "法发〔2024〕16号", "第十七条", 1},
	{"中华人民共和国海商法（1992年通过）", "https://policy.mofcom.gov.cn/claw/clawContent.shtml?id=11091", "商务部全球法规网", "1992 年通过 · 历史版本", 278, "1992年11月7日", "第二百七十八条", 1},
	{"中华人民共和国海商法", "https://sfj.gz.gov.cn/ztlm/gzsswflfw/xwzx/qt/content/mpost_10518518.html", "广州市司法局", "2025 年修订", 310, "2025年10月28日", "第三百一十条", 1},
	{"最高人民法院、最高人民检察院、公安部关于依法惩治网络暴力违法犯罪的指导意见", "https://www.court.gov.cn/zixun/xiangqing/412992.html", "最高人民法院", "2023 年印发", 20, "法发〔2023〕14号", "20.", 1},
	{"最高人民法院关于审理编造、故意传播虚假恐怖信息刑事案件适用法律若干问题的解释", "https://www.court.gov.cn/zixun/xiangqing/5723.html", "最高人民法院", "2013 年公布", 6, "2013年9月16日", "第六条", 1},
	{"中华人民共和国律师法（2017年修正）", "https://www.beijing.gov.cn/zhengce/zhengcefagui/qtwj/202008/t20200803_1970637.html", "北京市人民政府", "2017 年修正 · 案例引用版本", 60, "2017年9月1日", "第六十条", 1},
	{"中华人民共和国律师法", "https://sfj.beijing.gov.cn/sfj/zwgk/2024zcwj/744120751/fl91/744123073/", "北京市司法局", "2026 年修正", 65, "2026年8月28日", "第六十五条", 1},
	{"中华全国律师协会律师业务推广行为规则（试行）", "https://www.njslawyers.org/info/eebcbc426eba40389123cbeae8f0fb35", "南京市律师协会", "试行 · 2022 年转载", 20, "2022-12-02", "第二十条", 1},
	{"律师和律师事务所违法行为处罚办法", "https://www.beijing.gov.cn/zhengce/zhengcefagui/qtwj/201912/t20191218_1256869.html", "北京市人民政府", "2010 年公布", 50, "2010年4月8日", "第五十条", 1},
	{"最高人民法院、司法部关于规范法官和律师相互关系维护司法公正的若干规定", "https://www.court.gov.cn/zixun/xiangqing/1136.html", "最高人民法院", "2004 年印发", 17, "法发（2004）9号", "第十七条", 1},
	{"最高人民法院、最高人民检察院关于办理侵犯公民个人信息刑事案件适用法律若干问题的解释", "https://www.court.gov.cn/zixun/xiangqing/43942.html", "最高人民法院", "2017 年公布", 13, "2017年3月20日", "第十三条", 1},
	{"最高人民法院关于适用〈中华人民共和国行政诉讼法〉的解释", "https://www.court.gov.cn/zixun/xiangqing/80342.html", "最高人民法院", "2018 年公布", 163, "2017年11月13日", "第一百六十三条", 1},
	{"中华人民共和国行政强制法", "https://www.samr.gov.cn/fgs/zcfg/art/2023/art_3dacc237ebea4f4083529f4b20141266.html", "国家市场监督管理总局", "2011 年通过", 71, "2011年6月30日", "第七十一条", 1},
	{"中华人民共和国保险法", "https://www.samr.gov.cn/zw/zfxxgk/fdzdgknr/bgt/art/2023/art_4c715a53f3d4402c89f62ae77809f638.html", "国家市场监督管理总局", "2015 年修正", 185, "2015年4月24日", "第一百八十五条", 1},
	{"最高人民法院关于审理道路交通事故损害赔偿案件适用法律若干问题的解释", "https://www.court.gov.cn/zixun/xiangqing/282621.html", "最高人民法院", "2020 年修正", 26, "关于审理道路交通事故损害赔偿案件适用法律", "第二十六条", 1},
	{"最高人民法院关于审理道路交通事故损害赔偿案件适用法律若干问题的解释（二）", "https://www.court.gov.cn/fabu/xiangqing/499051.html", "最高人民法院", "2026 年公布", 12, "2025年12月23日", "第十二条", 2},
	{"上市公司股东、董监高减持股份的若干规定", "https://www.csrc.gov.cn/csrc/c101833/c1021890/1021890/files/%E9%99%84%E4%BB%B6%EF%BC%9A%E3%80%8A%E4%B8%8A%E5%B8%82%E5%85%AC%E5%8F%B8%E8%82%A1%E4%B8%9C%E3%80%81%E8%91%A3%E7%9B%91%E9%AB%98%E5%87%8F%E6%8C%81%E8%82%A1%E4%BB%BD%E7%9A%84%E8%8B%A5%E5%B9%B2%E8%A7%84%E5%AE%9A%E3%80%8B.pdf", "中国证监会", "2017 年 · 已废止（历史版本）", 19, "上市公司股东、董监高减持股份的若干规定", "第十九条", 1},
	{"证券公司融资融券业务管理办法", "https://www.csrc.gov.cn/csrc/c106256/c1654005/1654005/files/348d63279bf04b8cb224718d26a4f73c.pdf", "中国证监会", "2015 年公布", 53, "证券公司融资融券业务管理办法", "第五十三条", 1},
	{"中华人民共和国劳动法", "https://www.samr.gov.cn/zw/zfxxgk/fdzdgknr/bgt/art/2023/art_d9aa750028b14b99a776cb93726a360d.html", "国家市场监督管理总局", "2018 年修正", 107, "2018年12月29日", "第一百零七条", 1},
	{"中华人民共和国民营经济促进法", "https://www.samr.gov.cn/zw/zfxxgk/fdzdgknr/bgt/art/2026/art_6bcebfe258864b21a44e1f7170c594a2.html", "国家市场监督管理总局", "2025 年通过", 78, "2025年4月30日", "第七十八条", 1},
	{"公安机关办理行政案件程序规定", "https://jtgl.beijing.gov.cn/jgj/jgxx/flfg/gabgz/744068792/index.html", "北京市公安局公安交通管理局", "2020 年修正", 266, "2020年8月6日", "第二百六十六条", 1},
	{"中华人民共和国反不正当竞争法", "https://www.samr.gov.cn/zw/zfxxgk/fdzdgknr/fgs/art/2023/art_3737890d856a4e44a8ea07c50c90c116.html", "国家市场监督管理总局", "2025 年修订", 41, "2025年6月27日", "第四十一条", 1},
	{"工伤保险条例", "https://www.court.gov.cn/shenpan/xiangqing/2182.html", "最高人民法院", "2010 年修订", 67, "2010年12月20日", "第六十七条", 1},
	{"最高人民法院关于人民法院民事执行中查封、扣押、冻结财产的规定", "https://www.court.gov.cn/fabu/xiangqing/282661.html", "最高人民法院", "2020 年修正", 30, "关于人民法院民事执行中查封、扣押、冻结财产的规定", "第三十条", 1},
	{"最高人民法院关于在执行工作中进一步强化善意文明执行理念的意见", "https://www.court.gov.cn/fabu/xiangqing/213921.html", "最高人民法院", "2019 年印发", 22, "法发〔2019〕35号", "22.", 1},
	{"最高人民法院关于审理民间借贷案件适用法律若干问题的规定", "https://cicc.court.gov.cn/html/1/380/385/12844.html", "最高人民法院国际商事法庭", "2020 年第二次修正", 31, "2020年12月23日", "第三十一条", 3},
	{"最高人民法院关于适用〈中华人民共和国民事诉讼法〉的解释", "https://cicc.court.gov.cn/html/1/218/62/84/12829.html", "最高人民法院国际商事法庭", "2022 年修正", 550, "2022年3月22日", "第五百五十条", 1},
	{"最高人民法院关于适用〈中华人民共和国民法典〉有关担保制度的解释", "https://www.court.gov.cn/zixun/xiangqing/282721.html", "最高人民法院", "2020 年公布", 71, "2020年12月25日", "第七十一条", 1},
	{"中华人民共和国治安管理处罚法", "https://www.spp.gov.cn/spp/tt/202506/t20250627_699858.shtml", "最高人民检察院", "2025 年修订", 144, "2025年6月27日", "第一百四十四条", 1},
	{"网络交易监督管理办法", "https://www.samr.gov.cn/zw/zfxxgk/fdzdgknr/fgs/art/2025/art_4b47c79b8d994a42bba4835997688faa.html", "国家市场监督管理总局", "2025 年修正", 56, "2025年3月18日", "第五十六条", 1},
	{"中华人民共和国道路交通安全法", "https://fgw.sh.gov.cn/ys-gjmy-1.2.1.3.1/20240314/00df5820e73a403eb5b0baa6ac0ed761.html", "上海市发展和改革委员会", "2021 年修正", 124, "2021年4月29日", "第一百二十四条", 1},
	{"道路交通安全违法行为处理程序规定", "https://public.zhengzhou.gov.cn/16AAB/3315273.jhtml", "郑州市人民政府", "2020 年修正", 83, "2020年2月12日", "第八十三条", 1},
	{"最高人民法院、最高人民检察院、公安部、中国证券监督管理委员会关于查询、冻结、扣划证券和证券交易结算资金有关问题的通知", "https://www.court.gov.cn/zixun/xiangqing/717.html", "最高人民法院", "2008 年印发", 18, "法发〔2008〕4号", "十八、", 1},
	{"最高人民法院关于审理劳动争议案件适用法律问题的解释（一）", "https://www.court.gov.cn/zixun/xiangqing/282121.html", "最高人民法院", "2020 年公布", 54, "2020年12月25日", "第五十四条", 1},
	{"企业实施竞业限制合规指引", "https://app.www.gov.cn/govdata/gov/202509/13/536638/article.html", "中国政府网", "2025 年印发", 25, "2025年9月4日", "第二十五条", 1},
	{"上市公司股东减持股份管理暂行办法", "https://www.moj.gov.cn/pub/sfbgw/flfggz/flfggzbmgz/202412/t20241218_511379.html", "司法部", "2024 年公布版本", 31, "2024年5月23日", "第三十一条", 1},
	{"中华人民共和国产品质量法", "https://www.samr.gov.cn/zfjcj/tzgg/art/2023/art_579118cd202a45fba28b7edfd9f6fd72.html", "国家市场监督管理总局", "2018 年修正", 74, "2018年12月29日", "第七十四条", 1},
	{"中华人民共和国反家庭暴力法", "https://www.spp.gov.cn/zdgz/201512/t20151228_109929.shtml", "最高人民检察院", "2015 年通过", 38, "2015年12月27日", "第三十八条", 1},
	{"中华人民共和国未成年人保护法", "https://www.samr.gov.cn/zw/zfxxgk/fdzdgknr/bgt/art/2023/art_54358c05e57642ab895176413f7cd4d7.html", "国家市场监督管理总局", "2024 年修正", 132, "2024年4月26日", "第一百三十二条", 1},
	{"中华人民共和国认证认可条例", "https://www.samr.gov.cn/zw/zfxxgk/fdzdgknr/fgs/art/2023/art_9e244785b9504a18b77147247a21e2bd.html", "国家市场监督管理总局", "2023 年修订", 77, "2023年7月20日", "第七十七条", 1},
	{"强制性产品认证管理规定", "https://www.samr.gov.cn/zw/zfxxgk/fdzdgknr/fgs/art/2023/art_1fb2082e0cca45cbb8e70b4a33e15e99.html", "国家市场监督管理总局", "2022 年修订", 62, "2022年9月29日", "第六十二条", 1},
	{"最高人民法院关于适用〈中华人民共和国民法典〉婚姻家庭编的解释（一）", "https://www.court.gov.cn/zixun/xiangqing/282071.html", "最高人民法院", "2020 年公布", 91, "2020年12月25日", "第九十一条", 1},
	{"承认及执行外国仲裁裁决公约", "https://cicc.court.gov.cn/html/1/380/385/12731.html", "最高人民法院国际商事法庭", "1958 年 · 纽约公约", 16, "1958年6月10日", "第十六条", 2},
	{"最高人民法院关于人民法院立案、审判与执行工作协调运行的意见", "https://www.court.gov.cn/fabu/xiangqing/100782.html", "最高人民法院", "2018 年印发", 23, "法发〔2018〕9号", "23.", 1},
	{"最高人民法院关于依法制裁规避执行行为的若干意见", "https://www.court.gov.cn/shenpan/xiangqing/3058.html", "最高人民法院", "2011 年印发", 24, "法〔2011〕195号", "24.", 1},
	{"最高人民法院关于执行权合理配置和科学运行的若干意见", "https://www.court.gov.cn/shenpan/xiangqing/3423.html", "最高人民法院", "2011 年印发", 33, "法发（2011）15号", "33、", 1},
	{"人民法院审理植物新品种案件技术事实查明工作指引", "https://www.court.gov.cn/zixun/xiangqing/502391.html", "最高人民法院", "2026 年印发", 40, "为进一步规范人民法院审理植物新品种权", "40.", 1},
	{"中华人民共和国劳动合同法", "https://fgk.chinatax.gov.cn/zcfgk/c100009/c5193025/content.html", "国家税务总局", "2012 年修正", 98, "2012年12月28日", "第九十八条", 1},
	{"国务院办公厅转发人事部关于在事业单位试行人员聘用制度意见的通知", "https://www.moe.gov.cn/jyb_xxgk/xxgk/neirong/fenlei/sxml_jsgz/jsgz_xzgl/xzgl_zgks/201303/t20130315_148715.html", "教育部", "2002 年 · 所附意见", 9, "二○○二年七月三日", "九、", 3},
	{"事业单位人事管理条例", "https://www.mee.gov.cn/zcwj/gwywj/202001/t20200114_759307.shtml", "生态环境部", "2014 年公布", 44, "2014年4月25日", "第四十四条", 1},
	{"商业特许经营管理条例", "https://www.samr.gov.cn/zw/zfxxgk/fdzdgknr/bgt/art/2023/art_50c8e28de6584adeb6dd5e96e1c29359.html", "国家市场监督管理总局", "2007 年公布", 34, "2007年1月31日", "第三十四条", 1},
	{"中华人民共和国电子商务法", "https://www.samr.gov.cn/zw/zfxxgk/fdzdgknr/fgs/art/2023/art_14453aa523094819aa8f1d4530ce3cc4.html", "国家市场监督管理总局", "2018 年通过", 89, "2018年8月31日", "第八十九条", 1},
	{"中华人民共和国合同法", "https://www.audit.gov.cn/n7/n34/n58/c109664/content.html", "审计署", "1999 年通过 · 已废止（历史版本）", 428, "1999年3月15日", "第四百二十八条", 1},
	{"中华人民共和国消费者权益保护法", "https://www.samr.gov.cn/zt/ndzt/2019n/bjspjsqjxcjwljxyjsckpxc/zcfg/art/2023/art_5004b2b0f4154c76acfca499fe9c737a.html", "国家市场监督管理总局", "2013 年修正", 63, "2013年10月25日", "第六十三条", 1},
	{"中华人民共和国行政处罚法", "https://www.miit.gov.cn/zwgk/zcwj/flfg/art/2022/art_76d37c09bd594d67b80ec2aa6fababcc.html", "工业和信息化部", "2021 年修订", 86, "2021年1月22日", "第八十六条", 1},
	{"中华人民共和国企业破产法", "https://guangdong.chinatax.gov.cn/gdsw/zjfg/2025-12/31/content_3cb3e3a046a34dcf8552f9f545509887.shtml", "广东省税务局", "2006 年通过", 136, "2006年8月27日", "第一百三十六条", 1},
	{"中华人民共和国反外国制裁法", "https://www.spp.gov.cn/spp/zdgz/202106/t20210610_521251.shtml", "最高人民检察院", "2021 年通过", 16, "2021年6月10日", "第十六条", 1},
	{"最高人民法院关于内地与香港特别行政区相互执行仲裁裁决的安排", "https://www.court.gov.cn/shenpan/xiangqing/108.html", "最高人民法院", "2000 年原文 · 请结合 2020 年补充安排阅读", 11, "1999年6月18日", "十一、", 1},
	{"最高人民法院关于内地与香港特别行政区相互执行仲裁裁决的补充安排", "https://www.court.gov.cn/zixun/xiangqing/275301.html", "最高人民法院", "2020 年公布", 5, "2020年11月9日", "五、", 1},
	{"中华人民共和国涉外民事关系法律适用法", "https://cicc.court.gov.cn/html/1/218/62/83/442.html", "最高人民法院国际商事法庭", "2010 年通过", 52, "2010年10月28日", "第五十二条", 1},
	{"住宅室内装饰装修管理办法", "https://www.mohurd.gov.cn/gongkai/zhengce/gzk/art/2022/art_17337_763893.html", "住房和城乡建设部", "2011 年修正", 48, "2011年1月26日", "第四十八条", 1},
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

var decimalItem = regexp.MustCompile(`^[0-9]+[.、．]`)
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
	if decimalItem.MatchString(src.last) {
		numberPattern = decimalItem
	} else if strings.HasSuffix(src.last, "、") {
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
		if (chapterNo.MatchString(line) || (numberPattern == decimalItem || strings.Contains(src.Name, "婚姻家庭编") || strings.Contains(src.Name, "民事诉讼法〉的解释") || strings.Contains(src.Name, "行政诉讼法〉的解释") || strings.Contains(src.Name, "道路交通事故损害赔偿") || strings.Contains(src.Name, "有关担保制度的解释")) && opinionItem.MatchString(line)) && len([]rune(line)) < 85 {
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
	if len(result) != src.Total || (result[0].No != "第一条" && result[0].No != "一、" && standardNumber(result[0].No) != "第一条") || result[len(result)-1].No != src.last {
		return nil, fmt.Errorf("条数不符 %d/%d", len(result), src.Total)
	}
	main, extra := 0, 0
	for _, c := range result {
		want := ""
		switch {
		case decimalItem.MatchString(c.No):
			main++
			want = fmt.Sprint(main) + string([]rune(c.No)[len([]rune(c.No))-1])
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
func (p publication) key() string { return hash("law-v3" + p.Name + "\n" + p.URL + "\n" + p.Edition) }

// v2 曾用一个发布页存多份解释。只有原先收录的版本可以沿用原缓存。
func migrateStatuteCache() {
	known := map[string]bool{}
	for _, row := range rows(db, "SELECT cache_key FROM statute_checks UNION SELECT cache_key FROM statute_cache") {
		known[row["cache_key"]] = true
	}
	for _, p := range publications {
		old := hash("law-v2" + p.URL + p.Edition)
		if !known[old] {
			continue
		}
		if p.Name == "最高人民法院关于审理道路交通事故损害赔偿案件适用法律若干问题的解释" {
			continue
		}
		exec(db, "UPDATE IGNORE statute_cache SET cache_key=? WHERE cache_key=?", p.key(), old)
		exec(db, "UPDATE IGNORE statute_checks SET cache_key=? WHERE cache_key=?", p.key(), old)
	}
}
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
	name = standardName(name)
	for _, src := range publications {
		if src.Name != name {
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
		if pin := pdfDigest[src.Name]; pin != "" && e == nil {
			if hash(raw) != pin {
				e = fmt.Errorf("官方 PDF 已变化，需核对版本")
			} else if len(rows(db, "SELECT 1 FROM statute_cache WHERE cache_key=?", key)) == 0 {
				e = fmt.Errorf("请先导入校对过的 PDF 条文")
			}
		} else if e == nil {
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

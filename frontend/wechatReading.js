// 老版微信采集器把每个文字控件保存成了一行。仅重排阅读版，保留原文字序和标点。
export function useWechatLayout(article) {
  if (!/^https:\/\/mp\.weixin\.qq\.com\/s(?:\/|\?)/.test(article.URL) || article.Reviewed) return false
  // 旧版批量整理会移除尾注并提高版本号。经人工改写或自行分段的正文优先采用存储版。
  if (article.Revision>1 && article.Cleaned && article.Original) {
    const original=article.Original.replace(/\s/g,'')
    const current=article.Cleaned.replace(/\s/g,'')
    if (!original.includes(current)) return false
    if (original===current && article.Original.split('\n').length>article.Cleaned.split('\n').length*1.5) return false
  }
  return true
}

export function markElement(blocks,mark,reformatted) {
  const saved=blocks[mark.i]
  if (saved?.textContent.includes(mark.quote) || !reformatted || !mark.quote) return saved
  // 段号可能因控件合并而改变。只有摘录在全文中唯一时才按原句找回。
  const matching=blocks.filter(b=>b.textContent.includes(mark.quote))
  if (matching.length===1 && matching[0].textContent.indexOf(mark.quote)===matching[0].textContent.lastIndexOf(mark.quote))
    return matching[0]
}

const number = /^(?:[0-9]{1,3}|[一二三四五六七八九十百]+)[.．、]?$/
const caseNumber = /^(?:案例|典型案例|指导案例|参考案例)[一二三四五六七八九十百零〇\d]+号?$/
const topic = /^(?:案情|案号|案由|基本案情|基本情况|案情简介|案情介绍|案情回顾|案情摘要|案件详情|案件基本情况|案件事实|案件经过|案件背景|案件评析|案情提要|裁判(?:理由|结果|观点|规则|要旨|摘要|解析|分析|要点|文书)|审理(?:情况|经过|结果|思路)|审判结果|争议焦点|焦点评析|争议问题|处理结果|执行情况|执行过程|执行结果|典型意义|典型价值|案例(?:意义|评析|分析|点评|解读|简介)|法院(?:审理|认为|判决|提醒|提示|说法)|法官(?:说法|释法|提示|提醒|解读|点评|寄语)|法律(?:规定|依据|分析|解读|适用)|法条(?:链接|速递|指引)|相关(?:法条|法规|法律|规定|条文)|普法课堂|实务要点|答疑意见|问题解答|问题解读|法答网|编者按|目录|前言|引言|结语|导语|正文|注释|参考文献|附录|附件|摘要|关键词)$/
const end = /[。！？!?；;…][”’」』）》】)]*$/
const punctuation = /^[，。！？：；、,.:;!?）)》”’」』】%％]/
const source = /^(?:来源|作者|撰稿|记者|文案|供稿|编辑|责任编辑|审核|校对|编校|签发|出品|编审|值班编辑|通讯员|咨询人|答疑专家|联系电话|电子邮箱|本文转自|图片)(?:\s*[：:|｜]|$)/
const stage = /^(?:一审|二审|再审|原审|执行|再审审查|一审重审|重审)[：:]/
const bullet = /^(?:[（(][一二三四五六七八九十百\d]{1,4}[）)]|[一二三四五六七八九十百]+、|[0-9]{1,3}[、.．](?!\d)|\[\d{1,3}\]|[①-⑳●▪◆►➣▸]|[问答QA][：:])/
const law = /^第[零〇一二三四五六七八九十百千万\d]+条(?:之[零〇一二三四五六七八九十百千万\d]+)?/
const compact = s => s.replace(/[\s\u200b\ufeff]/g,'')
const label = s => {
  const value=compact(s).replace(/^(?:[一二三四五六七八九十百\d]+[、.．]|[（(][一二三四五六七八九十\d]+[）)])/,'').replace(/[：:]$/,'')
  return topic.test(value) || /^(?:诉讼过程|审理经过|案件基本事实|诉讼请求|事实和理由|判决结果|诉辩意见|事实认定|争议要点|参考法条|法条原文|法律链接|案件启示|法官手记)$/.test(value)
}

function heading(s) {
  const title=compact(s)
  if (caseNumber.test(title)) return 'case'
  if (label(s) || /^【[^【】。；]{2,22}】[：:]?$/.test(title)) return 'section'
  if (title.length<=56 && !/[。；！]/.test(title)) {
    if (/^(?:一审|二审|再审)(?:判决|裁判|结果|法院)[：:]/.test(title)) return 'section'
    if (/^[一二三四五六七八九十]+、.{2,}$/.test(title)) return 'section'
    if (/^[（(][一二三四五六七八九十]+[）)].{2,}$/.test(title)) return 'h4'
  }
}

// 只在能确认后面确实跟着小标题时，才把单独的序号当标题序号。日期中的 3、12 等仍归正文。
function headingAt(rows, i) {
  let text=''
  const first=compact(rows[i].text)
  for (let j=i;j<rows.length && j<i+9 && text.length<32;j++) {
    if (rows[j].styled) break
    text+=rows[j].text
    const joined=compact(text)
    if (j>i && (label(text) || /^【[^【】。；]{2,22}】[：:]?$/.test(joined)
        || (first.endsWith('案例') && caseNumber.test(joined)))) {
      return {text:joined,kind:heading(joined),last:j}
    }
    if (j===i && (heading(text) || first.length>10)) break
  }
}

function numberedTitle(rows,i) {
  const first=rows[i].text
  const part=/^part\.?$/i.test(first)
  const num=part ? rows[i+1]?.text : first
  if (!num || !number.test(num) || (part && rows[i+1].styled)) return
  const start=i+(part ? 2 : 1)
  const sequence=part ? first+' '+num : num
  let title=''
  for (let j=start;j<rows.length && j<start+7;j++) {
    const {text,styled}=rows[j]
    if (styled || /^(?:年|月|日|元|万|亿|%|％|条|款|号|件)/.test(text)) return
    title+=text
    if (title.length>78 || /[。；！]/.test(title)) return
    const next=rows[j+1]?.text || ''
    if (label(title) || /^【[^】]{2,18}】$/.test(title))
      return {text:sequence+'　'+title,kind:'section',last:j}
    if (title.length>3 && (/^——/.test(next) || label(next) || /^【(?:基本|案情|裁判)/.test(next)))
      return {text:sequence+'　'+title,kind:'case',last:j}
  }
}

function hardLine(text) {
  return source.test(text) || stage.test(text) ||
    /^(?:https?:\/\/\S+|[-_]{2,}|[▼▲↓👆]+|©.*|.{1,22}编辑部|精彩推荐|最高人民法院\s*(?:最高人民检察院)?|\d{4}年\d{1,2}月\d{1,2}日|法[释发]〔\d{4}〕\d+号)$/.test(text)
}

// 案例号既可能是独立标题，也可能是段内的“案例一、案例二均……”。
function caseTitle(rows,i,text) {
  const following=rows[i+1]?.text || ''
  if (/^(?:[、，。；和及]|是|的|中[，、]|均|通过|明确|创新|依法|则|以|与|对于)/.test(following) ||
      (following.length>40 && end.test(following))) return
  let suffix=''
  for (let j=i+1;j<rows.length && j<i+9;j++) {
    const item=rows[j].text
    if (rows[j].styled || heading(item) || hardLine(item) || /^——/.test(item)) break
    suffix+=item
    if (suffix.length>115 || /[。；！？]/.test(suffix)) break
    const next=rows[j+1]?.text || ''
    if (suffix.length>2 && (heading(next) || /^——/.test(next) || stage.test(next))) {
      return {text:text+(/^[：:]/.test(suffix) ? '' : '　')+suffix,kind:'case',last:j}
    }
  }
  if (following==='：' || following===':') return {text:text+following,kind:'case',last:i+1}
  return {text,kind:'case',last:i}
}

function completeHeading(rows,i,text) {
  const open=s=>/[（(《〔“]$/.test(s) || /[（(][^）)]*$/.test(s) || /《[^》]*$/.test(s)
  let last=i
  while (last+1<rows.length && last<i+16 && open(text)) {
    const next=rows[last+1]
    if (next.styled || text.length+next.text.length>135 || /[。；]/.test(next.text)) break
    text+=next.text
    last++
  }
  return {text,last}
}

function continuation(previous, text) {
  if (punctuation.test(text)) return true
  if (end.test(previous)) return false
  if (bullet.test(text) || /^——/.test(text)) return false
  if (law.test(text)) return /》$/.test(previous) || /[、，及或和]$/.test(previous)
  if (/[，、,（(“‘《「『【—〔]$/.test(previous)) return true
  if (/[：:]$/.test(previous)) return /^(?:[问答QA]|[一二三四五六七八九十]+)[：:]$/.test(previous)
  if (/^第[零〇一二三四五六七八九十百千万\d]+条$/.test(previous)) return true
  if (/^\d{4}年\d{1,2}月\d{1,2}日$/.test(previous) && /^\d{4}年/.test(text)) return false
  if (/^\d/.test(text) && /(?:第|于|自|至|共|达|人民币|约|支付|计|为|从|在)$/.test(previous)) return true
  if (/^[年月日元万亿号条款项%％]/.test(text) && /\d$/.test(previous)) return true
  if (/^\d+(?:\.\d+)?(?:万元|亿元|元|人|条|年|个月|%|％)/.test(text)) return true
  if (/^[A-Za-z]/.test(text) && /[A-Za-z]$/.test(previous)) return false
  // 旧稿中常有一个词、一处强调、半句分别占一行。完整的独立长段不互相拼接。
  return previous.length<=18 || text.length<=14 || (/[\u3400-\u9fff]$/.test(previous) && /[，。、]/.test(previous) && end.test(text))
}

export function wechatRows(rows,isCase) {
  const output=[]
  for (let i=0;i<rows.length;i++) {
    const {text,styled}=rows[i]
    const last=output.at(-1)
    if (styled) {
      output.push({text,styled})
      continue
    }
    const joined=numberedTitle(rows,i) || headingAt(rows,i)
    let value=joined?.text || text
    if (joined) i=joined.last
    const numericCase=isCase(value) && !/^\d+[.．、]/.test(value) && !/报案$/.test(value)
    let kind=joined?.kind || (numericCase ? 'case' : heading(value))
    if (caseNumber.test(compact(value))) {
      const title=caseTitle(rows,i,value)
      if (!title) kind=undefined
      else {
        value=title.text
        i=title.last
      }
    } else if (!kind && /^(?:\d+[.．、])?.{2,100}案$/.test(value) && /^(?:【?基本案情|【?案情简介|——)/.test(rows[i+1]?.text || '')) {
      kind='case'
    }
    if (!kind && /^——/.test(value) && last?.kind==='case') {
      kind='h4'
      while (rows[i+1] && !rows[i+1].styled && value.length<90 && !heading(rows[i+1].text) &&
          !hardLine(rows[i+1].text) && !end.test(rows[i+1].text) && rows[i+1].text.length<=50) {
        value+=rows[++i].text
      }
    }
    if (kind) {
      const completed=completeHeading(rows,i,value)
      i=completed.last
      output.push({text:completed.text,kind})
      continue
    }
    if (/^[：:]$/.test(value) && last && !last.styled) {
      last.text+=value
      continue
    }
    const hard=hardLine(value)
    if (last && !last.styled && !last.kind && !last.hard && !hard && last.text.length<620 &&
        continuation(last.tail,value)) {
      // 部分新闻稿靠换行代替标点。连续几行都没有标点时保留短语之间的留白。
      const pause=last.tail.length>=6 && value.length>=6 && !/[，。？！、：；,.《》“”\d]/.test(last.tail+value) &&
        last.tail.length<=22 && value.length<=22 && !/[的与和或是在为]$/.test(last.tail)
      last.text+=(pause ? ' ' : '')+value
      last.tail=value
    } else {
      output.push({text:value,hard,tail:value})
    }
  }
  return output
}

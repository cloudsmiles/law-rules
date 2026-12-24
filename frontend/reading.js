import { wechatRows } from './wechatReading.js'

const numeral = '[一二三四五六七八九十百零〇0-9]+'
const marker = new RegExp('^((?:典型案例|指导案例|案例编号|改革案例第|案事例|案例)\\s*'+numeral+'号?)(?:[\\s：:、.·]+(.*)|$)')
const extendedCase = /^(?:【案例[一二三四五六七八九十百零0-9]+】|案例[一二三四五六七八九十百零0-9]+（入库编号[：:][^）]+）)/
const subcase = /^[（(][一二三四五六七八九十百0-9]+[）)].{2,200}案例?$/
const groupHeading = /^[一二三四五六七八九十]+、.{1,70}典型案例$/
const numberedCase=/^(?:[一二三四五六七八九十百]+、.{2,180}案(?:——.{1,150})?|[1-9]\d{0,2}[.．、].{1,220}案.{0,200})$/
const isCase = s => marker.test(s) || extendedCase.test(s) || subcase.test(s) || numberedCase.test(s)
const heading = /^(?:[一二三四五六七八九十百0-9]+[、.．]\s*)?(?:【[^】]{2,18}】|基本案情|（一）案件基本情况|基本情况|案情简介|案情摘要|争议焦点|裁判结果|裁判理由|审理情况|裁判要旨|裁判观点|裁判解析|裁判摘要|裁判规则|审判结果|处理结果|诉讼过程|典型意义|典型价值|案例意义|案例评析|法官说法|相关法条|法律依据|相关规定|目\s*录)[：:]?$/
const normalize = s => s.replace(/[\s·：:、.]/g, '')
export const linesOf = text => (text || '').split(/\r\n?|\n/).map(s => s.trim()).filter(Boolean)

// 保留原有文本和标点，只把可解析的网页地址变成链接。
export function webLinks(text) {
  const parts = []
  let start = 0
  for (const match of text.matchAll(/https?:\/\/[^\s<>"“”‘’《》【】（）。，、；：！？]+/gi)) {
    let address = match[0].replace(/[.,;:!?'…]+$/u, '')
    for (const [left,right] of [['(',')'],['[',']']]) {
      const excess = address.split(right).length - address.split(left).length
      if (excess > 0 && address.endsWith(right.repeat(excess))) address = address.slice(0,-excess)
    }
    try {
      const url = new URL(address)
      if (!url.hostname || url.username || url.password) continue
    } catch { continue }
    if (match.index > start) parts.push({text:text.slice(start,match.index)})
    parts.push({text:address,href:address})
    start = match.index + address.length
  }
  if (start < text.length) parts.push({text:text.slice(start)})
  return parts
}

export function caseTitle(title) {
  if(extendedCase.test(title))return title.replace(extendedCase,"").trim()||title
  const match = title.match(marker)
  return match?.[2] || (numberedCase.test(title)?title.replace(/^(?:[一二三四五六七八九十百]+、|\d+[.．、])\s*/,''):title)
}

// 只在标题下补充正文和署名中没有的短字段。保留独立的来源链接。
export function caseMetadata(item, article, blocks, reprint) {
  if (!item) return []
  const fields = {Docket:'案号', Court:'审理法院', Cause:'案由', Category:'案件类型', Decided:'裁判日期', Attribute:'案例属性', Origin:'原始出处'}
  const compact = s => s.replace(/[\s·（）()]/g,'')
  const visible = compact([item.Title, article.Title, article.Author, ...blocks.map(b=>b.text)].join('\n'))
  const links = new Set([article.URL,reprint].filter(Boolean))
  const result = []
  for (const [key,label] of Object.entries(fields)) {
    let value = item[key]?.trim()
    if (!value || value === '待核实') continue
    // 自动提取可能抓到叙述中提及的其他法院，不将这种推断提升为标题下的审理法院。
    if (key === 'Court' && item.Revision === 1 && article.Cleaned?.includes(value) &&
        !linesOf(article.Cleaned).some(line => line.endsWith(value) && /^【?(审理法院|法院)[】 ：:]/.test(line))) continue
    if (key === 'Origin') {
      value = webLinks(value).filter(part=>!links.has(part.href)).map(part=>part.text).join('').trim()
    }
    if (value && !visible.includes(compact(value))) result.push({label,value})
  }
  return result
}

// 只在各案标题按顺序匹配时切分。由后向前找，避免把文首目录当成正文。
export function caseSections(text, cases) {
  const lines = linesOf(text.replace(/(^[一二三四五六七八九十]+、[^\n]{1,70}典型案)\s*\n\s*例\s*$/gm, '$1例'))
  let end = lines.length
  const sections = new Map()
  for (let i = cases.length - 1; i >= 0; i--) {
    const item = cases[i]
    const title = normalize(item.Title)
    if (!title || !isCase(item.Title)) return new Map()
    let found = false
    for (let j = end - 1; j >= 0; j--) {
      if (!isCase(lines[j])) continue
      let start = j + 1
      if (normalize(lines[j]) !== title) {
        if (start >= end || normalize(lines[j] + lines[start]) !== title) continue
        start++
      }
      const body = lines.slice(start, end)
      if (!body.length || body.every(isCase)) return new Map()
      sections.set(item.ID, body)
      end = groupHeading.test(lines[j-1]) ? j-1 : j
      found = true
      break
    }
    if (!found) return new Map()
  }
  return sections
}

// 只在完整句末给超长段落增加阅读间距，不改写或截断正文。
export function paragraphsOf(line) {
  if (line.length <= 240) return [line]
  const result = []
  let start = 0
  let depth = 0
  for (let i = 0; i < line.length - 48; i++) {
    const ch = line[i]
    if ('“‘（《「『('.includes(ch)) depth++
    if ('”’）》」』)'.includes(ch)) depth = Math.max(0, depth - 1)
    if (!depth && i - start >= 145 && '。！？'.includes(ch)) {
      result.push(line.slice(start, i + 1))
      start = i + 1
    }
  }
  result.push(line.slice(start))
  return result
}

function layoutOf(line, markup) {
  if (!markup || line === markup) return
  const prefix = markup.match(/^(#{1,6}|>|-|\d+\.) /)?.[1]
  const body = prefix ? markup.slice(prefix.length+1).trim() : markup
  const row = /^\|.*\|$/.test(body)
  const cells = row ? body.slice(1,-1).replaceAll('**','').split('|') : null
  const bold = []
  let offset = 0
  const plain = (row?body.replaceAll('|',''):body).replace(/\*\*([^*]+)\*\*/g, (_,content,i)=>{
    bold.push([i-offset,i-offset+content.length]); offset+=4
    return content
  })
  if ((cells ? cells.join('') : plain) !== line) return
  const type = prefix?.startsWith('#') ? 'h'+prefix.length : prefix==='>' ? 'blockquote' : prefix ? 'li' : row ? 'tr' : 'text'
  return {type,text:line,bold,cells,marker:prefix==='-'?'•':prefix}
}

export function formatLines(lines, raw = false, formatted = '', fullText = '', wechat = false) {
  const layout = linesOf(formatted)
  const entire = linesOf(fullText).join('\n')
  const start = ('\n'+entire+'\n').indexOf('\n'+lines.join('\n')+'\n')
  let position = start>0 ? entire.slice(0,start).split('\n').length-1 : 0
  const blocks = []
  if (raw && wechat) return lines.filter(Boolean).map(text=>({type:'text',text}))
  const normalized = wechat ? lines.join('\n') : lines.join('\n').replace(/^【\s*案\s*号\s*】[：:]?[ \t　]*$/gm, '【案号】')
  const rows=normalized.split('\n').filter(Boolean).map(text=>({text,styled:layoutOf(text,layout[position++])}))
  // 历史重建版只给固定栏目补了 ##，并没有恢复正文段落。真实富文本保留自己的边界。
  const restored=wechat && rows.some(r=>r.styled) &&
    rows.every(r=>!r.styled || (r.styled.type==='h2' && /^(?:基本案情|案情简介|案件详情|争议焦点|法院认为|裁判理由|裁判结果|裁判要旨|典型意义|法官说法|法条链接|相关法条|案情回顾|法官释法|案情介绍|审理情况|法律依据)[：:]?$/.test(r.text)))
  const reflow=wechat && (!layout.length || restored)
  let inDockets = false
  for (const {text:line,styled,kind} of reflow ? wechatRows(rows,isCase) : rows) {
    if (!line) continue
    if (raw) {
      blocks.push({type:'text', text:line})
      continue
    }
    if (kind) {
      inDockets=line==='【案号】'
      blocks.push({type:kind,text:line})
      continue
    }
    if (styled && (styled.type!=='text' || !heading.test(line))) {
      inDockets=line==='【案号】'
      const emphasized=wechat && styled.type==='text' && styled.bold.length===1 &&
        styled.bold[0][0]===0 && styled.bold[0][1]===line.length && line.length<=36 && !/[。；]$/.test(line)
      blocks.push(emphasized ? {...styled,type:'section'} : styled)
      continue
    }
    if (inDockets || !blocks.length || blocks.at(-1)?.type==='docket') {
      const row = line.match(/^(一审|二审|再审|原审|执行|再审审查|一审重审|重审)\s*[：:]\s*(.{1,80}?法院)\s*([（(]\d{4}[）)][\p{Script=Han}\dA-Za-z]{1,32}号)$/u)
      if (row) {
        blocks.push({type:'docket',text:line,stage:row[1],court:row[2],number:row[3]})
        continue
      }
    }
    inDockets = line === '【案号】'
    if (heading.test(line) || /^(法院认为|法条链接|案情回顾|裁判分析|法官释法|案情介绍|案件详情|普法课堂)[：:]?$/.test(line) || (/^[一二三四五六七八九十]+、/.test(line) && line.length < 28 && !/[。；]/.test(line))) {
      blocks.push({type: 'section', text: line})
    } else if (!reflow && isCase(line) && line.length < 150) {
      blocks.push({type: 'case', text: line})
    } else {
      const inline = wechat ? line.match(/^((?:【(?:基本案情|案情介绍|案情简介|争议焦点|裁判理由|裁判结果|裁判要旨|典型意义|法官说法|法条链接)】[：:]?|(?:基本案情|争议焦点|裁判理由|裁判结果|裁判要旨|典型意义)[：:]))\s*(.+)$/)
        : line.match(/^(基本案情|争议焦点|裁判理由|裁判结果|裁判要旨|典型意义)[：:]\s*(.+)$/)
      if (inline) blocks.push({type: 'section', text: inline[1]})
      for (const text of paragraphsOf(inline?.[2] || line)) {
        const lead=wechat && text.match(/^(?:第[零〇一二三四五六七八九十百千万\d]+条(?:之[零〇一二三四五六七八九十百千万\d]+)?|[问答QA][：:]|[一二三四五六七八九十]+是)(?=.)/)
        blocks.push(lead ? {type:'text',text,bold:[[0,lead[0].length]]} : {type:'text',text})
      }
    }
  }
  return blocks
}

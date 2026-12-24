export function splitLaw(label) {
  const match = /^《(.+?)》\s*(第[零〇一二三四五六七八九十百千万\d]+条(?:之[零〇一二三四五六七八九十\d]+)?)$/.exec(label)
  return match && {name:match[1], no:match[2]}
}

// 简称仅在同一篇正文明确给出且没有歧义时展开。
export function resolveName(name, text) {
  const names = new Set()
  for (const m of (text || '').matchAll(/《([^《》\n]+)》\s*[（(]以下简?称\s*《([^《》\n]+)》[）)]/g)) {
    if (m[2] === name) names.add(m[1])
  }
  return names.size === 1 ? [...names][0] : name
}

// 同一串里的条号共用开头的法名，跨句或出现另一书名号即结束。
const digits = '[零〇一二三四五六七八九十百千万0-9]+'
const refNo = '第'+digits+'条(?:之'+digits+')?'
const joiner = '\\s*(?:第'+digits+'款)?\\s*(?:、|，|,|以及|及|和|或)\\s*'
const series = refNo+'(?:'+joiner+refNo+')*'
const groupPattern = new RegExp('《([^《》\\n]{1,120})》\\s*('+series+')','g')
const numberPattern = new RegExp(refNo,'g')
const pastedList = new RegExp('^(?:《([^《》\\n]+)》\\s*)?('+series+')$')

export function lookupNumbers(input,bookName){
  const text=input.trim()
  const group=pastedList.exec(text)
  if(!group){
    const number=toNo(text)
    return number ? [number] : []
  }
  if(group[1] && group[1]!==bookName && '中华人民共和国'+group[1]!==bookName)return []
  return group[2].match(numberPattern).map(toNo)
}

const privateDocument=/^《(?:协议|协议书|合同|补充协议|合作协议|买卖合同|租赁合同|房屋租赁合同|劳动合同|借款合同|服务合同|承诺书|调解协议|调解协议书|公司章程|章程|和解协议|离婚协议|离婚协议书|自愿离婚协议书|施工合同|保险合同|用户协议|商品房买卖合同|委托合同|股权转让协议|担保合同|合伙协议|调解书|判决书)》/
export function linkCitations(blocks, laws) {
  laws=laws.filter(s=>!privateDocument.test(s))
  const key=s=>s.replace(/\s/g,'')
  const names = new Map(laws.map(l=>[key(l),l]))
  const hits = new Map()
  const groups = new Map()
  let sequence=0
  const lines = blocks.map(b => {
    const parts = []
    let from = 0
    for(const group of b.text.matchAll(groupPattern)){
      const title='《'+group[1]+'》'
      const start=group.index+group[0].length-group[2].length
      const refs=[...group[2].matchAll(numberPattern)]
      const headKnown=names.has(key(title+refs[0][0]))
      const linked=[]
      for(const ref of refs){
        const full=title+ref[0]
        const label=names.get(key(full)) || (headKnown ? full : null)
        if(!label)continue
        const begin=ref.index===0 ? group.index : start+ref.index
        const end=start+ref.index+ref[0].length
        if(begin>from)parts.push({text:b.text.slice(from,begin)})
        const locations=hits.get(label)||[]
        const anchor='ref-'+sequence++
        locations.push({anchor,excerpt:b.text})
        hits.set(label,locations)
        linked.push(label)
        parts.push({text:b.text.slice(begin,end),label,anchor})
        from=end
      }
      if(linked.length>1)for(const label of linked)groups.set(label,[...new Set(linked)])
    }
    if(from<b.text.length)parts.push({text:b.text.slice(from)})
    if (!b.bold?.length && !b.cells) return {...b,parts}
    let cursor=0
    const edges=new Set(b.bold.flat())
    let cellEnd=0
    for(const cell of b.cells||[]) edges.add(cellEnd+=cell.length)
    const styled=parts.flatMap(part=>{
      const begin=cursor
      cursor+=part.text.length
      if(part.label)return [part]
      const stops=[begin,...[...edges].filter(n=>n>begin&&n<cursor).sort((a,b)=>a-b),cursor]
      return stops.slice(1).map((end,i)=>({text:b.text.slice(stops[i],end),cell:!!b.cells,
        bold:b.bold.some(([l,r])=>l<=stops[i]&&stops[i]<r)}))
    })
    if(!b.cells)return {...b,parts:styled}
    const columns=b.cells.map(()=>[])
    let column=0, remaining=b.cells[0].length
    for(const part of styled){
      while(!remaining && column+1<columns.length) remaining=b.cells[++column].length
      columns[column].push(part)
      remaining-=part.text.length
    }
    return {...b,parts:styled,groups:columns}
  })
  return {lines,hits,groups,labels:[...new Set([...hits.keys(),...laws])]}
}

export function chineseNumber(n) {
  const digits='零一二三四五六七八九'
  if(n===0)return digits[0]
  let out='',zero=false
  for(const [unit,word] of [[1000,'千'],[100,'百'],[10,'十'],[1,'']]){
    const d=Math.floor(n/unit)%10
    if(!d){ if(out)zero=true;continue }
    if(zero)out+='零'
    if(!(unit===10 && d===1 && !out))out+=digits[d]
    out+=word
    zero=false
  }
  return out
}
export function toNo(input){
  const s=input.trim().replace(/\s+/g,'')
  const m=s.match(/^第?(\d{1,4}|[〇零一二三四五六七八九十百千]+)条?(?:[-之](\d{1,3}|[一二三四五六七八九十]+))?$/)
  if(!m)return ''
  const num=v=>/^\d+$/.test(v)?chineseNumber(Number(v)):v
  return '第'+num(m[1])+'条'+(m[2]?'之'+num(m[2]):'')
}

export function sameContent(original,cleaned) {
  const normalize = text => (text||'').replace(/\s/g,'')
  return normalize(original)===normalize(cleaned)
}

// 顺序沿用经过校验的正文。章节可能重新编号，不能用名称或条号排序。
export function buildOutline(clauses){
  const rows=[], stack=[], paths=[], numbers=[]
  let main=0
  for(const [i,c] of clauses.entries()){
    const extra=c.No.split('条之')[1]
    numbers.push(extra ? main+'条之'+extra : (++main)+'条')
    for(const raw of c.Headings||[]){
      const label=raw.replace(/\s+/g,' ').trim()
      const type=label.match(/^第[零〇一二三四五六七八九十百千万0-9]+(分编|编|章|节)/)?.[1]
      const rank=({编:0,分编:1,章:2,节:3})[type]??0
      while(stack.length && stack.at(-1).rank>=rank)stack.pop()
      const node={id:'h'+rows.length,i,end:i,label,rank,parents:stack.map(p=>p.id)}
      rows.push(node)
      stack.push(node)
    }
    for(const ancestor of stack)ancestor.end=i
    const parents=stack.map(p=>p.id)
    const path=stack.map(p=>p.label).join(' / ')
    paths.push({parents,path,label:c.Headings?.join(' · ')||''})
    rows.push({id:'a'+i,i,parents,article:true,label:c.Body.slice(0,64)})
  }
  for(const row of rows){
    if(row.article)continue
    const first=numbers[row.i], last=numbers[row.end]
    row.range=row.end===row.i ? '第'+first :
      first.includes('之')||last.includes('之') ? '第'+first+'–第'+last : '第'+first.slice(0,-1)+'–'+last
  }
  return {rows,paths}
}

import {lookupNumbers,resolveName,splitLaw,toNo} from './statutes.js'

// 以文本片段渲染，原有链接、标点、选区偏移和换行都保留。
export function matchedParts(text='',query=''){
 text=text||''
 const q=query?.trim()
 if(!q || q.length>500)return [text]
 let pattern=q.replace(/[.*+?^{}$()|[\]\\]/g,'\\$&')
 if(/^[（(]\d{4}[)）]/.test(q)){
   pattern=pattern.replace(/\\\(|（/g,'[（(]').replace(/\\\)|）/g,'[）)]')
 }
 return text.split(new RegExp('('+pattern+')','ig'))
}

export function citationMatcher(query,text,names={}){
 const q=query.trim()
 const ref=splitLaw(q.match(/^《[^《》]+》\s*第[^条]+条(?:之[〇零一二三四五六七八九十百0-9]+)?/)?.[0]||q)
 if(!ref)return ()=>false
 const name=n=>(names[n]||resolveName(n,text)).replace(/^中华人民共和国/,'')
 const wanted=name(ref.name)
 const numbers=lookupNumbers(q,ref.name)
 return label=>{
  const value=splitLaw(label)
  return value && (name(value.name)===wanted || name(names[label]||value.name)===wanted) && numbers.includes(toNo(value.no))
 }
}

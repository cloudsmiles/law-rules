// 每个案例的收藏、进度、笔记和各条划线分别合并，删除以时间戳保留。
const valid=/^(saved|recent|note|mark):#read\/\d+\/\d+(?::[\s\S]+)?$/
export function change(state,key,value,now=Date.now()){
 if(!valid.test(key))throw Error('阅读记录格式无效')
 state[key]=[Math.max(now,(state[key]?.[0]||0)+1),value]
}
export function combineStates(a,b){
 const out={}
 for(const record of [a,b]){
  for(const [key,entry] of Object.entries(record)){
   if(!valid.test(key)||!Array.isArray(entry)||!Number.isSafeInteger(entry[0]))throw Error('同步记录格式不匹配')
   const old=out[key]
   if(!old||entry[0]>old[0]||(entry[0]===old[0]&&JSON.stringify(entry[1])>JSON.stringify(old[1])))out[key]=entry
  }
 }
 return out
}
export function savedEntries(entries,kind,limit=Infinity){
 return Object.entries(entries).filter(([key,[,value]])=>key.startsWith(kind+':')&&value)
  .sort((a,b)=>b[1][0]-a[1][0]).slice(0,limit).map(([,entry])=>entry[1])
}
// 两台设备各自保留 50 条，合并后要同步删除超出的旧记录，避免清空后再次出现。
export function trimRecent(entries){
 const active=Object.keys(entries).filter(k=>k.startsWith('recent:')&&entries[k][1])
 if(active.length<=50)return false
 active.sort((a,b)=>entries[b][0]-entries[a][0]||(a<b?-1:a>b?1:0))
 for(const key of active.slice(50))change(entries,key,null,entries[key][0]+1)
 return true
}
export const markId=(hash,m)=>'mark:'+hash+':'+m.i+':'+m.start+':'+m.quote
export function allNotes(entries){
 const list=new Map()
 for(const [key,[,value]] of Object.entries(entries)){
  const [kind,hash]=key.split(':')
  if(!['note','mark'].includes(kind))continue
  if(!list.has(hash))list.set(hash,{note:'',marks:[]})
  if(value){
   if(kind==='note')list.get(hash).note=value
   else list.get(hash).marks.push(value)
  }
 }
 return list
}
export function noteDiff(hash,before,after){
 const changes={}
 if(before.note!==after.note)changes['note:'+hash]=after.note||null
 const prev=new Map((before.marks||[]).map(m=>[markId(hash,m),m]))
 const next=new Map((after.marks||[]).map(m=>[markId(hash,m),m]))
 for(const [key,m] of next)if(!prev.has(key))changes[key]=m
 for(const key of prev.keys())if(!next.has(key))changes[key]=null
 return changes
}

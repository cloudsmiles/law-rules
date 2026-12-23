import {ref} from 'vue'

import {track,shelfKey as key} from './sync.js'
function load(){
  try {
    const value=JSON.parse(localStorage.getItem(key))
    if(value && ['saved','recent','history'].every(k=>Array.isArray(value[k])))return value
  }catch{}
  return {saved:[],recent:[],history:[]}
}
export const shelf=ref(load())
export const storageError=ref(false)
window.addEventListener('storage',e=>{if(e.key===key||!e.key)shelf.value=load()})
window.addEventListener('law-reload',()=>{shelf.value=load()})
function persist(){
  try{localStorage.setItem(key,JSON.stringify(shelf.value));storageError.value=false}
  catch{storageError.value=true}
}
export const readHash=(id,cid)=>'#read/'+Number(id)+'/'+(Number(cid)||0)
export function bookmark(item){
  const list=shelf.value.saved
  const i=list.findIndex(x=>x.hash===item.hash)
  if(i<0) list.unshift(item)
  else list.splice(i,1)
  persist()
  track({['saved:'+item.hash]:i<0?item:null})
}
export function remember(item,progress){
  const list=shelf.value.recent
  const i=list.findIndex(x=>x.hash===item.hash)
  if(i>=0)list.splice(i,1)
  list.unshift({...item,progress:Math.max(0,Math.min(1,progress))})
  const evicted=list.splice(50)
  persist()
  const changes={['recent:'+item.hash]:list[0]}
  for(const other of evicted)changes['recent:'+other.hash]=null
  track(changes)
}
export function recordSearch(q){
  const entry={query:q.Query||'',court:q.Court||'',since_date:q.Since||'',cause:q.Cause||'',account:q.Account||''}
  if(!Object.values(entry).some(Boolean))return
  const list=shelf.value.history
  entry.id=JSON.stringify(entry)
  shelf.value.history=[entry,...list.filter(h=>h.id!==entry.id)].slice(0,12)
  persist()
}
export function clearHistory(kind){
  if(kind==='recent')track(Object.fromEntries(shelf.value.recent.map(item=>['recent:'+item.hash,null])))
  if(kind==='recent'||kind==='history'){shelf.value[kind]=[];persist()}
}

// 缓存只放在当前页面，服务端版本变化时失效。
const books=new Map()
export function invalidateBooks(catalogue){
  for(const [key,entry] of books){
    const latest=catalogue.find(b=>b.Name===entry.data?.Name)
    if(!latest||latest.Downloaded!==entry.data?.Downloaded)books.delete(key)
  }
}
export async function readBook(api,name){
  const key=name.replace(/^中华人民共和国/,'')
  const old=books.get(key)
  if(old && Date.now()-old.time<900000)return old.data
  const data=await api('statute',{Label:name})
  if(books.size>=5) books.delete(books.keys().next().value)
  books.set(key,{time:Date.now(),data})
  return data
}

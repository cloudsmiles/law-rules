import {ref} from 'vue'
import {change,combineStates,savedEntries,allNotes,noteDiff,trimRecent} from './sync-state.js'
const here=location.pathname
export const shelfKey='law-library-v1:'+here
export const notePrefix='law-notes:'+here
const stateKey='law-private-v1:'+here
function state(){return JSON.parse(localStorage.getItem(stateKey)||'null')}
function save(s){
 localStorage.setItem(stateKey,JSON.stringify(s))
 connected.value=true
 pending.value=s.dirty
}
export const connected=ref(false),pending=ref(false),syncBusy=ref(false),syncError=ref(''),lastSync=ref('')
try{connected.value=!!state();pending.value=!!state()?.dirty}catch{}
let scheduled,interval
export const pairCode=()=>state()?.code||''
export function track(changes){
 if(!connected.value||!Object.keys(changes).length)return
 try{
  const s=state()
  if(!s)return
  for(const [key,value]of Object.entries(changes))change(s.entries,key,value)
  s.dirty=true
  save(s)
  clearTimeout(scheduled)
  scheduled=setTimeout(syncNow,1600)
 }catch{syncError.value='本机空间不足，变更未同步'}
}
function snapshot(){
 const shelf=JSON.parse(localStorage.getItem(shelfKey)||'{}')
 const entries={}
 for(const kind of ['saved','recent']){
  const list=shelf[kind]||[]
  list.forEach((item,i)=>change(entries,kind+':'+item.hash,item,list.length-i))
 }
 for(let i=0;i<localStorage.length;i++){
  const key=localStorage.key(i)
  if(!key.startsWith(notePrefix+'#read/'))continue
  const note=JSON.parse(localStorage.getItem(key))
  for(const [k,v]of Object.entries(noteDiff(key.slice(notePrefix.length),{},note)))change(entries,k,v,1)
 }
 return entries
}
function apply(entries){
 const shelf=JSON.parse(localStorage.getItem(shelfKey)||'{}')
 shelf.saved=savedEntries(entries,'saved')
 shelf.recent=savedEntries(entries,'recent',50)
 shelf.history??=[]
 for(const [hash,value] of allNotes(entries)){
  const key=notePrefix+hash
  if(value.note||value.marks.length)localStorage.setItem(key,JSON.stringify(value))
  else localStorage.removeItem(key)
 }
 localStorage.setItem(shelfKey,JSON.stringify(shelf))
 window.dispatchEvent(new Event('law-reload'))
}
async function request(data){
 const r=await fetch('./api/personal',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(data),signal:AbortSignal.timeout(15000)})
 if(r.status===409)return null
 if(!r.ok)throw Error(r.status===400?await r.text():'同步暂不可用，稍后重试')
 return r.json()
}
function stamp(){lastSync.value=new Date().toLocaleTimeString('zh-CN',{hour12:false})}
function announce(e){syncError.value=e.name==='Error'?e.message:'网络或本机存储暂不可用，稍后重试'}
export async function connect(code=''){
 if(syncBusy.value||connected.value)return false
 syncBusy.value=true;syncError.value=''
 try{
  const {openVault,generateCode}=await import('./vault.js')
  const create=!code
  if(create)code=generateCode()
  const v=openVault(code)
  let version=0,entries={}
  if(!create){
   const remote=await request({ID:v.ID})
   if(!remote.Version)throw Error('没有找到这个配对码，请检查是否复制完整')
   version=remote.Version
   entries=v.decode(remote)
  }
  const local=snapshot()
  // 首次配对保留两端的不同条目。同一条记录有冲突时以已配对端为准。
  const merged=combineStates(local,{})
  for(const [key,entry]of Object.entries(entries))merged[key]=entry
  trimRecent(merged)
  if(state())throw Error('已在其他标签页完成配对')
  const s={code,version,entries:merged,dirty:true}
  if(create){
    const ack=await request(v.encode(merged,1))
    if(!ack)throw Error('请重试创建同步空间')
    s.version=1;s.dirty=false
  }
  save(s)
  apply(merged);stamp()
  if(s.dirty)scheduled=setTimeout(syncNow,50)
  return true
 }catch(e){announce(e);return false}finally{syncBusy.value=false}
}
export function disconnect(){
 clearTimeout(scheduled)
 localStorage.removeItem(stateKey)
 connected.value=false;pending.value=false;lastSync.value='';syncError.value=''
}
export async function syncNow(){
 if(syncBusy.value||!connected.value)return
 syncBusy.value=true
 try{
  const {openVault}=await import('./vault.js')
  const start=state()
  if(!start)return
  const vault=openVault(start.code)
  for(let attempt=0;attempt<4;attempt++){
   const local=state()
   if(local?.code!==start.code)return
   const remote=await request({ID:vault.ID,Version:local.version})
   if(remote.Version<local.version)throw Error('云端版本较旧，保留本机记录，请检查服务器备份')
   const now=state()
   if(now?.code!==start.code)return
   if(now.version!==local.version)continue
   if(remote.Data){
    now.entries=combineStates(now.entries,vault.decode(remote))
    if(trimRecent(now.entries))now.dirty=true
    now.version=remote.Version
    apply(now.entries)
    save(now)
   }
   if(now.dirty){
    const ack=await request(vault.encode(now.entries,now.version+1))
    if(!ack)continue
    const latest=state()
    if(latest?.code!==start.code)return
    if(latest.version!==now.version)continue
    latest.version=ack.Version
    latest.dirty=JSON.stringify(latest.entries)!==JSON.stringify(now.entries)
    save(latest)
    if(latest.dirty)continue
   }
   stamp();syncError.value='';return
  }
  throw Error('另一台设备正在更新，下次将自动合并')
 }catch(e){announce(e)}finally{syncBusy.value=false}
}
const refresh=()=>{if(!document.hidden)syncNow()}
const listen=e=>{if(e.key===stateKey||!e.key){connected.value=!!state();pending.value=!!state()?.dirty}}
export function startSync(){
 window.addEventListener('storage',listen)
 window.addEventListener('online',refresh)
 document.addEventListener('visibilitychange',refresh)
 interval=setInterval(refresh,45000)
 refresh()
}
export function stopSync(){
 clearInterval(interval);clearTimeout(scheduled)
 window.removeEventListener('storage',listen)
 window.removeEventListener('online',refresh)
 document.removeEventListener('visibilitychange',refresh)
}

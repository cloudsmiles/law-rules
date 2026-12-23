import {test} from 'node:test'
import assert from 'node:assert/strict'
import {openVault,generateCode} from './vault.js'
import {change,combineStates,noteDiff,allNotes,savedEntries,trimRecent} from './sync-state.js'

const hash='#read/9/36'
const item={hash,id:9,cid:36,title:'公用标题'}
const note={note:'私人笔记',marks:[{i:0,start:5,quote:'一段摘录'}]}
test('超过 50 条的两端阅读记录合并后，清空不会让更早记录重现',()=>{
 const a={},b={}
 for(let i=1;i<=90;i++){
  const hash='#read/10/'+i
  change(i%2?a:b,'recent:'+hash,{hash},i)
 }
 const both=combineStates(a,b)
 assert.ok(trimRecent(both))
 const shown=savedEntries(both,'recent')
 assert.equal(shown.length,50)
 assert.equal(shown.at(-1).hash,'#read/10/41')
 for(const {hash} of shown)change(both,'recent:'+hash,null,100)
 assert.deepEqual(savedEntries(combineStates(both,combineStates(a,b)),'recent'),[])
})
test('不同设备可以解密自己的数据，错误配对码和版本不能使用',()=>{
 const code=generateCode()
 const v=openVault(code),e=v.encode(note,1)
 assert.deepEqual(openVault(code).decode(e),note)
 assert.notEqual(e.Data,v.encode(note,1).Data)
 assert.throws(()=>openVault(generateCode()).decode(e))
 assert.throws(()=>v.decode({...e,Version:8}))
})
test('不同设备的独立修改可合并、删除不复活',()=>{
 const a={},b={}
 change(a,'saved:'+hash,item,10)
 change(b,'saved:'+hash,null,12)
 change(a,'recent:'+hash,item,13)
 for(const [k,v]of Object.entries(noteDiff(hash,{},note)))change(b,k,v,9)
 const merged=combineStates(a,b)
 assert.deepEqual(merged,combineStates(b,a))
 assert.equal(savedEntries(merged,'saved').length,0)
 assert.equal(savedEntries(merged,'recent').length,1)
 assert.deepEqual(allNotes(merged).get(hash),note)
})
test('两个浏览器与真实 Go 服务之间首次配对、离线更新、同步删除、拒绝重放与断开',{skip:!process.env.SYNC_TEST_URL},async()=>{
 const url=process.env.SYNC_TEST_URL
 assert.match(url,/^http:\/\/127\.0\.0\.1:\d+$/)
 await import('vue')
 globalThis.location={pathname:'/law/'}
 globalThis.window=new EventTarget()
 globalThis.document=new EventTarget()
 const http=globalThis.fetch
 let online=true
 globalThis.fetch=async(path,opt)=>{
  assert.equal(path,'./api/personal')
  assert.ok(!opt.body.includes('私人笔记'))
  if(!online)throw Error('离线')
  return http(url+'/api/personal',opt)
 }
 function switchTo(storage){Object.defineProperty(globalThis,'localStorage',{configurable:true,value:storage})}
 async function device(id){
   const data=new Map()
   const store={
    get length(){return data.size},key:i=>[...data.keys()][i],
    setItem:(k,v)=>data.set(k,v),getItem:k=>data.get(k)??null,removeItem:k=>data.delete(k)
   }
   switchTo(store)
   const sync=await import('./sync.js?device='+id)
   return {store,sync,open(){switchTo(store)},shelf(){return JSON.parse(store.getItem(sync.shelfKey))},note(){return JSON.parse(store.getItem(sync.notePrefix+hash))}}
 }
 const a=await device('a')
 a.store.setItem(a.sync.shelfKey,JSON.stringify({saved:[item],history:['仅本地搜索'],recent:[]}))
 a.store.setItem(a.sync.notePrefix+hash,JSON.stringify(note))
 assert.equal(await a.sync.connect(),true,a.sync.syncError.value)
 const code=a.sync.pairCode()
 const b=await device('b')
 assert.equal(await b.sync.connect(generateCode()),false)
 assert.equal(await b.sync.connect(code),true,b.sync.syncError.value)
 b.sync.stopSync()
 assert.deepEqual(b.shelf().saved,[item])
 assert.deepEqual(b.shelf().history,[])
 assert.deepEqual(b.note(),note)
 await b.sync.syncNow()
 a.open()
 online=false
 a.sync.track({['recent:'+hash]:{...item,progress:0.65}})
 a.sync.stopSync()
 await a.sync.syncNow()
 assert.ok(a.sync.pending.value&&a.sync.syncError.value)
 b.open();online=true
 b.sync.track({['saved:'+hash]:null,...noteDiff(hash,note,{note:'更新的私人笔记',marks:[]})})
 b.sync.stopSync();await b.sync.syncNow()
 a.open();await a.sync.syncNow()
 assert.deepEqual(a.note(),{note:'更新的私人笔记',marks:[]})
 assert.equal(a.shelf().saved.length,0)
 b.open();await b.sync.syncNow()
 assert.equal(b.shelf().recent[0].progress,.65)
 const v=openVault(code)
 const replay=v.encode({},2)
 const req=data=>fetch('./api/personal',{method:'POST',body:JSON.stringify(data),headers:{'Content-Type':'application/json'}})
 assert.equal((await req(replay)).status,409)
 assert.equal((await req({...replay,Version:5})).status,400)
 b.sync.disconnect()
 assert.equal(b.sync.pairCode(),'')
 assert.equal(b.shelf().recent[0].progress,.65)
})

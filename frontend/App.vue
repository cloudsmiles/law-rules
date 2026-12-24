<script setup>
import {publication,rollSummary} from './collection.js'
import SyncPanel from './SyncPanel.vue'
import {api} from './requests.js'
import {connected,startSync,stopSync} from './sync.js'
import Highlight from './Highlight.vue'
import {shelf,storageError,readHash,bookmark,clearHistory,recordSearch,invalidateBooks} from './personal.js'
import Reader from './Reader.vue'
import LawBook from './LawBook.vue'
import ThemeSwitch from './ThemeSwitch.vue'
import './statutes.css'
import {ref,computed,onMounted,onUnmounted,nextTick} from 'vue'
import {Scale,BookmarkCheck,Search,Plus,Library,Inbox,Clock3,SlidersHorizontal,X,ArrowUpRight,BookOpen,ChevronRight,RotateCw,FileText,Trash2} from 'lucide-vue-next'
const view=ref('library'), info=ref({counts:{},source:{}}), results=ref([]), jobs=ref([])
const filters=ref(false), query=ref({}), page=ref(0), jobPage=ref(0)
const jobState=ref(''), jobSource=ref(0), jobCounts=ref({}), jobList=ref(null)
const sourceNames={1:'公众号',2:'最高法官网',3:'北京日报转载'}
const jobTitle=ref(''),preview=ref(null)
const secureAdmin=window.isSecureContext
function reviewAccount(Label){
 run(async()=>{preview.value={Label,...await api('cleanPreview',{Label})}})
}
function applyReview(){
 const {Label,Token,Changes}=preview.value
 if(!confirm(`确认清理${Label}的 ${Changes.length} 篇文章？原文将保留。`))return
 run(async()=>{
  await api('cleanApply',{Label,Token})
  preview.value=null
  notify('清理完成')
  await refresh()
 })
}
const jobStates=['','待采集','采集中','待处理','已完成','人工完成','已暂停']
const jobTotal=computed(()=>jobCounts.value[jobState.value]||0)
const jobPages=computed(()=>Math.ceil(jobTotal.value/20))
const canRemove=j=>['待处理','待采集'].includes(j.state)
const onWindows=j=>info.value.receiveOnly && j.source_id==='1'
const isPaused=j=>j.state==='待采集' && (j.enabled==='0'||j.paused==='1')
const dialog=ref(''), urls=ref(''), draft=ref({}), error=ref(''), busy=ref(false), notice=ref('')
const fields={Title:'案例标题',Docket:'案号',Court:'审理法院',Cause:'案由',Category:'案件类型',Decided:'裁判日期',Attribute:'案例属性',Origin:'案例原始出处'}
const paragraphs={Facts:'基本案情',Focus:'争议焦点',Reasoning:'裁判理由',Outcome:'裁判结果',Holding:'裁判要旨'}
const reading=ref(null), editingCase=ref(0)
const coverage=ref(null)
const catalogue=ref([]), lawQuery=ref(''), lawTarget=ref(null)
const visibleBooks=computed(()=>catalogue.value.filter(c=>c.Name.replace(/[、\s]/g,'').includes(lawQuery.value.replace(/[《》、\s]/g,''))))
const nextCheck=computed(()=>catalogue.value.map(b=>b.Due).filter(Boolean).sort()[0]?.slice(0,10))
let afterBook,bookHash
function openBook(target){
 afterBook=undefined
 bookHash=location.hash
 history.pushState({lawBook:true},'')
 lawTarget.value=target
}
function closeBook(i){
 if(Number.isInteger(i))afterBook={index:i}
 if(history.state?.lawBook)history.back()
 else popReader()
}
let timer,toast
const section=ref('all'),sort=ref(''),total=ref(0),applied=ref({})
const personal=computed(()=>section.value==='saved'?shelf.value.saved:shelf.value.recent)
const hasFilters=computed(()=>Object.values(applied.value).some(Boolean))
async function expandSources(r){
 if(r.copiesList){r.copiesList=null;return}
 await run(async()=>{r.copiesList=await api('sources',{ID:+r.id,CaseID:+r.case_id})})
}
const accounts=computed(()=>info.value.accounts||[])
const libraryTop=ref(null)
function sourceName(r){
 if(r.source_id==='2')return '最高法官网'
 if(r.source_id==='3')return '北京日报转载 · 最高法公众号'
 if(r.account)return r.account+'公众号'
 return r.author||'个人资料'
}
function fromLink(){
 const m=location.hash.match(/^#read\/(\d+)\/(\d+)$/)
 return m?[Number(m[1]),Number(m[2])]:null
}
let readerRequest=0
async function loadReader(id,caseId,push,keyword=''){
 const ticket=++readerRequest
 const article=await api('detail',{ID:+id})
 if(ticket!==readerRequest)return
 const requested=Number(caseId)||0
 const cid=article.CaseAliases?.[requested]||requested
 if(cid && !article.Cases?.some(c=>c.ID===cid))throw Error('这个案例已变更，请重新检索')
 // 同一标签页从另一条独立链接进入，先保存旧案的进度并清理选区。
 if(reading.value){
   reading.value=null
   await nextTick()
   if(ticket!==readerRequest)return
 }
 if(push) history.pushState({lawReader:true},'',readHash(id,cid))
 else if(requested!==cid)history.replaceState(history.state,'',readHash(id,cid))
 reading.value={article,caseId:cid,keyword}
}
function read(id,caseId,keyword){run(()=>loadReader(id,caseId,true,keyword))}
function leaveReader(){
 readerRequest++
 if(history.state?.lawReader && history.length>1)history.back()
 else {reading.value=null;history.replaceState(null,'',location.pathname+location.search)}
}
function popReader(){
 if(lawTarget.value){
   const target=lawTarget.value
   lawTarget.value=null
   if(afterBook && bookHash===location.hash){const {index}=afterBook;nextTick(()=>target.locate?.(index))}
   afterBook=undefined
   if(bookHash===location.hash)return
 }
 if(dialog.value==='edit'&&reading.value){
   dialog.value=''
   history.pushState({lawReader:true},'',readHash(reading.value.article.ID,reading.value.caseId))
   return
 }
 const link=fromLink()
 readerRequest++
 if(link){
   const hash=location.hash
   loadReader(...link,false).catch(e=>{
     if(hash!==location.hash)return
     reading.value=null
     error.value=e.message
   })
 }else reading.value=null
}
function editReading(caseId){
 editingCase.value=caseId
 draft.value=JSON.parse(JSON.stringify(reading.value.article))
 draft.value.Cases??=[]
 dialog.value='edit'
 if(caseId)nextTick(()=>document.querySelector('.panel .case-edit[open]')?.scrollIntoView({block:'start'}))
}
async function run(fn){
 if(busy.value)return
 busy.value=true;error.value=''
 try{await fn()}catch(e){error.value=e.message}finally{busy.value=false}
}
function notify(s){notice.value=s;clearTimeout(toast);toast=setTimeout(()=>notice.value='',3500)}
async function loadResults(q,p,record=false){
 const filter={...q}
 const data=await api('library',{Filter:{...filter,Sort:sort.value,Page:p}})
 results.value=data.Items;total.value=data.Total;page.value=data.Page
 applied.value=filter
 if(record)recordSearch(filter)
}
let jobVersion=0
async function refresh(){
 const other=view.value==='jobs'?loadJobs(jobState.value,jobSource.value,jobPage.value):
 view.value==='codes'?Promise.all([api('catalogue').then(data=>{catalogue.value=data;invalidateBooks(data)}),api('coverage').then(data=>{coverage.value=data})]):
 loadResults(applied.value,page.value)
 await Promise.all([api('overview').then(v=>{info.value=v}),other])
}
async function loadJobs(state,source,page){
 const version=++jobVersion
 const data=await api('jobs',{State:state,SourceID:source,Page:page,WithCounts:true,Label:jobTitle.value.trim()})
 if(version!==jobVersion)return
 jobs.value=data.Items
 jobCounts.value=data.Counts
 jobPage.value=data.Page
 jobState.value=state
 jobSource.value=source
}
function filterJobs(state,source=jobSource.value,page=0){
 run(async()=>{
  await loadJobs(state,source,page)
  if(page || jobList.value?.getBoundingClientRect().top<0)jobList.value?.scrollIntoView({block:'start'})
 })
}
function removeJob(j){
 if(!confirm('删除这条采集任务和失败记录？自动采集会跳过该链接，以后仍可手动导入。\n\n'+(j.title||j.url)))return
 run(async()=>{
  await api('deleteJob',{ID:Number(j.article_id)})
  await refresh()
  notify('任务已删除')
 })
}
function search(record=true,p=0,filter=query.value){run(async()=>{
 section.value='all'
 await loadResults(filter,p,record)
 await nextTick()
 if(libraryTop.value?.getBoundingClientRect().top<0)libraryTop.value.scrollIntoView({block:'start'})
})}
function previous(h){
 query.value={Query:h.query,Court:h.court,Cause:h.cause,Since:h.since_date,Account:h.account}
 filters.value=!!(h.court||h.cause||h.since_date||h.account);search()
}
function accountSearch(name){
 if(busy.value)return
 view.value='library';filters.value=true;query.value={Account:name}
 search(false)
}
function change(v){if(!busy.value){view.value=v;run(refresh)}}
function edit(id){
 editingCase.value=0
 run(async()=>{
 draft.value=id?await api('detail',{ID:+id}):{}
 draft.value.Cases??=[]
 dialog.value='edit'
 })
}
function extract(){
 run(async()=>{
 const a=draft.value
 if((a.Cases.length||a.Cleaned)&&!confirm('重新提取会覆盖当前阅读版、案例及法条，继续吗？'))return
 draft.value=await api('extract',{Article:{...a,Cases:[]}})
 draft.value.Cases??=[]
 })
}
function save(){run(async()=>{
 await api('save',{Article:draft.value})
 dialog.value=''
 if(reading.value)leaveReader()
 else{view.value='library';query.value={};applied.value={};section.value='all';page.value=0}
 notify('文章已保存');await refresh()
})}
function enqueue(){run(async()=>{
 const n=await api('enqueue',{URLs:urls.value,Label:urls.value.trim().includes('\n')?'历史批量导入':'链接导入'})
 notify(n?'已加入 '+n+' 篇文章':'未新增，请检查链接是否重复')
 urls.value='';dialog.value='';view.value='jobs';jobPage.value=0;jobState.value='';jobSource.value=0;await refresh()
})}
function command(action,id){run(async()=>{await api(action,{ID:+id||0});await refresh()})}
let polling=false
async function poll(){
 if(document.hidden||polling||busy.value||view.value!=='jobs'||reading.value||dialog.value)return
 polling=true
 try{
  const [summary]=await Promise.all([api('overview'),loadJobs(jobState.value,jobSource.value,jobPage.value)])
  if(!busy.value && view.value==='jobs')info.value=summary
 }catch{notify('任务状态更新失败，将自动重试')}finally{polling=false}
}
onMounted(()=>{
 startSync()
 window.addEventListener('popstate',popReader)
 document.addEventListener('visibilitychange',poll)
 const link=fromLink()
 run(()=>Promise.all([refresh(),link?loadReader(...link,false):null]))
 timer=setInterval(poll,30000)
})
onUnmounted(()=>{stopSync();window.removeEventListener('popstate',popReader);document.removeEventListener('visibilitychange',poll);clearInterval(timer);clearTimeout(toast)})
</script>
<template>
<div :inert="!!reading || !!dialog">
<header><div class="bar">
 <strong><Scale/> 法研 <small>案例知识库</small></strong>
 <nav><button :class="{active:view==='library'}" @click="change('library')"><Library/>资料库</button>
 <button :class="{active:view==='codes'}" @click="change('codes')"><BookOpen/>法规库</button>
 <button :class="{active:view==='jobs'}" @click="change('jobs')"><Inbox/>采集任务</button></nav>
 <div class="bar-tools"><SyncPanel/><ThemeSwitch/><button class="primary" aria-label="导入文章" @click="dialog='import';error=''"><Plus/><span>导入<span class="import-label">文章</span></span></button></div>
</div></header>

<main v-if="view==='library'">
 <section class="hero">
 <div class="eyebrow">最高法官网与法律公众号</div>
 <h1>案例与文章检索</h1>
 <form @submit.prevent="search()">
 <div class="search"><Search/><input aria-label="搜索" v-model="query.Query" placeholder="搜索关键词、案号或法条">
 <button type="button" @click="filters=!filters"><SlidersHorizontal/>筛选</button>
 <button class="primary">搜索</button></div>
 <div v-if="filters" class="grid">
 <label>微信公众号<select v-model="query.Account"><option :value="undefined">全部来源</option><option v-for="a in accounts" :key="a.name" :value="a.name">{{a.name}}（{{a.total}}）</option></select></label>
 <label>审理法院<input v-model="query.Court"></label><label>案由<input v-model="query.Cause"></label>
 <label>发布起始日期<input type="date" v-model="query.Since"></label></div>
 </form></section>
 <div class="columns"><section>
 <div class="library-tools" ref="libraryTop">
  <div class="library-tabs" aria-label="资料分类">
   <button v-for="(label,key) in {all:hasFilters?'检索结果':'全部资料',recent:'最近阅读',saved:'我的收藏'}" :key="key" :aria-pressed="section===key" @click="section=key">{{label}} <small>{{key==='all'?total:shelf[key].length}}</small></button>
  </div>
  <select v-if="section==='all'" v-model="sort" aria-label="结果排序" :disabled="busy" @change="search(false,0,applied)">
   <option value="">按发布时间</option>
   <option value="relevance">按相关度</option>
  </select>
 </div>
 <small v-if="storageError" role="alert">浏览器存储不可用，收藏和进度只能临时保留。</small>
 <template v-if="section!=='all'">
  <div class="row"><small>{{connected?'已开启跨设备同步':'仅保存在当前浏览器'}}</small><button v-if="section==='recent'&&personal.length" @click="clearHistory('recent')">清空阅读记录</button></div>
  <article v-for="r in personal" :key="r.hash">
   <div class="row"><span class="tag">{{r.cid?'案例':'文章'}}</span><small v-if="section==='recent'">已读 {{Math.round(r.progress*100)}}%</small>
   <button v-else @click="bookmark(r)" aria-label="取消收藏"><BookmarkCheck/>已收藏</button></div>
   <h3><button class="result-title" @click="read(r.id,r.cid)">{{r.title}}<ChevronRight/></button></h3>
   <small v-if="r.cid">{{r.article}}</small>
   <progress v-if="section==='recent'" :value="r.progress" max="1"></progress>
  </article>
  <article v-if="!personal.length" class="empty"><BookOpen/><h3>{{section==='saved'?'阅读时点击书签即可收藏':'还没有阅读记录'}}</h3><button @click="section='all'">浏览资料</button></article>
 </template>
 <template v-else>
 <div v-if="hasFilters" class="row"><small>{{[applied.Query,applied.Account,applied.Court,applied.Cause,applied.Since].filter(Boolean).join(' · ')}} · {{total}} 条</small>
 <button @click="query={};sort='';search(false)">清除条件</button></div>
 <article v-for="r in results.slice(0,20)" :key="r.id+'-'+r.case_id">
 <div class="row result-meta"><span class="tag">{{r.case_id?'案例':r.kind}}</span><span class="tag origin-tag">{{sourceName(r)}}</span><small>{{publication(r)}}</small></div>
 <h3><button class="result-title" @click="read(r.id,r.case_id,applied.Query)"><span><Highlight :text="r.title||r.article" :query="applied.Query"/></span> <ChevronRight/></button></h3>
 <p class="snippet"><Highlight :text="r.summary" :query="applied.Query"/></p>
 <div class="result-foot"><small><Highlight :text="[r.court,r.docket,r.cause,r.title&&r.article].filter(Boolean).join(' · ')" :query="applied.Query"/></small>
 <a v-if="r.url" :href="r.url" target="_blank" rel="noreferrer">{{r.source_id==='2'?'官网原文':r.source_id==='3'?'转载页':'原文'}}<ArrowUpRight/></a>
 <button v-if="+r.copies>1" :aria-expanded="!!r.copiesList" @click="expandSources(r)">{{r.copiesList?'收起来源':'另有 '+(r.copies-1)+' 个来源'}}</button></div>
 <div v-for="o in r.copiesList" class="result-foot source-copy" :key="o.id">
  <span class="tag origin-tag">{{sourceName(o)}}</span><small>{{publication(o)}} · {{o.title}}</small>
  <button @click="read(o.id,o.case_id,applied.Query)">阅读</button>
  <a v-if="o.url" :href="o.url" target="_blank" rel="noreferrer">原文<ArrowUpRight/></a>
 </div>
 </article>
 <article v-if="!results.length" class="empty"><BookOpen/><h3>{{busy?'正在检索…':applied.Account?'该公众号暂无匹配的已入库原文':total===0&&hasFilters?'没有符合条件的资料':'资料库还没有文章'}}</h3>
 <button v-if="applied.Account" @click="change('jobs')">查看采集任务</button><button v-else-if="!hasFilters" @click="dialog='import'">导入文章</button></article>
 <div v-if="total>20" class="row"><button :disabled="!page||busy" @click="search(false,page-1,applied)">上一页</button><small>{{page+1}} / {{Math.ceil(total/20)}}</small><button :disabled="busy||results.length<=20" @click="search(false,page+1,applied)">下一页</button></div>
 </template>
 </section>
 <aside><article><h2>馆藏概览</h2><div class="stats"><div v-for="(name,k) in {articles:'文章',cases:'案例',laws:'法条'}" :key="k"><b>{{info.counts[k]||0}}</b>{{name}}</div></div>
</article>
 <article><h2><Clock3/>最近搜索<button class="push" v-if="shelf.history.length" @click="clearHistory('history')"><small>清空</small></button></h2><button class="history" v-for="h in shelf.history" :key="h.id" @click="previous(h)">{{[h.query,h.account,h.court,h.cause,h.since_date].filter(Boolean).join(' · ')}}</button>
 <small v-if="!shelf.history?.length">暂无搜索记录</small></article></aside></div>
</main>
<main v-else-if="view==='codes'" class="law-shelf">
 <div class="row"><div><h1>法规库</h1><small>本地收录 {{catalogue.filter(b=>b.Downloaded).length}} 份 · 每周自动检查<span v-if="nextCheck"> · 下次 {{nextCheck}}</span></small></div>
 <input v-model="lawQuery" type="search" aria-label="搜索法规名称" placeholder="输入法律、法规或司法解释名称"></div>
 <details class="law-gaps" v-if="coverage?.Gaps.length">
  <summary>引用缺口 · {{coverage.Gaps.length}} 条 <small>共识别 {{coverage.Total}} 条不同引用</small></summary>
  <div v-for="r in coverage.Gaps" :key="r.Name+r.Number">
   <span>《{{r.Name}}》{{r.Number}} <small>{{r.Reason}} · {{r.Count}} 篇引用</small></span>
   <button @click="read(r.Article,r.Case)" :title="r.Title">查看引用原文 <ChevronRight/></button>
  </div>
 </details>
 <small v-else-if="coverage?.Total && !busy" class="coverage-ok">已识别的 {{coverage.Total}} 条不同引用均可定位</small>
 <div class="shelf-grid">
  <article v-for="book in visibleBooks" :key="book.Name">
   <button v-if="book.Downloaded" @click="openBook({name:book.Name})">
    <span class="shelf-cover"><BookOpen/></span>
    <span><span class="book-name">{{book.Name}}</span><small>{{book.Edition}} · {{book.Total}} 条</small><small v-if="book.Checked" class="book-checked">最近检查 {{book.Checked.slice(0,10)}}</small><small v-if="book.Issue" class="check-issue">{{book.Issue}} · 本地版可读</small></span>
    <ChevronRight/>
   </button>
   <a v-else :href="book.URL" target="_blank" rel="noreferrer">{{book.Name}} · {{book.Issue||'等待下载'}}，查看发布页<ArrowUpRight/></a>
  </article>
 </div>
 <p v-if="!busy && !visibleBooks.length">没有匹配的文献。</p>
 <p>每周检查已收录版本的发布页。正文变化时保留本地版并提示。收录内容不含附件及对照表。</p>
</main>
<main v-else>
 <div class="row"><h1>采集任务</h1><button @click="run(refresh)"><RotateCw/>刷新</button></div>
 <p v-if="info.stats">累计入库 {{info.counts.articles}} 篇　今日入库 {{info.stats.today}} 篇　采集中 {{info.stats.active}} 篇　待处理 {{info.stats.failed}} 篇</p>
 <section class="channels" aria-label="微信公众号">
  <div class="row"><h2>微信公众号 <small>{{accounts.length}} 个</small></h2><small>点选账号查看原文</small></div>
  <div v-if="info.collector" class="collector-line"><span class="tag">{{info.collector.Online?(info.collector.Paused?'已暂停':'在线'):'暂未连接'}}</span><span>Windows · {{info.collector.Account||'全部账号'}}</span> <span>待正文 {{info.collector.Pending}} · 待上送 {{info.collector.Ready}}</span><small>最近报告 {{info.collector.Last}}</small></div>
  <p v-else-if="info.wechatIngest"><small>尚未收到 Windows 采集端状态。采集端持续运行时会定期报告进度。</small></p>
  <div class="channel-grid">
   <div v-for="a in accounts" :key="a.name">
   <button @click="accountSearch(a.name)" :disabled="busy">
    <span>{{a.name}}</span><b>{{a.total}} 篇</b>
    <small>{{a.latest?'最新发布 '+a.latest.slice(0,10):'暂无发布日期'}}</small>
   </button>
   <button :disabled="busy||!+a.total" @click="reviewAccount(a.name)">预览清理</button>
   </div>
  </div>
  <article v-if="preview">
   <div class="row"><h3>{{preview.Label}} · 清理规则 {{preview.Version}}</h3><button @click="preview=null">关闭</button></div>
   <p>检查 {{preview.Checked}} 篇，跳过 {{preview.Skipped}} 篇，拟清理 {{preview.Changes.length}} 篇。</p>
   <details v-for="item in preview.Changes" :key="item.ID"><summary>{{item.Title}}</summary><p>保留至：{{item.End}}</p><p>将移除：<del>{{item.Removed}}</del></p></details>
   <button v-if="secureAdmin&&preview.Changes.length" :disabled="busy" @click="applyReview">确认清理</button>
   <small v-if="!secureAdmin">请使用 HTTPS 或本机连接进行管理。</small>
  </article>
 </section>
 <component v-for="s in info.sources?.filter(x=>x.id!=='1'||!info.receiveOnly)" :key="s.id" :is="s.id==='3'?'details':'section'" class="source-options">
 <summary v-if="s.id==='3'">北京日报转载 · 备用来源 <small>累计 {{s.done||0}} 篇 · {{s.enabled==='0'?'已暂停':'近一年'}}</small></summary>
 <article>
 <div class="row"><h2>{{s.id==='3'?'北京日报 · 最高法公众号转载':s.id==='2'?'最高法官网 · 典型案例':'微信公众号'}} · {{s.enabled==='0'?'已暂停':s.message==='未配置订阅地址'?'链接采集':'自动采集'}}</h2>
 <button @click="command(s.enabled==='1'?'disable':'enable',s.id)">{{s.enabled==='1'?'暂停来源':'恢复来源'}}</button></div>
 <div class="row"><span>累计自动入库 {{s.done||0}} 篇<span v-if="+s.manual">　人工完成 {{s.manual}} 篇</span>　排队 {{s.queued||0}} 篇　待处理 {{s.failed||0}} 篇</span></div>
 <p>本次检查：{{rollSummary(s.message)||'等待检查'}}</p>
 <p v-if="s.id==='2'">回补近三年典型案例，之后每 6 小时复查。下一页：{{s.page_no}}。<button v-if="secureAdmin&&s.enabled==='1'" :disabled="busy" @click="run(async()=>{await api('checkCourt');notify('已安排检查')})">立即检查</button></p>
 <p v-else-if="s.id==='3'">每小时查新并检索近一年转载，仅收录署名最高人民法院微信公众号的文章。</p>
 <p v-else>有订阅地址时每小时查新。微信要求访问验证时暂停，不影响官网采集。</p>
 <p v-if="s.enabled==='0' && s.failure==='访问验证'" role="alert">微信要求访问验证，正文下载已暂停。恢复来源后，已暂停的批次还需点击“继续批次”。也可以把已验证的网页另存为 HTML 到 feed 文件夹，系统会自动匹配并入库。</p>
 <small>上次检查 {{s.checked||'暂无'}}　上次自动入库 {{s.last_ok||'暂无'}}　{{s.failure}}　{{s.enabled==='1' && s.due && s.message!=='未配置订阅地址'?'下次检查 '+s.due:''}}</small>
 <small v-if="s.id==='1'&&info.wechatIngest" class="upload-hint">已启用 Windows 公众号上送，网页下载暂停时仍可接收原文。</small>
 </article>
 </component>
 <section ref="jobList" class="job-list" aria-label="任务列表">
 <div class="row job-heading">
   <h2>采集记录 <small>共 {{jobTotal}} 条</small></h2>
   <form @submit.prevent="filterJobs(jobState)"><input type="search" v-model="jobTitle" placeholder="搜索文章标题" aria-label="搜索文章标题" @search="filterJobs(jobState)"><button :disabled="busy">搜索</button></form>
   <select aria-label="筛选采集来源" :value="jobSource" :disabled="busy" @change="filterJobs(jobState,Number($event.target.value))">
    <option value="0">全部来源</option><option value="1">微信公众号</option><option value="2">最高法官网</option><option value="3">公众号转载</option>
   </select>
 </div>
 <div class="job-filters" role="group" aria-label="按任务状态筛选">
  <button v-for="state in jobStates" :key="state" :aria-pressed="jobState===state" :disabled="busy" @click="filterJobs(state)">
   {{state||'全部'}} <span>{{jobCounts[state]||0}}</span>
  </button>
 </div>
 <p v-if="jobState==='已暂停'" class="pause-hint">这里显示因来源或批次暂停而无法继续的待采集任务。</p>
 <article v-if="!jobs.length" class="empty">{{busy?'正在加载…':jobState||jobSource?'没有符合筛选条件的任务':'暂无采集任务'}}
 <button v-if="!busy&&(jobState||jobSource)" @click="filterJobs('',0)">清除筛选</button></article>
 <article v-for="j in jobs" :key="j.article_id" class="job-card">
 <div class="row job-meta">
  <span class="tag" :class="{blocked:isPaused(j)||j.state==='待处理'}">{{j.state}}</span>
  <span class="tag origin-tag">{{sourceNames[j.source_id]}}</span><small>{{publication(j)}}</small>
  <small v-if="isPaused(j)">{{[j.enabled==='0'?'来源':'',j.paused==='1'?'批次':''].filter(Boolean).join('和')}}已暂停</small>
  <small class="push">{{[j.reason,j.attempts!=='0'?'已尝试 '+j.attempts+' 次':''].filter(Boolean).join(' · ')}}</small>
 </div>
 <h3><a :href="j.url" rel="noreferrer" target="_blank">{{j.title||j.url}}<ArrowUpRight/></a></h3>
 <small v-if="j.final_url&&j.url!==j.final_url">最终地址 {{j.final_url}}</small>
 <div class="row job-actions">
 <button v-if="j.state!=='采集中'" @click="j.title?read(j.article_id):edit(j.article_id)">{{j.title?'查看资料':'手动补录'}}</button>
 <small v-if="onWindows(j)&&canRemove(j)">等待 Windows 上送原文</small>
 <template v-if="!onWindows(j)">
 <button v-if="j.state==='待处理'" @click="command('retry',j.article_id)">重试</button>
 <button v-if="canRemove(j)||j.state==='采集中'" @click="command(j.paused==='1'?'resume':'pause',j.batch_id)">{{j.paused==='1'?'继续':'暂停'}}批次</button>
 <button v-if="j.state==='待处理'" @click="command('retryBatch',j.batch_id)">重试本批失败项</button>
 </template>
 <button v-if="canRemove(j)" class="delete-job" :disabled="busy" @click="removeJob(j)"><Trash2/>删除任务</button>
 </div>
 </article>
 <div v-if="jobPages>1" class="row">
  <button :disabled="busy||!jobPage" @click="filterJobs(jobState,jobSource,jobPage-1)">上一页</button>
  <small>第 {{jobPage+1}} / {{jobPages}} 页</small>
  <button :disabled="busy||jobPage+1>=jobPages" @click="filterJobs(jobState,jobSource,jobPage+1)">下一页</button>
 </div>
 </section>
</main>
</div>
<Reader v-if="reading" v-bind="reading" :editing="!!dialog" @statute="openBook" @close="leaveReader" @edit="editReading"/>
<LawBook v-if="lawTarget" :target="lawTarget" :api="api" @close="closeBook"/>
<div v-if="error||notice" role="alert" :class="['toast',{error}]" @click="error=notice=''">{{error||notice}}{{error?' ×':''}}</div>
<div v-if="dialog" class="shade" @click.self="dialog==='import' && (dialog='')">
 <section role="dialog" aria-modal="true" :class="['panel',dialog]">
 <div class="row"><h2>{{dialog==='import'?'导入文章':'编辑文章与案例'}}</h2><button aria-label="关闭" @click="dialog='';error=''"><X/></button></div>
 <form v-if="dialog==='import'" @submit.prevent="enqueue">
 <p>{{info.receiveOnly?'此处支持最高法官网案例链接。微信公众号文章请在 Windows 采集端添加。':'支持批量粘贴近一年最高人民法院公众号或官网案例链接，每行一条。'}}</p>
 <textarea required rows="7" v-model="urls" :placeholder="info.receiveOnly?'https://www.court.gov.cn/zixun/xiangqing/…':'https://mp.weixin.qq.com/s/…'"></textarea>
 <div class="row"><button type="button" @click="edit()"><FileText/>手动录入</button><button class="primary" :disabled="busy">加入采集队列</button></div>
 </form>
 <form v-else @submit.prevent="save">
 <p>文章来源 · {{draft.URL?.startsWith('https://www.court.gov.cn/')?'最高人民法院官网':draft.Author?.includes('转载')?draft.Author:'微信公众号'}} <a v-if="draft.URL" :href="draft.URL" target="_blank" rel="noreferrer">{{draft.URL.startsWith('https://xinwen.bjd.com.cn/')?'查看转载页':'查看原文'}} ↗</a></p>
 <label>文章链接<input v-model="draft.URL" :readonly="!!draft.ID" placeholder="可选"></label>
 <label>文章标题<input required v-model="draft.Title"></label>
 <div class="grid"><label>作者<input v-model="draft.Author"></label><label>发布时间<input placeholder="YYYY-MM-DD" v-model="draft.Published"></label><label>文章类型<input v-model="draft.Kind"></label></div>
 <label>入库原文（首次保存后只读，供核对）<textarea rows="7" :readonly="!!draft.Revision" v-model="draft.Original" placeholder="粘贴正文后点击清洗并提取"></textarea></label>
 <details v-if="draft.Images?.length"><summary>图片地址（{{draft.Images.length}}）</summary><p v-for="img in draft.Images" :key="img">{{img}}</p></details>
 <div class="row"><button type="button" @click="extract" :disabled="!draft.Original">清洗并提取</button><button type="button" @click="draft.Cleaned=draft.Original">用入库原文还原阅读版</button></div>
 <label>阅读版（可修改，用于展示和检索）<textarea required rows="8" v-model="draft.Cleaned"></textarea></label>
 <label>文章法条（同一法律可用顿号连写，不同法律分行）<textarea :value="draft.Laws?.join('\n')" @input="draft.Laws=$event.target.value.split('\n')" placeholder="《民法典》第十条"></textarea></label>
 <h2>关联案例 · {{draft.Cases.length}}</h2>
 <p>同案号自动关联已有记录，修改共享案例会同步影响关联文章。移除仅解除本篇关联。</p>
 <details class="case-edit" v-for="(c,i) in draft.Cases" :key="c.ID||'new'+i" :open="!c.ID || c.ID===editingCase">
 <summary>{{i+1}}. {{c.Title||'新增案例'}}</summary>
 <div class="grid"><label v-for="(name,k) in fields" :key="k">{{name}}<input v-model="c[k]"></label></div>
 <label v-for="(name,k) in paragraphs" :key="k">{{name}}<textarea v-model="c[k]"></textarea></label>
 <label>案例法条（同一法律可用顿号连写，不同法律分行）<textarea :value="c.Laws?.join('\n')" @input="c.Laws=$event.target.value.split('\n')"></textarea></label>
 <div class="row"><button type="button" @click="draft.Cases.splice(i,1)">移除案例</button></div>
 </details>
 <button type="button" @click="draft.Cases.push({})"><Plus/>添加案例</button>
 <div class="row footer"><button :disabled="busy" class="primary">保存资料</button></div>
 </form></section></div>
</template>

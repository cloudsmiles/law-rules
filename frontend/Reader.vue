<script setup>
import { computed, ref, onMounted, onBeforeUnmount, onUnmounted, nextTick, watch } from 'vue'
import {shelf,bookmark,remember,readHash} from './personal.js'
import {connected,track,notePrefix,syncError} from './sync.js'
import {noteDiff} from './sync-state.js'
import TextHit from './Highlight.vue'
import {citationMatcher} from './find.js'
import { ChevronUp, ChevronDown, Search, Bookmark, NotebookPen, Link2, Highlighter, ArrowLeft, ArrowUpRight, ChevronLeft, ChevronRight, BookOpen, List, PencilLine, X, Minus, Plus, FileText } from 'lucide-vue-next'
import { caseMetadata, caseSections, caseTitle, formatLines, linesOf, webLinks } from './reading.js'
import { markElement, useWechatLayout } from './wechatReading.js'
import LinkedText from './LinkedText.vue'
import ThemeSwitch from './ThemeSwitch.vue'
import { linkCitations, splitLaw, sameContent, resolveName } from './statutes.js'
import './reader.css'

const props = defineProps({ article: Object, caseId: Number, keyword:String, editing: Boolean })
const emit = defineEmits(['close', 'edit','statute'])
const cases = computed(() => props.article.Cases || [])
const current = ref(props.caseId)
const index = computed(() => cases.value.findIndex(c => c.ID === current.value))
const selected = computed(() => cases.value[index.value])
const original = ref(false)
const sheet = ref(null)
const scroller = ref(null)
const toolbar = ref(null)
const headline = ref(null)
const progress = ref(0)
const size = ref(18)
try {
  const saved = Number(localStorage.getItem('law-font'))
  if ([16,18,20,22,24].includes(saved)) size.value = saved
} catch { /* 浏览器可禁用本地存储 */ }

const source = computed(() => props.article.URL?.startsWith('https://www.court.gov.cn/') ? '最高人民法院官网' : (props.article.Author||'微信公众号'))
const sections = computed(() => caseSections(props.article.Cleaned, cases.value))
const caseLines = computed(() => selected.value?.ReadingPart ? linesOf(selected.value.ReadingPart) : sections.value.get(current.value))
const title = computed(() => selected.value ? caseTitle(selected.value.Title) : props.article.Title)
const titleParts = computed(() => {
  const parts = title.value.split('——')
  return selected.value && parts.length === 2 && parts.every(s => s.trim()) ? parts : [title.value]
})
const textFields = { Facts:'基本案情', Focus:'争议焦点', Reasoning:'裁判理由', Outcome:'裁判结果', Holding:'裁判要旨' }
const paragraphs = computed(() => Object.entries(textFields).filter(([k]) => selected.value?.[k]))
const laws = computed(() => (selected.value || props.article).Laws || [])
const standalone = computed(() => selected.value && !caseLines.value && paragraphs.value.length > 0)
const wechat = computed(()=>useWechatLayout(props.article))
const blocks = computed(() => {
  if (standalone.value) return paragraphs.value.flatMap(([key,label]) => [
    {type:'section', text:label}, ...formatLines(linesOf(selected.value[key]),false,'','',wechat.value)
  ])
  const a = props.article
  return formatLines(caseLines.value || linesOf(original.value ? a.Original : a.Cleaned || a.Original), original.value, a.Formatted, a.Cleaned, wechat.value)
})
const references=computed(()=>linkCitations(blocks.value,laws.value))
const showVersions=computed(()=>props.article.Original && (wechat.value || !sameContent(props.article.Original,props.article.Cleaned)))
const isReprintURL=computed(()=>props.article.URL?.startsWith('https://xinwen.bjd.com.cn/'))
const reprint=computed(()=>props.article.Author?.includes('转载') && (selected.value ? [selected.value] : cases.value).map(c=>webLinks(c.Origin||'').find(p=>p.href)?.href).find(Boolean))
const metadata=computed(()=>caseMetadata(selected.value,props.article,blocks.value,isReprintURL.value ? null : reprint.value))
function showLaw(label){
  const law=splitLaw(label)
  if(!law)return
  const edition=value=>{
    const name=splitLaw(value).name
    return props.article.LawNames?.[value]||props.article.LawNames?.[name]||resolveName(name,props.article.Cleaned)
  }
  law.name=edition(label)
  const related=(references.value.groups.get(label)||[label]).filter(value=>edition(value)===law.name).map(value=>({
    no:splitLaw(value).no, hits:references.value.hits.get(value)||[]
  }))
  const hits=related.flatMap(r=>r.hits)
  emit('statute',{...law,hits,related,locate(i){
    const dest=document.getElementById(hits[i]?.anchor)
    if(!dest)return
    dest.scrollIntoView({block:'center'})
    dest.focus({preventScroll:true})
    dest.animate?.([{backgroundColor:getComputedStyle(dest).getPropertyValue('--flash')},{backgroundColor:'transparent'}],{duration:2200})
  }})
}
const words = computed(() => blocks.value.reduce((n,b) => n + b.text.replace(/\s/g,'').length,0))
const tabTitle = document.title
const opener = document.activeElement

const entry=computed(()=>({id:props.article.ID,cid:selected.value?.ID||0,hash:readHash(props.article.ID,selected.value?.ID),title:title.value,article:props.article.Title}))
const isSaved=computed(()=>shelf.value.saved.some(item=>item.hash===entry.value.hash))
const finding=ref(!!props.keyword),needle=ref(props.keyword||''),input=ref(null)
const activeWord=computed(()=>finding.value?needle.value.trim():'')
const matchesRef=computed(()=>citationMatcher(activeWord.value,props.article.Cleaned,props.article.LawNames))
const hitCount=ref(0),hitIndex=ref(0)
let hits=[]
function locateHit(delta=0){
 if(!hits.length)return
 hits[hitIndex.value]?.removeAttribute('aria-current')
 hitIndex.value=(hitIndex.value+delta+hits.length)%hits.length
 const el=hits[hitIndex.value]
 el.setAttribute('aria-current','true')
 el.scrollIntoView({block:'center',inline:'nearest'})
}
function findAll(){
 hits[hitIndex.value]?.removeAttribute('aria-current')
 hits=activeWord.value?[...scroller.value.querySelectorAll('.paper mark')]:[]
 hitCount.value=hits.length;hitIndex.value=0
 locateHit()
 paint()
 measure()
}
function toggleFind(){
 finding.value=!finding.value
 if(finding.value)nextTick(()=>{input.value?.focus();input.value?.select()})
}
watch([finding,needle],findAll,{flush:'post'})
const memoOpen=ref(false),memo=ref(''),marks=ref([]),picked=ref(null),memoError=ref(false)
const noteKey=()=> notePrefix+entry.value.hash
const blocksInView=()=>[...scroller.value?.querySelectorAll('.prose > *')||[]]
let saveTimer,restoring=false,feedbackTimer
const feedback=ref('')
function message(text){
 clearTimeout(feedbackTimer)
 feedback.value=text
 feedbackTimer=setTimeout(()=>feedback.value='',2200)
}
function persistNotes(){
 try{
  const key=noteKey()
  const previous=JSON.parse(localStorage.getItem(key)||'{}')
  if(memo.value||marks.value.length)localStorage.setItem(key,JSON.stringify({note:memo.value,marks:marks.value}))
  else localStorage.removeItem(key)
  track(noteDiff(entry.value.hash,previous,{note:memo.value,marks:marks.value}))
  memoError.value=false
 }catch{memoError.value=true}
}
function noteText(event){memo.value=event.target.value;persistNotes()}
function selection(){
 picked.value=null
 if(original.value||props.editing||document.querySelector('.law-book[open]'))return
 const sel=window.getSelection()
 if(!sel?.rangeCount||sel.isCollapsed)return
 const range=sel.getRangeAt(0)
 const blocks=blocksInView()
 const items=[]
 for(let i=0;i<blocks.length;i++){
  const el=blocks[i]
  if(!range.intersectsNode(el))continue
  const prefix=document.createRange()
  prefix.selectNodeContents(el)
  let start=0,end=el.textContent.length
  if(el.contains(range.startContainer)){prefix.setEnd(range.startContainer,range.startOffset);start=prefix.toString().length}
  if(el.contains(range.endContainer)){prefix.setEnd(range.endContainer,range.endOffset);end=prefix.toString().length}
  const quote=el.textContent.slice(start,end)
  if(quote.trim())items.push({i,start,quote})
 }
 if(items.length)picked.value=items
}
function position(mark){
 const el=markElement(blocksInView(),mark,wechat.value)
 if(!el)return
 const start=el.textContent.startsWith(mark.quote,mark.start)?mark.start:el.textContent.indexOf(mark.quote)
 if(start<0)return
 const walker=document.createTreeWalker(el,NodeFilter.SHOW_TEXT)
 const range=document.createRange()
 let offset=0,node
 while((node=walker.nextNode())){
   const end=offset+node.length
   if(start>=offset&&start<end)range.setStart(node,start-offset)
   if(start+mark.quote.length<=end){range.setEnd(node,start+mark.quote.length-offset);return range}
   offset=end
 }
}
function paint(){
 const css=window.CSS?.highlights
 if(!css)return
 css.delete('law-mark')
 if(original.value||!marks.value.length)return
 const ranges=marks.value.map(position).filter(Boolean)
 if(ranges.length)css.set('law-mark',new Highlight(...ranges))
}
function addMark(){
 for(const m of picked.value||[]){
  if(!marks.value.some(x=>m.i===x.i&&m.start===x.start&&m.quote===x.quote))marks.value.push(m)
 }
 persistNotes()
 window.getSelection()?.removeAllRanges()
 picked.value=null
 paint()
 message(memoError.value?'当前浏览器无法保存划线':'已添加到本机笔记')
}
function removeMark(i){marks.value.splice(i,1);persistNotes();paint()}
async function locateMark(m){
 if(original.value){original.value=false;await nextTick();paint()}
 const range=position(m)
 if(!range){message('正文已修改，保留了原摘录');return}
 memoOpen.value=false
 await nextTick()
 range.startContainer.parentElement.scrollIntoView({block:'center'})
}
function storePosition(){
 clearTimeout(saveTimer)
 if(!restoring&&!original.value)remember(entry.value,progress.value)
}
function onScroll(){
 measure()
 if(!restoring&&!original.value){clearTimeout(saveTimer);saveTimer=setTimeout(storePosition,400)}
}
function refreshNotes(){
 let data
 try{data=JSON.parse(localStorage.getItem(noteKey()))}catch{}
 memo.value=data?.note||''
 marks.value=Array.isArray(data?.marks)?data.marks:[]
 nextTick(paint)
}
function storageNotes(event){
 if(!event.key||event.key===noteKey())refreshNotes()
}
function restore(){
 restoring=true
 clearTimeout(saveTimer)
 picked.value=null;memoOpen.value=false
 refreshNotes()
 const previous=shelf.value.recent.find(item=>item.hash===entry.value.hash)
 history.replaceState(history.state,'',entry.value.hash)
 const el=scroller.value
 el.scrollTop=!original.value&&previous?previous.progress*Math.max(0,el.scrollHeight-el.clientHeight):0
 measure()
 restoring=false
 findAll()
 storePosition()
}
async function copyLink(){
 try{
  if(navigator.clipboard?.writeText) await navigator.clipboard.writeText(location.href)
  else {
   const field=document.createElement('textarea')
   field.value=location.href
   field.style.cssText='position:fixed;left:0;top:0;opacity:0'
   document.body.appendChild(field)
   try{field.select();if(!document.execCommand('copy'))throw Error()}finally{field.remove()}
  }
  message('已复制当前阅读链接')
 }catch{message('可从浏览器地址栏复制当前链接')}
}
function measure() {
  const el = scroller.value
  if (!el) return
  const length = el.scrollHeight - el.clientHeight
  progress.value = length > 0 ? Math.min(1, Math.max(0, el.scrollTop / length)) : 1
}
function resize(delta) {
  const el = scroller.value
  const top = el.getBoundingClientRect().top
  const anchor = [...el.querySelectorAll('.prose > *')].find(p => p.getBoundingClientRect().bottom > top)
  const offset = anchor?.getBoundingClientRect().top - top
  size.value = Math.max(16, Math.min(24, size.value + delta))
  try { localStorage.setItem('law-font', String(size.value)) } catch { /* 当前页仍可调节 */ }
  nextTick(() => {
    if (offset <= 0) el.scrollTop += anchor.getBoundingClientRect().top - top - offset
    measure()
  })
}
function revealChapter(){
  const active = scroller.value.querySelector('.chapters [aria-current="true"]')
  if (active && active.offsetWidth) active.scrollIntoView({block:'nearest'})
}
function choose(id = 0, raw = false) {
  storePosition()
  sheet.value?.close()
  current.value = id
  original.value = raw
  nextTick(() => {
    restore()
    headline.value?.focus({preventScroll:true})
    revealChapter()
    measure()
  })
}
function escape(event) {
  if (event.key !== 'Escape' || props.editing || sheet.value?.open || document.querySelector('.law-book[open]')) return
  if(finding.value){toggleFind();return}
  emit('close')
}
function showMenu() {
  sheet.value.showModal()
  sheet.value.querySelector('[aria-current="true"]')?.scrollIntoView({block:'nearest'})
}
watch(title, value => {document.title = value + ' · 法研'}, {immediate:true})
onBeforeUnmount(storePosition)
onMounted(() => {
  restore()
  document.addEventListener('selectionchange',selection)
  window.addEventListener('pagehide',storePosition)
  window.addEventListener('law-reload',refreshNotes)
  window.addEventListener('storage',storageNotes)
  revealChapter()
  measure()
  toolbar.value.focus({preventScroll:true})
  window.addEventListener('resize',measure)
  window.addEventListener('keydown',escape)
})
onUnmounted(() => {
  document.removeEventListener('selectionchange',selection)
  window.removeEventListener('pagehide',storePosition)
  window.removeEventListener('law-reload',refreshNotes)
  window.removeEventListener('storage',storageNotes)
  window.CSS?.highlights?.delete('law-mark')
  clearTimeout(saveTimer);clearTimeout(feedbackTimer)
  window.removeEventListener('resize',measure)
  window.removeEventListener('keydown',escape)
  document.title = tabTitle
  nextTick(() => opener?.focus({preventScroll:true}))
})
</script>

<template>
<div class="reader" role="dialog" aria-modal="true" aria-labelledby="reading-title" :inert="editing" :style="{'--reading-size':size+'px'}">
  <div class="reader-tools">
    <div class="reader-actions">
      <button class="return" ref="toolbar" @click="emit('close')"><ArrowLeft/>返回</button>
      <button aria-label="文内查找" title="文内查找" :aria-pressed="finding" @click="toggleFind"><Search/></button>
      <button class="save-item" :aria-pressed="isSaved" :aria-label="isSaved?'取消收藏':'收藏'" :title="isSaved?'取消收藏':'收藏'" @click="bookmark(entry)"><Bookmark/><span class="wide">{{isSaved?'已收藏':'收藏'}}</span></button>
      <button aria-label="阅读笔记" title="阅读笔记" :aria-pressed="memoOpen" @click="memoOpen=!memoOpen"><NotebookPen/><span class="wide">笔记</span></button>
      <button aria-label="复制当前链接" title="复制当前链接" @click="copyLink"><Link2/></button>
      <ThemeSwitch compact/>
      <div class="font-size" aria-label="正文字号">
        <button aria-label="缩小字号" :disabled="size<=16" @click="resize(-2)"><Minus/></button>
        <span aria-live="polite">{{size}}<span class="unit">号</span></span>
        <button aria-label="放大字号" :disabled="size>=24" @click="resize(2)"><Plus/></button>
      </div>
      <button aria-label="编辑" @click="emit('edit',selected?.ID)"><PencilLine/><span class="edit-label">编辑</span></button>
    </div>
    <div class="read-progress" :style="{transform:'scaleX('+progress+')'}"></div>
  </div>
  <div v-if="finding" class="reader-find" role="search" aria-label="文内查找">
    <input type="search" ref="input" placeholder="查找正文或案号" aria-label="文内关键词" maxlength="500" v-model="needle" @keydown.enter.prevent="locateHit($event.shiftKey?-1:1)"/>
    <small role="status">{{hitCount?(hitIndex+1)+' / '+hitCount:activeWord?'本页无匹配':''}}</small>
    <button aria-label="上一处" title="上一处" @click="locateHit(-1)" :disabled="!hitCount"><ChevronUp/></button>
    <button aria-label="下一处" title="下一处" @click="locateHit(1)" :disabled="!hitCount"><ChevronDown/></button>
    <button aria-label="关闭查找" @click="toggleFind"><X/></button>
  </div>
  <section v-if="memoOpen" class="memo-panel" aria-label="我的笔记">
    <div class="row"><strong>我的笔记</strong><small>{{memoError?'保存失败，请检查浏览器空间':connected?(syncError?'同步待重试':'已开启加密同步'):'仅保存在此浏览器'}}</small><button @click="memoOpen=false" aria-label="收起笔记"><X/></button></div>
    <textarea rows="3" aria-label="笔记内容" placeholder="记录想法，自动保存…" :value="memo" @input="noteText"></textarea>
    <small v-if="!marks.length">选中阅读版正文可添加划线。</small>
    <div class="mark-row" v-for="(m,i) in marks" :key="i"><button @click="locateMark(m)">{{m.quote}}</button><button aria-label="删除划线" @click="removeMark(i)"><X/></button></div>
  </section>
  <button class="mark-action" v-if="picked" @pointerdown.prevent @click="addMark"><Highlighter/>划线</button>
  <div class="reader-feedback" role="status" v-if="feedback">{{feedback}}</div>
  <div ref="scroller" class="read-scroll" @scroll.passive="onScroll">
    <div class="read-layout" :class="{'no-cases':!cases.length}">
      <article class="paper" :key="current + '-' + original">
        <div class="kicker">
          <span>{{selected ? '案例 '+String(index+1).padStart(2,'0') : original?'入库原文':'文章全文'}}</span>
          <span v-if="article.Published">{{article.Published.slice(0,10)}}</span>
          <span>{{words.toLocaleString()}} 字</span>
        </div>
        <h1 ref="headline" id="reading-title" tabindex="-1"><TextHit :text="titleParts[0]" :query="activeWord"/></h1>
        <div v-if="titleParts[1]" class="case-name"><TextHit :text="titleParts[1]" :query="activeWord"/></div>
        <div class="byline">
          <span>{{article.Author || source}}</span>
          <a v-if="article.URL" :href="article.URL" target="_blank" rel="noreferrer" :aria-label="isReprintURL?'查看北京日报转载页':'查看原文 · '+source">{{isReprintURL?'转载页':reprint?'微信原文':'来源网页'}}<ArrowUpRight/></a>
          <a v-if="reprint && !isReprintURL" :href="reprint" target="_blank" rel="noreferrer">转载页<ArrowUpRight/></a>
        </div>
        <dl v-if="metadata.length" class="case-meta">
          <div v-for="field in metadata" :key="field.label">
            <dt>{{field.label}}</dt><dd><LinkedText :text="field.value" :query="activeWord"/></dd>
          </div>
        </dl>
        <button v-if="selected" class="collection" @click="choose()"><BookOpen/><span><TextHit :text="article.Title" :query="activeWord"/></span><ChevronRight/></button>
        <template v-else-if="showVersions">
          <div class="switch-text">
            <button :aria-pressed="!original" @click="choose()">阅读版</button>
            <button :aria-pressed="original" @click="choose(0,true)">核对入库原文</button>
          </div>
          <div v-if="original || !wechat" class="extraction">{{original?'首次入库时保存的正文，保留当时的断行和文字，供核对。':'阅读版会清理部分推广语、调整排版，也可能包含人工修订。'}}</div>
        </template>
        <div v-if="standalone" class="extraction">以下为案例整理内容，可在文章全文中核对。</div>
        <div v-else-if="selected && !caseLines" class="extraction">未能单独定位本案，以下显示文章全文。</div>
        <div class="prose" :class="{'wechat-prose':wechat && !original,'source-prose':wechat && original}">
          <template v-for="(b,i) in references.lines" :key="i">
          <div v-if="b.type==='docket'" class="docket-row">
            <span class="docket-stage">{{b.stage}}</span>
            <div><div class="docket-court"><TextHit :text="b.court" :query="activeWord"/></div><span class="docket-number"><TextHit :text="b.number" :query="activeWord"/></span></div>
          </div>
          <component v-else :is="b.type==='section'?'h2':b.type==='case'?'h3':/^h[1-6]$|^blockquote$/.test(b.type)?b.type:'p'" :class="{'reading-item':b.type==='li','reading-row':b.cells,'reading-case':b.type==='case'}" :data-marker="b.marker">
            <span v-for="(group,k) in b.groups || [b.parts]" :key="k" :class="{'reading-cell':b.cells}">
            <template v-for="(part,j) in group" :key="j">
              <button v-if="part.label" class="law-link" :id="part.anchor" :aria-label="part.label" :title="part.label" @click="showLaw(part.label)"><mark v-if="matchesRef(part.label)">{{part.text}}</mark><TextHit v-else :text="part.text" :query="activeWord"/></button>
              <component v-else :is="part.bold?'strong':'span'"><LinkedText :text="part.text" :query="activeWord"/></component>
            </template>
            </span>
          </component>
          </template>
        </div>
        <div v-if="references.labels.length" class="citations">
          <h2>关联法条</h2>
          <button v-for="law in references.labels" :key="law" @click="showLaw(law)"><span>{{law}}</span><ChevronRight/></button>
        </div>
        <div v-if="cases.length" class="read-end">
          <button @click="choose(index>0 ? cases[index-1].ID : 0)" :disabled="!selected"><ChevronLeft/>{{index>0?'上一案':'文章全文'}}</button>
          <button @click="choose(cases[index+1]?.ID)">{{!selected?'开始阅读案例':index+1===cases.length?'文章全文':'下一案'}}<ChevronRight/></button>
        </div>
      </article>
      <aside v-if="cases.length" class="chapters">
        <h2><List/>本文目录 <small>{{cases.length}} 个案例</small></h2>
        <div class="chapter-list">
          <button :aria-current="!selected" @click="choose()"><FileText/>文章全文</button>
          <button v-for="(c,i) in cases" :key="c.ID" :aria-current="c.ID===current" @click="choose(c.ID)">
            <span>{{String(i+1).padStart(2,'0')}}</span><span :title="c.Title">{{caseTitle(c.Title)}}</span>
          </button>
        </div>
      </aside>
    </div>
  </div>
  <div v-if="cases.length" class="mobile-controls">
    <button :disabled="!selected" @click="choose(index>0 ? cases[index-1].ID : 0)"><ChevronLeft/>{{index>0?'上一案':'全文'}}</button>
    <button @click="showMenu"><List/>目录 <span v-if="selected">{{index+1}} / {{cases.length}}</span></button>
    <button @click="choose(cases[index+1]?.ID)">{{!selected?'第一案':index+1===cases.length?'全文':'下一案'}}<ChevronRight/></button>
  </div>
  <dialog ref="sheet" class="chapter-sheet" aria-label="本文目录" @click.self="sheet.close()">
    <div class="sheet-title"><h2>本文目录 · {{cases.length}} 个案例</h2><button aria-label="关闭目录" @click="sheet.close()"><X/></button></div>
    <div class="chapter-list">
      <button :aria-current="!selected" @click="choose()"><FileText/>文章全文</button>
      <button v-for="(c,i) in cases" :key="c.ID" :aria-current="c.ID===current" @click="choose(c.ID)">
        <span>{{String(i+1).padStart(2,'0')}}</span><span>{{caseTitle(c.Title)}}</span>
      </button>
    </div>
  </dialog>
</div>
</template>

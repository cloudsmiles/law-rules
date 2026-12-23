<script setup>
import { computed, ref, onMounted, onUnmounted, nextTick, watch } from 'vue'
import { ArrowLeft, ArrowUpRight, ChevronLeft, ChevronRight, BookOpen, List, PencilLine, X, Minus, Plus, FileText } from 'lucide-vue-next'
import { caseMetadata, caseSections, caseTitle, formatLines, linesOf, webLinks } from './reading.js'
import LinkedText from './LinkedText.vue'
import ThemeSwitch from './ThemeSwitch.vue'
import { linkCitations, splitLaw, sameContent, resolveName } from './statutes.js'
import './reader.css'

const props = defineProps({ article: Object, caseId: Number, editing: Boolean })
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

const source = computed(() => props.article.URL?.startsWith('https://www.court.gov.cn/') ? '最高人民法院官网' : '最高人民法院公众号')
const sections = computed(() => caseSections(props.article.Cleaned, cases.value))
const caseLines = computed(() => sections.value.get(current.value))
const title = computed(() => selected.value ? caseTitle(selected.value.Title) : props.article.Title)
const titleParts = computed(() => {
  const parts = title.value.split('——')
  return selected.value && parts.length === 2 && parts.every(s => s.trim()) ? parts : [title.value]
})
const textFields = { Facts:'基本案情', Focus:'争议焦点', Reasoning:'裁判理由', Outcome:'裁判结果', Holding:'裁判要旨' }
const paragraphs = computed(() => Object.entries(textFields).filter(([k]) => selected.value?.[k]))
const laws = computed(() => (selected.value || props.article).Laws || [])
const standalone = computed(() => selected.value && !caseLines.value && paragraphs.value.length > 0)
const blocks = computed(() => {
  if (standalone.value) return paragraphs.value.flatMap(([key,label]) => [
    {type:'section', text:label}, ...formatLines(linesOf(selected.value[key]))
  ])
  const a = props.article
  return formatLines(caseLines.value || linesOf(original.value ? a.Original : a.Cleaned || a.Original), original.value)
})
const references=computed(()=>linkCitations(blocks.value,laws.value))
const showVersions=computed(()=>props.article.Original && !sameContent(props.article.Original,props.article.Cleaned))
const isReprintURL=computed(()=>props.article.URL?.startsWith('https://xinwen.bjd.com.cn/'))
const reprint=computed(()=>props.article.Author?.includes('转载') && (selected.value ? [selected.value] : cases.value).map(c=>webLinks(c.Origin||'').find(p=>p.href)?.href).find(Boolean))
const metadata=computed(()=>caseMetadata(selected.value,props.article,blocks.value,isReprintURL.value ? null : reprint.value))
function showLaw(label){
  const law=splitLaw(label)
  if(!law)return
  law.name=resolveName(law.name,props.article.Cleaned)
  const related=(references.value.groups.get(label)||[label]).map(value=>({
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
  sheet.value?.close()
  current.value = id
  original.value = raw
  nextTick(() => {
    scroller.value.scrollTop = 0
    headline.value?.focus({preventScroll:true})
    revealChapter()
    measure()
  })
}
function escape(event) {
  if (event.key !== 'Escape' || props.editing || sheet.value?.open || document.querySelector('.law-book[open]')) return
  emit('close')
}
function showMenu() {
  sheet.value.showModal()
  sheet.value.querySelector('[aria-current="true"]')?.scrollIntoView({block:'nearest'})
}
watch(title, value => {document.title = value + ' · 法研'}, {immediate:true})
onMounted(() => {
  revealChapter()
  measure()
  toolbar.value.focus({preventScroll:true})
  window.addEventListener('resize',measure)
  window.addEventListener('keydown',escape)
})
onUnmounted(() => {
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
      <ThemeSwitch compact/>
      <div class="font-size" aria-label="正文字号">
        <button aria-label="缩小字号" :disabled="size<=16" @click="resize(-2)"><Minus/></button>
        <span aria-live="polite">{{size}}<span class="unit">号</span></span>
        <button aria-label="放大字号" :disabled="size>=24" @click="resize(2)"><Plus/></button>
      </div>
      <button aria-label="编辑" @click="emit('edit',selected?.ID)"><PencilLine/>编辑</button>
    </div>
    <div class="read-progress" :style="{transform:'scaleX('+progress+')'}"></div>
  </div>
  <div ref="scroller" class="read-scroll" @scroll.passive="measure">
    <div class="read-layout" :class="{'no-cases':!cases.length}">
      <article class="paper" :key="current + '-' + original">
        <div class="kicker">
          <span>{{selected ? '案例 '+String(index+1).padStart(2,'0') : original?'入库原文':'文章全文'}}</span>
          <span v-if="article.Published">{{article.Published.slice(0,10)}}</span>
          <span>{{words.toLocaleString()}} 字</span>
        </div>
        <h1 ref="headline" id="reading-title" tabindex="-1">{{titleParts[0]}}</h1>
        <div v-if="titleParts[1]" class="case-name">{{titleParts[1]}}</div>
        <div class="byline">
          <span>{{article.Author || source}}</span>
          <a v-if="article.URL" :href="article.URL" target="_blank" rel="noreferrer" :aria-label="isReprintURL?'查看北京日报转载页':'查看原文 · '+source">{{isReprintURL?'转载页':reprint?'微信原文':'来源网页'}}<ArrowUpRight/></a>
          <a v-if="reprint && !isReprintURL" :href="reprint" target="_blank" rel="noreferrer">转载页<ArrowUpRight/></a>
        </div>
        <dl v-if="metadata.length" class="case-meta">
          <div v-for="field in metadata" :key="field.label">
            <dt>{{field.label}}</dt><dd><LinkedText :text="field.value"/></dd>
          </div>
        </dl>
        <button v-if="selected" class="collection" @click="choose()"><BookOpen/><span>{{article.Title}}</span><ChevronRight/></button>
        <template v-else-if="showVersions">
          <div class="switch-text">
            <button :aria-pressed="!original" @click="choose()">阅读版</button>
            <button :aria-pressed="original" @click="choose(0,true)">核对入库原文</button>
          </div>
          <div class="extraction">{{original?'首次入库时保存的正文，保留当时的推广语和文字，供核对。':'阅读版会清理部分推广语、调整排版，也可能包含人工修订。'}}</div>
        </template>
        <div v-if="standalone" class="extraction">以下为案例整理内容，可在文章全文中核对。</div>
        <div v-else-if="selected && !caseLines" class="extraction">未能单独定位本案，以下显示文章全文。</div>
        <div class="prose">
          <template v-for="(b,i) in references.lines" :key="i">
          <div v-if="b.type==='docket'" class="docket-row">
            <span class="docket-stage">{{b.stage}}</span>
            <div><div class="docket-court">{{b.court}}</div><span class="docket-number">{{b.number}}</span></div>
          </div>
          <component v-else :is="b.type==='section'?'h2':b.type==='case'?'h3':'p'">
            <template v-for="(part,j) in b.parts" :key="j">
              <button v-if="part.label" class="law-link" :id="part.anchor" :aria-label="part.label" :title="part.label" @click="showLaw(part.label)">{{part.text}}</button>
              <LinkedText v-else :text="part.text"/>
            </template>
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

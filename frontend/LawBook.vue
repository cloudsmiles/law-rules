<script setup>
import {ref,computed,nextTick,onMounted,onUnmounted} from 'vue'
import {ArrowUpRight,ChevronLeft,ChevronRight,Search,BookOpen,List,MapPin,X,Download} from 'lucide-vue-next'
import {toNo,lookupNumbers,buildOutline} from './statutes.js'
import {readBook,readHash} from './personal.js'
import ThemeSwitch from './ThemeSwitch.vue'

const props=defineProps({target:Object,api:Function})
const emit=defineEmits(['close'])
const dialog=ref(null),body=ref(null),query=ref(''),error=ref(''),book=ref(null)
const pos=ref(0), menu=ref(false), pending=ref(true)
const size=ref(18)
const clauses=computed(()=>book.value?.Clauses||[])
const current=computed(()=>clauses.value[pos.value])
const tree=computed(()=>buildOutline(clauses.value))
const outline=computed(()=>tree.value.paths)
const expanded=ref(new Set()), indexPane=ref(null)
const visible=computed(()=>tree.value.rows.filter(row=>row.parents.every(id=>expanded.value.has(id))))
const hasHeadings=computed(()=>tree.value.rows.some(r=>!r.article))
function toggleNode(id){
 if(expanded.value.has(id))expanded.value.delete(id)
 else expanded.value.add(id)
}
function openIndex(follow){
 query.value=''
 menu.value=true
 if(follow && pos.value>=0){
   expanded.value=new Set(outline.value[pos.value].parents)
   nextTick(()=>indexPane.value?.querySelector('[aria-current="location"]')?.scrollIntoView({block:'center'}))
 }
}
function toggleIndex(){
 if(query.value){openIndex(true);return}
 if(menu.value)menu.value=false
 else openIndex(true)
}
function showResults(){
 menu.value=true
 if(!query.value.trim())openIndex(true)
 else nextTick(()=>{if(indexPane.value)indexPane.value.scrollTop=0})
}
const matches=computed(()=>{
 const q=query.value.trim()
 if(!q)return []
 const numbers=lookupNumbers(q,book.value.Name)
 return clauses.value.flatMap((c,i)=>{
   const hit=c.Body.indexOf(q)
   if(numbers.length ? !numbers.some(no=>isNo(c,no)) : hit<0 && !outline.value[i].label.includes(q))return []
   return [{i,label:!numbers.length&&hit===-1?outline.value[i].label:c.Body.slice(Math.max(0,hit-10),Math.max(hit,0)+50)}]
 })
})
function canonicalNo(no){
 return toNo(no.replace(/[、.．]$/,''))||no
}
function isNo(c,no){return canonicalNo(c.No)===canonicalNo(no)}
const related=computed(()=>(props.target.related||[]).map(ref=>({
  ...ref,position:clauses.value.findIndex(c=>isNo(c,toNo(ref.no)||ref.no))
})))
const cited=computed(()=>related.value.find(ref=>ref.position===pos.value)||related.value.find(ref=>ref.no===props.target.no))
function saveText(){
 const {Name,Edition,Source,URL,Downloaded,Clauses}=book.value
 const lines=[Name,Edition,Source,URL,'收录时间 '+Downloaded,'收录条文正文，不含附件及对照表。']
 for(const c of Clauses){
   lines.push('',...(c.Headings||[]),c.No+'　'+c.Body)
 }
 const blob=new Blob(['\uFEFF',lines.join('\n').replaceAll('\n','\r\n')],{type:'text/plain;charset=utf-8'})
 const file=document.createElement('a')
 file.href=window.URL.createObjectURL(blob)
 file.download=Name+'（'+Edition+'）.txt'
 document.body.appendChild(file)
 file.click()
 file.remove()
 setTimeout(()=>window.URL.revokeObjectURL(file.href),30000)
}
const linked=ref(null),loadingLinks=ref(false),linkError=ref('')
let linkSeq=0
async function reverseLookup(page=0){
 const seq=++linkSeq
 loadingLinks.value=true;linkError.value=''
 try{
  const query='《'+book.value.Name+'》'+canonicalNo(current.value.No)
  const data=await props.api('library',{Filter:{Query:query,Page:page,StrictEdition:true}})
  if(seq===linkSeq)linked.value=data
 }catch(e){if(seq===linkSeq)linkError.value=e.message}
 finally{if(seq===linkSeq)loadingLinks.value=false}
}
function jump(i){
 linkSeq++;linked.value=null;loadingLinks.value=false;linkError.value=''
 pos.value=i
 menu.value=false
 query.value=''
 nextTick(()=>{body.value.scrollTop=0;body.value.focus({preventScroll:true})})
}
function search(){
 if(matches.value.length===1)jump(matches.value[0].i)
 else menu.value=true
}
const close=()=>emit('close')
onMounted(async()=>{
 try{size.value=Number(localStorage.getItem('law-font'))||18}catch{}
 dialog.value.showModal()
 try{
   book.value=await readBook(props.api,props.target.name)
   if(props.target.no){
     pos.value=clauses.value.findIndex(c=>isNo(c,toNo(props.target.no)||props.target.no))
     if(pos.value<0)error.value='这个版本中未匹配到对应条号，请核对引用版本。'
   }else openIndex(false)
 }catch(e){error.value=e.message}
 finally{pending.value=false}
})
onUnmounted(()=>dialog.value?.close())
</script>

<template>
<dialog ref="dialog" aria-labelledby="book-title" class="law-book" @cancel.prevent="close" @click.self="close">
 <section class="book-window">
  <div class="book-head">
    <div>
     <h2 id="book-title">{{book?.Name||target.name}}</h2>
     <div class="book-meta" v-if="book">{{book.Edition}} · {{book.Source}}
       <a :href="book.URL" target="_blank" rel="noreferrer">发布页<ArrowUpRight/></a>
       <button class="save-law" @click="saveText"><Download/>导出整份 TXT</button>
     </div>
    </div>
    <div class="book-tools"><ThemeSwitch compact/><button aria-label="关闭法条" @click="close"><X/></button></div>
  </div>
  <div class="book-search" v-if="book">
   <button :aria-pressed="menu" @click="toggleIndex"><List/>目录</button>
   <form @submit.prevent="search">
    <input type="search" aria-label="条号或关键词" placeholder="输入条号或关键词，如 278" v-model="query" @input="showResults">
    <button aria-label="查找法条"><Search/></button>
   </form>
  </div>
  <div v-if="book && related.length>1 && !menu" class="joined-laws" aria-label="同处引用的法条">
    <button v-for="ref in related" :key="ref.no" :disabled="ref.position<0"
     :aria-pressed="ref.position===pos" @click="jump(ref.position)">{{ref.no}}</button>
  </div>
  <div v-if="menu" class="clause-index" ref="indexPane">
   <template v-if="query.trim()">
    <p v-if="!matches.length">未找到条文，请检查条号或换个关键词。</p>
    <button v-for="hit in matches" :key="hit.i" @click="jump(hit.i)">
      <span>{{hit.label}}</span><small>{{clauses[hit.i].No}}</small>
    </button>
   </template>
   <template v-else>
    <div v-if="hasHeadings" class="toc-tools">
     <span>点击标题展开 · 点击条号阅读</span>
     <button v-if="expanded.size" @click="expanded.clear();indexPane.scrollTop=0">全部收起</button>
     <button v-else @click="expanded=new Set(tree.rows.filter(r=>r.rank<2).map(r=>r.id))" v-show="tree.rows.some(r=>r.rank<2)">展开至章</button>
    </div>
    <div v-for="row in visible" :key="row.id" class="toc-line" :style="{'--depth':row.parents.length}" :data-depth="row.parents.length">
     <button v-if="row.article" class="toc-article" :aria-current="pos===row.i?'location':undefined" @click="jump(row.i)">
      <small>{{clauses[row.i].No}}</small><span>{{row.label}}</span>
     </button>
     <template v-else>
      <button class="toc-toggle" :aria-expanded="expanded.has(row.id)" @click="toggleNode(row.id)">
       <ChevronRight/><span>{{row.label}}</span>
      </button>
      <button class="toc-range" :aria-label="'前往'+clauses[row.i].No" @click="jump(row.i)">{{row.range}}</button>
     </template>
    </div>
   </template>
  </div>
  <div v-else ref="body" class="book-body" tabindex="-1" :style="{fontSize:size+'px'}">
    <p v-if="pending">正在打开本地法规…</p>
    <template v-else-if="current">
     <small v-if="outline[pos].path">{{outline[pos].path}}</small>
     <h3>{{current.No}}</h3>
     <p v-for="(p,i) in current.Body.split('\n')" :key="i">{{p}}</p>
     <small>所示为本地收录版本。适用时请核对案件发生时间及相关修订。</small>
     <div class="related-cases">
      <button v-if="!linked" @click="reverseLookup()" :disabled="loadingLinks"><Search/>{{loadingLinks?'检索中…':'查找引用本条的案例'}}</button>
      <small v-if="linkError">{{linkError}}</small>
      <template v-if="linked">
       <h4>{{linked.Total?'引用本条的资料 · '+linked.Total:'本库暂无引用本条的资料'}}</h4>
       <a v-for="r in linked.Items.slice(0,20)" :key="r.id+'-'+r.case_id" :href="readHash(r.id,r.case_id)" target="_blank" rel="noopener">{{r.title||r.article}}<ArrowUpRight/></a>
       <div class="row" v-if="linked.Total>20"><button :disabled="!linked.Page||loadingLinks" @click="reverseLookup(linked.Page-1)">上一页</button><button :disabled="linked.Items.length<=20||loadingLinks" @click="reverseLookup(linked.Page+1)">下一页</button></div>
      </template>
     </div>
    </template>
    <template v-else>
      <h3>{{target.no}}</h3>
      <p>{{error}}</p>
      <template v-if="target.hits?.length"><small>案例中的引用段落</small><p>{{target.hits[0].excerpt}}</p></template>
    </template>
  </div>
  <div v-if="cited?.hits.length" class="reference-row">
   <MapPin/>定位文中引用
   <button v-for="(hit,i) in cited.hits" :key="hit.anchor" @click="emit('close',target.hits.findIndex(h=>h.anchor===hit.anchor))">第 {{i+1}} 处</button>
  </div>
  <div v-if="book && menu" class="book-nav">
    <small>{{query.trim()?'找到 '+matches.length+' 条':'共 '+book.Total+' 条'}}</small>
    <button @click="jump(Math.max(0,pos))"><BookOpen/>{{pos<=0?'从头阅读':'继续阅读'}}</button>
  </div>
  <div v-else-if="book" class="book-nav">
    <button :disabled="pos<=0" @click="jump(pos-1)"><ChevronLeft/>上一条</button>
    <button @click="openIndex(true)"><List/>定位目录</button>
    <button :disabled="pos>=clauses.length-1" @click="jump(pos+1)">下一条<ChevronRight/></button>
  </div>
 </section>
</dialog>
</template>

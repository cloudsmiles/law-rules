import test from 'node:test'
import {linkCitations} from './statutes.js'
test('表格加粗及引用不改变列数',()=>{
  const law='《民法典》第一条'
  const row=formatLines(['甲乙'+law],false,'|**甲**|乙'+law+'|')
  const [b]=linkCitations(row,[law]).lines
  assert.deepEqual(b.bold,[[0,1]])
  assert.equal(b.groups.length,2)
  assert.equal(b.groups[1][1].label,law)
})
test('阅读结构只能修饰原文，不能添加脚本或替换内容',()=>{
  const blocks=formatLines(['专题','审理','重点内容','基本案情','法院认为'],false,'# 专题\n## 审理\n**重点**内容\n<script>恶意</script>')
  assert.deepEqual(blocks.map(b=>b.type),['h1','h2','text','section','section'])
  assert.deepEqual(blocks[2].bold,[[0,2]])
  assert.equal(blocks[3].text,'基本案情')
  assert.equal(formatLines(['专题'],true,'# 专题')[0].type,'text')
})
import assert from 'node:assert/strict'
import { caseMetadata, caseSections, caseTitle, formatLines, paragraphsOf, webLinks } from './reading.js'

test('不重复显示正文案号、法院、案例属性和已有的转载链接',()=>{
  const url='https://example.org/story'
  const a={Title:'典型案例',Author:'最高人民法院微信公众号（北京日报客户端转载）'}
  const c={Docket:'(2023)浙03知民初468号',Court:'浙江省温州市中级人民法院',Attribute:'典型',Origin:'最高人民法院微信公众号 · 北京日报客户端转载 '+url}
  const blocks=formatLines(['【案号】','一审：浙江省温州市中级人民法院（2023）浙03知民初468号'])
  assert.deepEqual(caseMetadata(c,a,blocks,url),[])
  assert.deepEqual(caseMetadata(null,a,blocks),[])
})
test('补充录入的短字段与独立出处保留，叙述中推测的法院不放在标题下',()=>{
  const c={Revision:1,Docket:'（2026）甲民初5号',Court:'李某向人民法院',Origin:'案卷 https://example.org/other'}
  const a={Cleaned:'李某向人民法院提出申请。'}
  assert.deepEqual(caseMetadata(c,a,[]),[{label:'案号',value:c.Docket},{label:'原始出处',value:c.Origin}])
})

test('案例出处保留来源、查询参数和周围标点，支持多个网址',()=>{
  const first='https://xinwen.bjd.com.cn/content/s6a421c59e4b03fa51a8096e1.html'
  const second='https://example.org/abc(1)?a=1&b=2#detail'
  const text='最高人民法院微信公众号 · 北京日报客户端转载 '+first+'，另见 ('+second+')。'
  const parts=webLinks(text)
  assert.deepEqual(parts.filter(p=>p.href).map(p=>p.href),[first,second])
  assert.equal(parts.map(p=>p.text).join(''),text)
  const plain='javascript:alert(1) https:// https://a@b.com'
  assert.deepEqual(webLinks(plain),[{text:plain}])
})

const cases = [{ ID: 10, Title: '案例一 · 甲案' }, { ID: 11, Title: '案例二 · 乙案' }]
test('断行的案号标题合并，按原顺序显示一审二审，不改写相邻文字',()=>{
  const a='一审：浙江省温州市中级人民法院（2023）浙03知民初468号'
  const b='二审：最高人民法院（2024）最高法知民终896号'
  const lines=['【典型意义】','正文。','【案','','号','】',a,b,'案例三',a]
  const result=formatLines(lines)
  assert.deepEqual(result.map(x=>x.type),['section','text','section','docket','docket','case','text'])
  assert.equal(result[2].text,'【案号】')
  assert.equal(result[3].court,'浙江省温州市中级人民法院')
  assert.equal(result[4].number,'（2024）最高法知民终896号')
  assert.deepEqual(formatLines(['【案号】','再审：案号暂缺']).map(x=>x.text),['【案号】','再审：案号暂缺'])
  assert.equal(formatLines(lines,true)[2].text,'【案号】')
})
const sample = '目录\n案例一　甲案\n案例二　乙案\n案例一\n甲案\n基本案情\n甲的案情。\n案例二\n乙案\n一、裁判结果\n乙的结果。'

test('同篇多案忽略目录，案例间的内容保持独立', () => {
  const sections = caseSections(sample, cases)
  assert.deepEqual(sections.get(10), ['基本案情','甲的案情。'])
  assert.deepEqual(sections.get(11), ['一、裁判结果','乙的结果。'])
  assert.equal(caseTitle(cases[1].Title), '乙案')
  assert.equal(caseTitle('案例二审程序'), '案例二审程序')
})

test('无法匹配标题或只提供目录时不猜测案例内容', () => {
  assert.equal(caseSections('目录\n案例一　甲案\n案例二　乙案', cases).size, 0)
  assert.equal(caseSections(sample, [...cases, {ID:12,Title:'新案'}]).size, 0)
  assert.equal(caseSections('一篇普通文章', []).size, 0)
})

test('短标题与内联标题分级显示，保留法律正文', () => {
  const blocks = formatLines(['一、基本案情','当事人提出请求。','裁判结果：维持原判。'])
  assert.deepEqual(blocks.map(b=>b.type),['section','text','section','text'])
  assert.equal(blocks.at(-1).text, '维持原判。')
  assert.equal(formatLines(['裁判结果：维持原判。'],true)[0].text, '裁判结果：维持原判。')
})

test('只在长段落的句末增加换段，不截断引文', () => {
  const quote = '“'+'当事人称。'.repeat(42)+'”'
  const text = quote + '法院予以审查。'+'不予支持。'.repeat(60)
  const parts = paragraphsOf(text)
  assert.ok(parts.length>1)
  assert.ok(parts[0].includes(quote))
  assert.equal(parts.join(''),text)
  assert.deepEqual(paragraphsOf('短段落。'), ['短段落。'])
})
test('括号编号重启时排除目录与分组断行',()=>{
 const list=[{ID:1,Title:'（一）甲某被追责案例'},{ID:2,Title:'（一）乙某被保护案例'}]
 const raw='目录\n（一）甲某被追责案例\n（一）乙某被保护案例\n一、司法责任典型案例\n（一）甲某被追责案例\n【基本情况】\n甲\n二、保护依法履职典型案\n例\n（一）乙某被保护案例\n【基本情况】\n乙'
 const sections=caseSections(raw,list)
 assert.deepEqual(sections.get(1),['【基本情况】','甲'])
 assert.deepEqual(sections.get(2),['【基本情况】','乙'])
})

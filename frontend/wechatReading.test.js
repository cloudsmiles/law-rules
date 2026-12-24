import assert from 'node:assert/strict'
import test from 'node:test'
import {formatLines,linesOf} from './reading.js'
import {linkCitations} from './statutes.js'
import {markElement,useWechatLayout} from './wechatReading.js'

const read=(text,formatted='')=>formatLines(linesOf(text),false,formatted,text,true)
const same=(blocks,text)=>assert.equal(blocks.map(b=>b.text).join('').replace(/\s/g,''),text.replace(/\s/g,''))

test('限制在微信来源并尊重手工录入的正文',()=>{
  const article={URL:'https://mp.weixin.qq.com/s/example',Original:'甲\n乙\n尾注',Cleaned:'甲\n乙',Revision:3}
  assert.equal(useWechatLayout(article),true)
  assert.equal(useWechatLayout({...article,URL:'https://mp.weixin.qq.com.fake/s/test'}),false)
  assert.equal(useWechatLayout({...article,Reviewed:true}),false)
  assert.equal(useWechatLayout({...article,Cleaned:'甲\n手动修改'}),false)
  assert.equal(useWechatLayout({...article,Cleaned:'甲乙尾注'}),false)
})

test('段号发生变化时仅按唯一摘录恢复划线位置',()=>{
  const a={textContent:'甲公司与乙公司签订合同。'},b={textContent:'诉讼请求。'}
  assert.equal(markElement([a,b],{i:5,quote:'签订合同'},true),a)
  assert.equal(markElement([a,b],{i:5,quote:'公司'},true),undefined)
  assert.equal(markElement([a,b],{i:5,quote:'签订合同'},false),undefined)
})

test('微信控件拆出的年月日、金额和标点合回完整句，入库原文原样保留',()=>{
  const text='【案情介绍】\n2016\n年\n7\n月\n1\n日，陈某与\n公司\n签订合同\n。\n陈某要求公司支付\n2023\n年的年终奖人民币\n25000\n元。'
  const result=read(text)
  assert.deepEqual(result.map(b=>b.type),['section','text','text'])
  assert.equal(result[1].text,'2016年7月1日，陈某与公司签订合同。')
  assert.equal(result[2].text,'陈某要求公司支付2023年的年终奖人民币25000元。')
  assert.equal(formatLines(linesOf(text),true,'',text,true).map(b=>b.text).join('\n'),text)
  assert.equal(formatLines(linesOf(text)).length,linesOf(text).length)
  same(result,text)
})

test('编号标题、栏目、附标题和条文各自独立',()=>{
  const text='01\n“\n府院联动\n”服务保障营商环境\n——以强制管理盘活资源\n基本\n案情\n某公司申请执行。\n2\n处理结果\n双方达成和解。\n【\n典\n型\n意\n义\n】\n第一条\n维护合法权益。\n第二条\n保障权利。'
  const result=read(text)
  assert.deepEqual(result.map(b=>b.type),['case','h4','section','text','section','text','section','text','text'])
  assert.equal(result[0].text,'01　“府院联动”服务保障营商环境')
  assert.equal(result[6].text,'【典型意义】')
  assert.deepEqual(result.at(-1).bold,[[0,3]])
  same(result,text)
})

test('案例编号的正文引用不提升为标题，案号和分案边界独立',()=>{
  const text='案例二\n、\n案例三\n，明确审查标准。\n案例一\n：\n某公司买卖合同纠纷案\n基本案情\n甲某申请仲裁。\n【案\n号\n】\n一审：甲人民法院（2025）甲民初4号\n二审：乙人民法院（2026）乙民终5号'
  const result=read(text)
  assert.deepEqual(result.map(b=>b.type),['text','case','section','text','section','docket','docket'])
  assert.equal(result[0].text,'案例二、案例三，明确审查标准。')
  assert.equal(result[1].text,'案例一：某公司买卖合同纠纷案')
  same(result,text)
})

test('恢复被断开的法名和条号后仍可单独选择法条',()=>{
  const text='法条链接\n依据《中华人民\n共和国民法典》\n第五百七十七条\n、\n第五百八十四条作出判决。'
  const blocks=read(text)
  const laws=['《中华人民共和国民法典》第五百七十七条','《中华人民共和国民法典》第五百八十四条']
  assert.deepEqual([...linkCitations(blocks,laws).hits.keys()],laws)
  same(blocks,text)
})

test('旧稿只有系统补写的栏目样式时仍需恢复段落',()=>{
  const text='案例一\n田某拒不执行判决案\n——\n依法惩治拒执犯罪\n基本案情\n被执行人田某，\n2021年7月，\n向原告偿还借款\n49万元及利息。'
  const result=read(text,text.replace('基本案情','## 基本案情'))
  assert.deepEqual(result.map(b=>b.type),['case','h4','h2','text'])
  assert.equal(result.at(-1).text,'被执行人田某，2021年7月，向原告偿还借款49万元及利息。')
  same(result,text)
})

test('可信段落和强调信息优先，旧样式只能修饰匹配当前正文的行',()=>{
  const text='自定义标题\n甲方\n乙方\n部分重点原文\n需要说明的内容\n第一项\n甲乙'
  const markup='## 自定义标题\n甲方\n乙方\n部分**重点**原文\n> 需要说明的内容\n- 第一项\n|甲|乙|'
  const result=read(text,markup)
  assert.deepEqual(result.map(b=>b.type),['h2','text','text','text','blockquote','li','tr'])
  assert.deepEqual(result[3].bold,[[2,4]])
  assert.equal(read('正文','## 外来标题')[0].text,'正文')
  assert.equal(read('法律提示','**法律提示**')[0].type,'section')
  same(result,text)
})

test('独立的诉讼过程不与下一段合并，编号法规不会把含有案字的普通条款当案例',()=>{
  const text='诉讼过程\n2026年1月，某法院开庭审理。\n一、某地法院《审理指南》（法释〔\n2020\n〕\n17\n号）\n27、对于需要通过司法鉴定查明案件事实的，法院可以要求当事人说明。\n28、当事人可以提出异议。'
  const result=read(text)
  assert.deepEqual(result.map(b=>b.type),['section','text','section','text','text'])
  same(result,text)
})

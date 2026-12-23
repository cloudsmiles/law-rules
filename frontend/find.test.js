import test from 'node:test'
import assert from 'node:assert/strict'
import {matchedParts,citationMatcher} from './find.js'
import {caseSections,caseTitle,formatLines} from './reading.js'
test('正文检索按字面匹配并保留用户输入',()=>{
 assert.deepEqual(matchedParts('甲[.*]乙[.*]','[.*]'),['甲','[.*]','乙','[.*]',''])
 assert.deepEqual(matchedParts('（2024）最高法知民终896号','(2024)最高法知民终896号'),['','（2024）最高法知民终896号',''])
 assert.deepEqual(matchedParts('a.B','A.b'),['','a.B',''])
})
test('刑法条号与文章中并列的三条分别匹配',()=>{
 const match=citationMatcher('《中华人民共和国刑法》第383条、第三百八十五条、第三百八十六条','')
 assert.equal(match('《刑法》第三百八十三条'),true)
 assert.equal(match('《刑法》第三百八十六条'),true)
 assert.equal(match('《刑法》第三百八十四条'),false)
 assert.equal(match('《民法典》第三百八十五条'),false)
})
test('目录文字和文中案例标题不同，定位仍然准确',()=>{
 for(const title of ['【案例一】甲案','案例一（入库编号：D2026-01）甲案','一、甲某等人诉乙案——某某','改革案例第209号 · 甲案','案事例一 · 甲案']){
  const body='案例一：甲案\n'+title.replace(' · ','\n')+'\n【基本案情】\n内容'
  assert.deepEqual(caseSections(body,[{ID:7,Title:title}]).get(7),['【基本案情】','内容'],title)
  assert.ok(!caseTitle(title).includes('入库编号'))
 }
})
test('阿拉伯数字目录和多审级案号按案展示',()=>{
 const cases=[{ID:1,Title:'1.某企业产权纠纷案【诉讼】'},{ID:2,Title:'2.供用电合同纠纷案'}]
 const row='二审：最高人民法院（2025）最高法知民终417号'
 const text=[...cases.map(c=>c.Title),cases[0].Title,row,'【基本案情】','第一案正文',cases[1].Title,'基本案情','第二案正文'].join('\n')
 const parts=caseSections(text,cases)
 assert.deepEqual(parts.get(1),[row,'【基本案情】','第一案正文'])
 assert.equal(caseTitle(cases[1].Title),'供用电合同纠纷案')
 assert.equal(formatLines(parts.get(1))[0].type,'docket')
})
test('历史版本的检索能高亮原文中未写年份的引文',()=>{
 const label='《中华人民共和国海商法》第一百七十二条'
 const hit=citationMatcher('《中华人民共和国海商法（1992年通过）》第172条','',{[label]:'中华人民共和国海商法（1992年通过）'})
 assert.equal(hit(label),true)
 assert.equal(hit('《中华人民共和国海商法》第一百八十一条'),false)
})

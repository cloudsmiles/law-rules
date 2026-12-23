import test from 'node:test'
import assert from 'node:assert/strict'
import {matchedParts,citationMatcher} from './find.js'
import {caseSections,caseTitle} from './reading.js'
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

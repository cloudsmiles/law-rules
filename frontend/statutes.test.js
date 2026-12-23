import test from 'node:test'
import assert from 'node:assert/strict'
import {buildOutline,lookupNumbers,linkCitations,resolveName,sameContent,toNo} from './statutes.js'

test('目录按实际层级展开，增补条跟随主条，换编和附则清除上级',()=>{
 const {paths,rows}=buildOutline([
  {No:'第一条',Body:'甲',Headings:['第一编 总则','第一章 原则']},
  {No:'第一条之一',Body:'乙'},
  {No:'第二条',Body:'丙',Headings:['第二编 分则','第一分编 通则','第一章 甲','第一节 乙']},
  {No:'第三条',Body:'丁',Headings:['第二节 丙']},
  {No:'第四条',Body:'戊',Headings:['第二章 丁']},
  {No:'第五条',Body:'己',Headings:['附则']}
 ])
 assert.equal(paths[1].path,'第一编 总则 / 第一章 原则')
 assert.equal(rows[0].range,'第1条–第1条之一')
 assert.equal(paths[2].parents.length,4)
 assert.equal(paths[3].path,'第二编 分则 / 第一分编 通则 / 第一章 甲 / 第二节 丙')
 assert.equal(paths[4].parents.length,3)
 assert.equal(paths[5].path,'附则')
 assert.deepEqual(rows.filter(r=>!r.parents.length).map(r=>r.label),['第一编 总则','第二编 分则','附则'])
 assert.equal(buildOutline([{No:'一、',Body:'独立'}]).rows[0].parents.length,0)
})

test('条号转换保留款外新增条和中间零',()=>{
  assert.equal(toNo('278'),'第二百七十八条')
  assert.equal(toNo('第134条之一'),'第一百三十四条之一')
  assert.equal(toNo('134-1'),'第一百三十四条之一')
  assert.equal(toNo('1010'),'第一千零一十条')
  assert.equal(toNo('1260'),'第一千二百六十条')
  assert.equal(toNo('物业费'),'')
})
test('多次引用独立定位，不将条之一误定位到主条',()=>{
 const law='《中华人民共和国刑法》第一百三十四条'
 const text=law+'之一、'+law+'和'+law
 const refs=linkCitations([{text}],[law])
 assert.equal(refs.hits.get(law).length,2)
 assert.equal(refs.lines[0].parts.map(p=>p.text).join(''),text)
 assert.equal(new Set(refs.hits.get(law).map(h=>h.anchor)).size,2)
})
test('只在原文有明确定义时展开简称',()=>{
 const s='《文件甲》（以下简称《意见》）'
 assert.equal(resolveName('意见',s),'文件甲')
 assert.equal(resolveName('意见',s+'《文件乙》（以下简称《意见》）'),'意见')
 assert.equal(resolveName('意见','《意见》第六条'),'意见')
})
test('仅有空行和缩进差别的版本不重复展示',()=>{
 assert.equal(sameContent('　文章\n\n段落','文章\n段落'),true)
 assert.equal(sameContent('扫码关注\n文章','文章'),false)
})
test('共享法名的并列条文可以分别定位，保留原句且不会越过句号',()=>{
 const text='《中华人民共和国刑法》第三百八十三条、第三百八十五条、第三百八十六条'
 const law='《中华人民共和国刑法》第三百八十三条'
 const refs=linkCitations([{text:text+'。第三条'}],[law])
 const buttons=refs.lines[0].parts.filter(p=>p.label)
 assert.deepEqual(buttons.map(p=>p.text),[law,'第三百八十五条','第三百八十六条'])
 assert.equal(refs.lines[0].parts.map(p=>p.text).join(''),text+'。第三条')
 assert.equal(refs.hits.get('《中华人民共和国刑法》第三百八十五条')[0].anchor,buttons[1].anchor)
 assert.deepEqual(lookupNumbers(text,'中华人民共和国刑法'),['第三百八十三条','第三百八十五条','第三百八十六条'])
 assert.deepEqual(lookupNumbers(text,'中华人民共和国民法典'),[])
})

import {test} from 'node:test'
import assert from 'node:assert/strict'
import {api} from './requests.js'

test('读取限流后最多重试两次，结果仍按 JSON 解析',async()=>{
  const responses=[429,503,200],delays=[]
  const result=await api('statute',{Label:'刑法'},async(url,options)=>{
    assert.equal(url,'./api/statute')
    assert.equal(JSON.parse(options.body).Label,'刑法')
    return new Response('{"ok":true}',{status:responses.shift()})
  },ms=>delays.push(ms))
  assert.deepEqual(result,{ok:true})
  assert.deepEqual(delays,[400,1100])
})
test('读取失败有上限，修改、删除和带记录的搜索只发一次',async()=>{
  for(const [action,data,count]of [['detail',{},3],['save',{},1],['deleteJob',{},1],['library',{Filter:{Record:true}},1]]){
    let sent=0
    await assert.rejects(api(action,data,async()=>{
      sent++
      return new Response('<h1>busy</h1>',{status:429})
    },()=>{}),/操作频繁/)
    assert.equal(sent,count)
  }
})

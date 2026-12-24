import test from 'node:test'
import assert from 'node:assert/strict'
import {rollSummary,publication} from './collection.js'

test('右上角只显示发布日期，不回退到案号或入库时间',()=>{
  const row={docket:'（2011）内民二终字第31号',fetched:'2026-12-25'}
  assert.equal(publication(row),'发布日期未知')
  assert.equal(publication({...row,published:'2026-12-24 00:06:00'}),'发布于 2026-12-24')
})

test('区分滚动新闻、匹配、重复和失败',()=>{
  assert.match(rollSummary('检查 105 条，匹配 0 篇，新增 0 篇，跳过 0 篇'),/105 条新闻，未发现/)
  assert.match(rollSummary('检查 105 条，匹配 3 篇，新增 2 篇，跳过 1 篇'),/新增 2 篇，已有 1 篇/)
  assert.equal(rollSummary('检查失败'),'检查失败')
})

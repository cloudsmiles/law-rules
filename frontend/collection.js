export function publication({published}) {
  return published ? `发布于 ${published.slice(0,10)}` : '发布日期未知'
}

export function rollSummary(message) {
  if(message?.includes('；')) {
    const [roll,...history]=message.split('；')
    return [rollSummary(roll),...history].join('；')
  }
  const match=/^检查 (\d+) 条，匹配 (\d+) 篇，新增 (\d+) 篇，跳过 (\d+) 篇$/.exec(message)
  if(!match) return message
  const [,count,hits,added,existing]=match
  return `检查 ${count} 条新闻，`+(hits==='0'?'未发现最高法公众号转载':`新增 ${added} 篇，已有 ${existing} 篇`)
}

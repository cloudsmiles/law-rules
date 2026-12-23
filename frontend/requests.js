// 统一使用 POST，只有明确只读的操作才允许重试。
const reads=new Set(['detail','library','overview','sources','catalogue','coverage','statute','jobs'])
const pause=ms=>new Promise(resolve=>setTimeout(resolve,ms))
export async function api(action,data={},transport=fetch,wait=pause){
  const request={method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(data)}
  for(let attempt=0;;attempt++){
    const res=await transport('./api/'+action,request)
    if(res.ok)return res.json()
    if(res.status===401)throw Error('需要重新打开站点')
    if(res.status===429 || res.status===503){
      if(reads.has(action) && !data.Filter?.Record && attempt<2){
        await res.body?.cancel()
        await wait(attempt===0?400:1100)
        continue
      }
      throw Error(res.status===429?'操作频繁，请稍后重试':'服务暂时繁忙，请稍后重试')
    }
    const message=(await res.text()).trim()
    throw Error(!message || message.startsWith('<')?'请求失败（'+res.status+'），请稍后重试':message)
  }
}

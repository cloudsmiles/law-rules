// 端到端加密。配对码仅在本机生成、展示和使用，不随 API 请求发送。
import nacl from 'tweetnacl'

const utf8=new TextEncoder()
const from64=s=>Uint8Array.from(atob(s),c=>c.charCodeAt(0))
function base64(arr){
 let data=''
 for(let i=0;i<arr.length;i+=8192)data+=String.fromCharCode(...arr.subarray(i,i+8192))
 return btoa(data)
}
const combine=(...arrs)=>{
 const out=new Uint8Array(arrs.reduce((sum,v)=>sum+v.length,0))
 let n=0
 for(const v of arrs){out.set(v,n);n+=v.length}
 return out
}
const payload=(version,data)=>combine(utf8.encode('law-reader-v1/'+version+'/'),data)
export function generateCode(){
 return base64(nacl.randomBytes(32)).replaceAll('+','-').replaceAll('/','_').slice(0,43)
}
export function openVault(code){
 if(!/^[\w-]{43}$/.test(code))throw Error('配对码应为 43 位，请重新复制')
 const seed=from64(code.replaceAll('-','+').replaceAll('_','/')+'=')
 if(base64(seed).slice(0,43).replaceAll('+','-').replaceAll('/','_')!==code)throw Error('配对码无效')
 const keys=nacl.hash(seed)
 const key=keys.slice(0,32)
 const signer=nacl.sign.keyPair.fromSeed(keys.slice(32))
 const ID=base64(signer.publicKey)
 function encode(state,Version){
  const plain=utf8.encode(JSON.stringify(state))
  if(plain.length>1048536)throw Error('同步内容超过 1 MB，本机记录仍保留')
  const nonce=nacl.randomBytes(nacl.secretbox.nonceLength)
  const bytes=combine(nonce,nacl.secretbox(plain,nonce,key))
  const sig=nacl.sign.detached(payload(Version,bytes),signer.secretKey)
  return {ID,Version,Data:base64(bytes),Signature:base64(sig)}
 }
 function decode({Version,Data,Signature}){
  const bytes=from64(Data)
  if(!nacl.sign.detached.verify(payload(Version,bytes),from64(Signature),signer.publicKey))throw Error('同步签名校验失败，未覆盖本机记录')
  const plain=nacl.secretbox.open(bytes.slice(24),bytes.slice(0,24),key)
  if(!plain)throw Error('同步数据解密失败，未覆盖本机记录')
  return JSON.parse(new TextDecoder().decode(plain))
 }
 return {ID,encode,decode}
}

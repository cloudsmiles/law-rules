<script setup>
import {ref,onMounted,watch} from 'vue'
import {Cloud,CloudCheck,CloudOff,RefreshCw,Copy,X,Link2} from 'lucide-vue-next'
import {connected,pending,pairCode,connect,disconnect,syncNow,syncBusy,syncError,lastSync} from './sync.js'
const panel=ref(null),code=ref(''),pair=ref(''),qr=ref(''),message=ref(''),field=ref(null)
const insecure=!window.isSecureContext
const show=()=>{panel.value.showModal();if(connected.value)syncNow()}
const hide=()=>{pair.value='';qr.value='';code.value='';message.value=''}
watch(connected,ok=>{if(!ok)hide()})
onMounted(()=>{
 const m=location.hash.match(/^#pair\/([\w-]{43})$/)
 if(!m)return
 history.replaceState(null,'',location.pathname+location.search)
 if(!connected.value)code.value=m[1]
 else message.value='此浏览器已配对，切换前请先断开。'
 show()
})
async function reveal(){
 const secret=pairCode()
 pair.value=secret
 try{
  const QR=await import('qrcode')
  const img=await QR.default.toDataURL(location.origin+location.pathname+'#pair/'+secret,{width:216,margin:3,errorCorrectionLevel:'M'})
  if(pair.value===secret)qr.value=img
 }catch{message.value='二维码暂不可用，可以复制配对码。'}
}
async function activate(create){
 const value=create?'':code.value.trim().split('#pair/').at(-1)
 if(!create&&!value)return
 message.value=''
 if(await connect(value)){
  code.value=''
  if(create)await reveal()
  else message.value='已配对，阅读记录会自动合并。'
 }
}
async function copy(){
 field.value.select()
 try{
  if(navigator.clipboard?.writeText)await navigator.clipboard.writeText(pair.value)
  else if(!document.execCommand('copy'))throw Error()
  message.value='配对码已复制，请妥善保管。'
 }catch{message.value='请手动复制选中的配对码。'}
}
function unlink(){
 if(!confirm('断开本机同步？本机和云端已有记录都会保留。请先保存配对码，否则可能无法重新连接。'))return
 disconnect();hide()
}
</script>
<template>
 <button class="sync-trigger" aria-label="跨设备同步" @click="show" :title="syncError||'跨设备同步'">
  <CloudOff v-if="syncError"/><CloudCheck v-else-if="connected&&!pending"/><Cloud v-else/><span>同步</span>
 </button>
 <dialog class="sync-window" ref="panel" aria-labelledby="sync-title" @close="hide" @click.self="panel.close()">
  <section>
   <div class="row"><h2 id="sync-title"><Cloud/>跨设备同步</h2><button class="push" aria-label="关闭同步" @click="panel.close()"><X/></button></div>
   <p>同步收藏、最近阅读、阅读进度、笔记和划线。搜索历史只保存在本机。</p>
   <p class="sync-warning" v-if="insecure">本站使用 HTTP，页面可能在传输中被篡改。请仅在可信网络和私人设备上配对，避免记录敏感信息。</p>
   <template v-if="!connected">
    <p>配对后，记录在本机加密再上传。配对码相当于钥匙，任何持有码的人均能读写记录。请勿分享，丢失后无法找回。</p>
    <button class="primary" :disabled="syncBusy" @click="activate(true)">为这台设备创建配对码</button>
    <form @submit.prevent="activate(false)">
     <label>已有配对码<input type="password" v-model="code" placeholder="粘贴另一台设备的配对码" autocomplete="off" maxlength="500"/></label>
     <small>保留双方的不同条目。同一项有冲突时，首次以已配对端为准，之后取最近修改。</small>
     <button :disabled="syncBusy||!code.trim()"><Link2/>连接并合并记录</button>
    </form>
   </template>
   <template v-else>
    <div class="row"><strong>{{syncBusy?'同步中…':pending?'等待同步':lastSync?'上次同步 '+lastSync:'已配对'}}</strong><button @click="syncNow" :disabled="syncBusy"><RefreshCw/>立即同步</button></div>
    <div v-if="pair" class="sync-code">
     <p>请用另一台设备扫码，或在「同步」里粘贴配对码。请勿转发或公开截图。</p>
     <img v-if="qr" :src="qr" alt="设备配对二维码"/>
     <input readonly ref="field" :value="pair" aria-label="本机配对码" @click="field.select()"/>
     <div class="row"><button @click="copy"><Copy/>复制配对码</button><button @click="hide">隐藏</button></div>
    </div>
    <button v-else @click="reveal">查看配对码与二维码</button>
    <p><small>同步上限为 1 MB。断开后两端保留已有记录，停止本机后续同步。</small></p>
    <button class="disconnect" :disabled="syncBusy" @click="unlink">断开本机同步</button>
   </template>
   <p v-if="message||syncError" role="status">{{syncError||message}}</p>
  </section>
 </dialog>
</template>
<style>
.sync-window{border:1px solid var(--line);border-radius:16px;width:min(460px,94vw);color:var(--ink);background:var(--surface);padding:0;max-height:90dvh}
.sync-window::backdrop{background:rgba(0,17,21,.56)}
.sync-window section{padding:20px}
.sync-window p,.sync-window small{font-size:14px;white-space:normal;line-height:1.65;margin:12px 0;color:var(--secondary)}
.sync-window .sync-warning{background:var(--soft);border-left:3px solid #d49737;padding:8px 10px}
.sync-window form{border-top:1px solid var(--line);margin-top:20px;padding-top:16px}
.sync-window form button{display:flex;margin-top:12px;color:var(--green);border:1px solid var(--green)}
.sync-window .sync-code img{display:block;margin:12px auto;max-width:100%;border-radius:8px}
.sync-code input{font:13px monospace}
.sync-window .disconnect{color:var(--muted)}
.sync-window button{min-height:38px}
@media(max-width:880px){.sync-trigger span{display:none}.bar-tools .sync-trigger{padding:5px}}
</style>

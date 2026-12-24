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
 if(!confirm('停止这台设备的同步？已有记录不会删除。请先保存配对码，以便重新连接。'))return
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
   <p>换设备也能接着读。收藏、阅读记录、进度、笔记和划线都会同步，搜索记录除外。</p>
   <p class="sync-warning" v-if="insecure">当前连接不安全。请只在可信网络和自己的设备上配对，不要记录敏感信息。</p>
   <template v-if="!connected">
    <p>第一次用？先创建配对码，再用另一台设备扫码。</p>
    <button class="primary" :disabled="syncBusy" @click="activate(true)">创建配对码</button>
    <form @submit.prevent="activate(false)">
     <label>另一台设备已开启同步？<input type="password" v-model="code" placeholder="粘贴那台设备的配对码" autocomplete="off" maxlength="500"/></label>
     <small>记录会自动合并。如有冲突，首次以另一台设备为准，之后以最新修改为准。</small>
     <button :disabled="syncBusy||!code.trim()"><Link2/>连接并同步</button>
    </form>
    <small>有配对码就能查看和修改你的记录。请勿分享，丢失无法找回。</small>
   </template>
   <template v-else>
    <div class="row"><strong>{{syncBusy?'同步中…':pending?'等待同步':lastSync?'上次同步 '+lastSync:'已配对'}}</strong><button @click="syncNow" :disabled="syncBusy"><RefreshCw/>立即同步</button></div>
    <div v-if="pair" class="sync-code">
     <p>用另一台设备扫码，或在那台设备上打开「同步」并粘贴配对码。不要分享配对码或截图。</p>
     <img v-if="qr" :src="qr" alt="设备配对二维码"/>
     <input readonly ref="field" :value="pair" aria-label="本机配对码" @click="field.select()"/>
     <div class="row"><button @click="copy"><Copy/>复制配对码</button><button @click="hide">隐藏</button></div>
    </div>
    <button v-else @click="reveal">查看配对码与二维码</button>
    <p><small>最多同步 1 MB。断开不会删除已有记录。</small></p>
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

<script setup>
import {computed} from 'vue'
const props=defineProps({text:String,query:String})
const parts=computed(()=>{
 const text=props.text||'',q=props.query?.trim()
 if(!q)return [text]
 const literal=q.replace(/[.*+?^${}()|[\]\\]/g,'\\$&')
 return text.split(new RegExp('('+literal+')','ig'))
})
</script>
<template><template v-for="(part,i) in parts" :key="i"><mark v-if="i%2">{{part}}</mark><template v-else>{{part}}</template></template></template>

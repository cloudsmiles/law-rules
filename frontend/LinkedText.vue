<script setup>
import { webLinks } from './reading.js'
import Highlight from './Highlight.vue'
defineProps({query:String,text:{type:String,required:true}})
</script>

<template>
  <template v-for="(part,i) in webLinks(text)" :key="i">
    <a v-if="part.href" class="web-link" :href="part.href" target="_blank" rel="noopener noreferrer"><Highlight :text="part.text" :query="query"/></a>
    <Highlight v-else :text="part.text" :query="query"/>
  </template>
</template>

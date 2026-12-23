<script setup>
import { webLinks } from './reading.js'
defineProps({text:{type:String,required:true}})
</script>

<template>
  <template v-for="(part,i) in webLinks(text)" :key="i">
    <a v-if="part.href" class="web-link" :href="part.href" target="_blank" rel="noopener noreferrer">{{part.text}}</a>
    <template v-else>{{part.text}}</template>
  </template>
</template>

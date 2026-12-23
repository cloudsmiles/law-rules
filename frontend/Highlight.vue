<script setup>
import {computed} from 'vue'
import {matchedParts} from './find.js'
const props=defineProps({text:String,query:String})
const parts=computed(()=>matchedParts(props.text,props.query))
</script>
<template><template v-for="(part,i) in parts" :key="i"><mark v-if="i%2">{{part}}</mark><template v-else>{{part}}</template></template></template>

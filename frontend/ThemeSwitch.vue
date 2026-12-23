<script setup>
import {Sun, Moon, Monitor} from 'lucide-vue-next'
import {preference, dark, chooseTheme} from './theme.js'
defineProps({compact:Boolean})
const options = [
  {value:'light', label:'浅色主题', icon:Sun},
  {value:'dark', label:'深色主题', icon:Moon},
  {value:'system', label:'跟随系统', icon:Monitor}
]
</script>

<template>
  <button v-if="compact" class="theme-toggle" type="button"
    :aria-label="dark?'切换到浅色主题':'切换到深色主题'" :title="dark?'切换到浅色主题':'切换到深色主题'"
    @click="chooseTheme(dark?'light':'dark')">
    <Sun v-if="dark"/><Moon v-else/>
  </button>
  <div v-else role="group" aria-label="外观主题" class="theme-switch">
    <button v-for="option in options" :key="option.value" type="button"
      :aria-label="option.label" :title="option.label" :aria-pressed="preference===option.value"
      @click="chooseTheme(option.value)"><component :is="option.icon"/></button>
  </div>
</template>

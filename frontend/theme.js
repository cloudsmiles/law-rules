import {ref, computed, watchEffect} from 'vue'

const root = document.documentElement
const media = window.matchMedia('(prefers-color-scheme: dark)')
const systemDark = ref(media.matches)
export const preference = ref(root.dataset.preference || 'system')
export const dark = computed(() => preference.value === 'system' ? systemDark.value : preference.value === 'dark')

export function chooseTheme(mode) {
  preference.value = mode
  try { localStorage.setItem('law-theme', mode) } catch {}
}

media.addEventListener('change', e => { systemDark.value = e.matches })
window.addEventListener('storage', e => {
  if (e.key === 'law-theme' || e.key === null)
    preference.value = ['light','dark'].includes(e.newValue) ? e.newValue : 'system'
})
watchEffect(() => {
  root.dataset.preference = preference.value
  root.dataset.theme = dark.value ? 'dark' : 'light'
  document.querySelector('meta[name="theme-color"]').content = dark.value ? '#101618' : '#f5f6f4'
})

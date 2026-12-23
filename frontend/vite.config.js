import {defineConfig} from 'vite'
import vue from '@vitejs/plugin-vue'
export default defineConfig({
  base: './',
  plugins: [vue()],
  // 在 Windows 上保留旧的哈希文件，避免清空已有产物时进程异常退出。
  build: { emptyOutDir: process.platform !== 'win32' },
  server: { proxy: { '/api': 'http://127.0.0.1:8080' } }
})

import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  server: { host: '127.0.0.1', proxy: { '/api': 'http://127.0.0.1:8787', '/s/': 'http://127.0.0.1:8787' } },
  build: { target: 'es2022', license: { fileName: 'dependencies.txt' } },
})

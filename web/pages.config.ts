import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  root: 'site',
  base: './',
  publicDir: '../public',
  plugins: [vue()],
  build: {
    outDir: '../dist-pages',
    emptyOutDir: true,
    target: 'es2022',
    license: { fileName: 'dependencies.txt' },
  },
})

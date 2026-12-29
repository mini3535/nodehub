<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { Moon, Sun, BookOpen, LoaderCircle, Server, ArrowUpRight, GitBranch } from '@lucide/vue'
import { version } from '../package.json'
import { data, theme, setTheme, promptInfo } from '../src/ui'
import Convert from '../src/Convert.vue'
import Feedback from '../src/Feedback.vue'

const repo = 'https://github.com/mini3535/nodehub'
const ready = ref(false)
const failed = ref(false)
let worker: Worker | undefined
let timeout = 0
let pending: { resolve: (result: any) => void; reject: (error: Error) => void } | undefined
function stop() {
  window.clearTimeout(timeout)
  worker?.terminate()
  worker = undefined
  ready.value = false
  promptInfo.value = null
  pending?.reject(new Error('转换已停止'))
  pending = undefined
}
function fail() {
  stop()
  failed.value = true
}
function start() {
  if (worker) return
  failed.value = false
  try {
    worker = new Worker(new URL('./worker.js', import.meta.url), { type: 'module' })
    worker.onerror = fail
    worker.onmessageerror = fail
    timeout = window.setTimeout(fail, 60000)
    worker.onmessage = ({ data: result }) => {
      window.clearTimeout(timeout)
      if (result.failed) return fail()
      if (result.policies) {
        data.value = { ...data.value, policies: result.policies }
        ready.value = true
        return
      }
      const task = pending
      pending = undefined
      if (result.error) task?.reject(new Error(result.error))
      else task?.resolve(result)
    }
  } catch {
    fail()
  }
}
function convert<T>(op: string, input?: unknown): Promise<T> {
  if (!worker || !ready.value || pending || !['convert/preview', 'convert/export'].includes(op)) {
    return Promise.reject(new Error('浏览器版仅支持本地预览与导出'))
  }
  return new Promise((resolve, reject) => {
    pending = { resolve, reject }
    timeout = window.setTimeout(fail, 60000)
    worker!.postMessage({ input, preview: op === 'convert/preview' })
  })
}
function restore(event: PageTransitionEvent) {
  if (event.persisted) start()
}
onMounted(() => {
  start()
  window.addEventListener('pagehide', stop)
  window.addEventListener('pageshow', restore)
})
onUnmounted(() => {
  stop()
  window.removeEventListener('pagehide', stop)
  window.removeEventListener('pageshow', restore)
})
</script>
<template>
  <header class="site-head">
    <nav class="site-wrap row" aria-label="NodeHub">
      <div class="brand">
        <img src="/mark.svg" alt="" />
        <span class="brand-text">NodeHub</span>
      </div>
      <span class="site-mode">浏览器版</span>
      <a class="push site-source" :href="repo" target="_blank" rel="noopener noreferrer">
        <GitBranch />
        GitHub
      </a>
      <a
        class="site-guide"
        :href="repo + '/blob/main/docs/DEPLOY.md'"
        target="_blank"
        rel="noopener noreferrer"
      >
        <BookOpen />
        部署指南
      </a>
      <button class="icon" aria-label="切换主题" @click="setTheme(theme === 'dark' ? 'light' : 'dark')">
        <Moon v-if="theme === 'light'" />
        <Sun v-else />
      </button>
    </nav>
  </header>
  <main class="site-wrap">
    <Convert v-if="ready" :local="convert" />
    <div v-else-if="failed" class="panel engine" role="alert">
      <h1>无法启动本地转换</h1>
      <p>请检查网络并使用支持 WebAssembly 和 gzip 解压的浏览器。也可以下载自托管版。</p>
      <button class="primary" @click="start">重新加载</button>
    </div>
    <div v-else class="panel engine" role="status">
      <LoaderCircle class="spin" />
      正在加载本地转换模块…
    </div>
    <section class="site-extra">
      <span class="symbol"><Server /></span>
      <div>
        <h2>需要长期订阅和管理面板？</h2>
        <p>
          自托管版可管理服务器探针、链式代理和用户授权，为每台设备签发独立链接。
          <a
            class="panel-tour"
            :href="repo + '/blob/main/docs/PANEL.md'"
            target="_blank"
            rel="noopener noreferrer"
          >
            查看面板功能
          </a>
        </p>
      </div>
      <a
        class="secondary compact"
        :href="repo + '/releases/latest'"
        target="_blank"
        rel="noopener noreferrer"
      >
        下载自托管版
        <ArrowUpRight />
      </a>
    </section>
    <footer>
      <span>NodeHub v{{ version }}</span>
      <a :href="repo" target="_blank" rel="noopener noreferrer">GitHub</a>
      <a href="./LICENSE">Apache-2.0</a>
      <a href="./THIRD_PARTY_NOTICES.txt">第三方声明</a>
    </footer>
  </main>
  <Feedback />
</template>

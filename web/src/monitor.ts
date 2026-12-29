import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { api, data, type Point } from './ui'
type Reports = { now: number; offlineAfter: number; points: Point[] }
export const probeFocus = ref('')
export const accessFocus = ref<'devices' | 'users'>('devices')
export function monitor(server = '', active = true) {
  const result = ref<Reports>()
  const error = ref(''),
    loading = ref(false)
  let timer = 0,
    version = 0
  async function load() {
    if (!active || document.hidden) return
    const n = ++version
    if (!data.value.probes.length) {
      result.value = undefined
      error.value = ''
      loading.value = false
      return
    }
    loading.value = true
    try {
      const r = await api<Reports>('probes' + (server ? '?id=' + encodeURIComponent(server) : ''))
      if (n === version) {
        result.value = r
        error.value = ''
      }
    } catch (e) {
      if (n === version) {
        result.value = undefined
        error.value = (e as Error).message
      }
    } finally {
      if (n === version) loading.value = false
    }
  }
  onMounted(() => {
    if (active) {
      load()
      timer = window.setInterval(load, 15000)
      document.addEventListener('visibilitychange', load)
    }
  })
  onUnmounted(() => {
    version++
    window.clearInterval(timer)
    document.removeEventListener('visibilitychange', load)
  })
  watch(data, () => load())
  const points = computed(() => result.value?.points || [])
  const latest = computed(() => new Map(points.value.map((m) => [m.serverId, m])))
  const state = (id: string) => {
    if (!data.value.probes.some((p) => p.serverId === id)) return '未接入'
    if (error.value) return '获取失败'
    if (!result.value) return '加载中'
    const m = latest.value.get(id)
    if (!m) return '等待上报'
    return result.value.now - m.at >= result.value.offlineAfter ? '离线' : '在线'
  }
  const online = computed(() => data.value.probes.filter((p) => state(p.serverId) === '在线').length)
  return { points, load, loading, latest, error, state, online, result }
}
export const percent = (used: number, total: number) => Math.round((used / total) * 1000) / 10
export function byteSize(n: number) {
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB', 'EiB']
  let i = 0
  while (i < units.length - 1 && n >= 1024) {
    i++
    n /= 1024
  }
  return Number(n.toFixed(1)) + ' ' + units[i]
}
export function uptime(n: number) {
  const d = Math.floor(n / 86400),
    h = Math.floor((n % 86400) / 3600),
    m = Math.floor((n % 3600) / 60)
  return d ? d + ' 天 ' + h + ' 小时' : h ? h + ' 小时 ' + m + ' 分钟' : m ? m + ' 分钟' : n + ' 秒'
}

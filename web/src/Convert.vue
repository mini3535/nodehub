<script setup lang="ts">
import PreviewPane from './PreviewPane.vue'
import type { OnlineDraft } from './online'
import PageHeader from './PageHeader.vue'
import {
  computed,
  onActivated,
  onDeactivated,
  onBeforeUnmount,
  onMounted,
  ref,
  shallowRef,
  watch,
  nextTick,
} from 'vue'
import {
  FileUp,
  Trash2,
  FlaskConical,
  ShieldCheck,
  ChevronDown,
  SlidersHorizontal,
  Eye,
  Copy,
  Download,
  Link2,
  TriangleAlert,
  CircleHelp,
  RefreshCw,
  ArrowUp,
  Plus,
  CircleCheck,
  FileText,
  LockKeyhole,
  ListFilter,
  Search,
  Info,
  LoaderCircle,
} from '@lucide/vue'
import {
  api as panelAPI,
  data,
  preference,
  remember,
  busy,
  session,
  notify,
  confirmAction,
  copy,
  openDialog,
  refresh,
  switchSub,
  deliverLink,
  issuing,
  conversionStart,
  formats,
  protocols,
  type ImportItem,
  type Result,
  type Format,
} from './ui'

const props = defineProps<{ local?: typeof panelAPI }>()
const api = props.local ?? panelAPI
const local = Boolean(props.local)
type Target = { key: string; title: string; format: Format; device: string; note: string }
const clients: Target[] = [
  {
    key: 'mihomo',
    title: 'OpenClash / Mihomo',
    format: 'full',
    device: '家庭路由器',
    note: '完整 YAML 可直接订阅。已有分流规则时，模板选「仅节点 Provider」。',
  },
  {
    key: 'verge',
    title: 'Clash Verge Rev',
    format: 'full',
    device: '我的电脑',
    note: '在「订阅」中添加远程配置，粘贴生成的链接后更新并选用。',
  },
  {
    key: 'flclash',
    title: 'FlClash',
    format: 'full',
    device: '我的手机',
    note: '生成 Mihomo 完整 YAML，可作为远程配置导入。',
  },
  {
    key: 'nikki',
    title: 'Nikki',
    format: 'full',
    device: '家庭路由器',
    note: '生成 Mihomo 配置。已有规则可选仅节点 Provider。',
  },
  {
    key: 'party',
    title: 'Mihomo Party',
    format: 'full',
    device: '我的电脑',
    note: '输出带节点选择组和分流规则的 Mihomo YAML。',
  },
  {
    key: 'singbox',
    title: 'sing-box',
    format: 'singbox',
    device: '我的电脑',
    note: '完整 JSON，包含节点选择器、本机混合代理端口 2080。不会改动系统代理。',
  },
  {
    key: 'v2ray',
    title: 'v2rayN / v2rayNG',
    format: 'base64',
    device: '我的设备',
    note: '生成 Base64 订阅。能使用的节点类型由客户端内核决定。',
  },
  {
    key: 'rocket',
    title: 'Shadowrocket',
    format: 'base64',
    device: '我的手机',
    note: '生成 Base64 混合订阅。请核对客户端支持的协议和扩展参数。',
  },
  {
    key: 'links',
    title: '通用分享链接',
    format: 'links',
    device: '我的设备',
    note: '每个节点一行，可复制后粘贴到支持对应协议的客户端。',
  },
]
const localNotes: Record<string, string> = {
  full: '完整 YAML，下载后可直接导入客户端。',
  provider: '只包含节点，须在已有配置中引用，不能直接导入。',
  singbox: '生成 sing-box JSON，包含节点选择器和本机混合代理端口 2080。',
  base64: '将编码后的分享链接保存为文本文件，请确认目标客户端支持对应格式。',
  links: '每个节点一行，可直接复制到支持对应协议的客户端。',
}
const sample = [
  'vless://12345678-1234-4234-9234-000000000745@edge.example.invalid:1443?encryption=none&flow=xtls-rprx-vision&fp=chrome&pbk=MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY&security=reality&sid=0123abcd&sni=cdn.example.invalid&type=tcp#东京%20·%20自建',
  'ss://YWVzLTEyOC1nY206ZXhhbXBsZQ@relay.example.invalid:8443#新加坡%20·%20备用',
  'hysteria2://example-only@west.example.invalid:443?sni=west.example.invalid&alpn=h3#西雅图%20·%20自建',
].join('\n')
type Report = {
  rows: ImportItem[]
  count: number
  new: number
  invalid: number
  duplicates: number
  filtered: number
  canResolve?: boolean
  blocked?: string
  warnings: string[]
  data: string
  filename: string
  mime: string
}
const initial = conversionStart.value
conversionStart.value = null
const enabled = new Set(data.value.nodes.filter((n) => !n.disabled).map((n) => n.id))
const source = ref(initial?.ids.length ? 'library' : 'paste'),
  ids = ref(initial?.ids.filter((id) => enabled.has(id)) || []),
  raw = ref(initial?.text || '')
if (initial && initial.ids.length > ids.value.length)
  notify('已去掉停用或不存在的节点 ' + (initial.ids.length - ids.value.length) + ' 个', true)
const input = ref<HTMLInputElement>(),
  search = ref(''),
  group = ref(''),
  clientKey = ref(initial?.client || clients.find((c) => c.key === preference('nh-client'))?.key || 'mihomo'),
  template = ref(initial?.template || 'select'),
  rename = ref(true),
  include = ref(''),
  exclude = ref(''),
  protocol = ref('')
const delivery = ref<'file' | 'link'>(
    initial?.delivery || (local && location.hash === '#subscribe' ? 'link' : 'file'),
  ),
  label = ref(''),
  device = ref(''),
  ttl = ref(0),
  advanced = ref(false),
  showCode = ref(false),
  foldedCode = ref(false),
  moreLink = ref(false),
  expandedHelp = ref(false),
  sent = ref(''),
  error = ref(''),
  pending = ref(''),
  ticket = ref(''),
  skip = ref(false),
  resolveNames = ref(false),
  preview = shallowRef<Report>(),
  details = ref(false),
  inputPanel = ref<HTMLElement>(),
  panel = ref<HTMLElement>(),
  summary = ref<HTMLElement>(),
  editor = ref<HTMLTextAreaElement>(),
  autoBusy = ref(false)
watch(clientKey, (key) => remember('nh-client', key))
const subscription = computed(() => delivery.value === 'link')
if (local) {
  const syncMode = () => {
    delivery.value = location.hash === '#subscribe' ? 'link' : 'file'
  }
  window.addEventListener('hashchange', syncMode)
  onBeforeUnmount(() => window.removeEventListener('hashchange', syncMode))
}
const lineCount = computed(() => (text.value.trim() ? text.value.trimEnd().split('\n').length : 0))
const activeFilters = computed(() => [include.value, exclude.value, protocol.value].filter(Boolean).length)
const shortcut = /Mac|iPad|iPhone/.test(navigator.platform) ? '⌘' : 'Ctrl'
function jumpTo(element?: HTMLElement) {
  if (!element) return
  element.focus({ preventScroll: true })
  const bounds = element.getBoundingClientRect()
  const header = document.querySelector('.topbar')?.getBoundingClientRect().height || 0
  const tabs = document.querySelector('.mobile-tabs')?.getBoundingClientRect().height || 0
  if (bounds.top >= header && bounds.top + Math.min(240, bounds.height) <= window.innerHeight - tabs) return
  element.scrollIntoView({
    block: 'start',
    behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth',
  })
}
function backToInput() {
  jumpTo(inputPanel.value)
}
function previewShortcut(event: KeyboardEvent) {
  if ((event.metaKey || event.ctrlKey) && !event.isComposing && !needsRead.value) {
    event.preventDefault()
    void operate('preview')
  }
}
const client = computed(() => clients.find((c) => c.key === clientKey.value)!)
const format = computed<Format>(() =>
  client.value.format === 'full' && template.value === 'provider' ? 'provider' : client.value.format,
)
const output = computed(() => formats[format.value])
const expiryText = computed(() => (ttl.value ? ttl.value + ' 天' : '长期有效'))
const targetName = computed(() => client.value.title.split(' / ')[0])
const defaultName = computed(() => {
  const name = targetName.value + ' · 自建订阅'
  const used = new Set(data.value.subs.map((s) => s.name))
  let proposal = name
  for (let i = 2; used.has(proposal); i++) proposal = name + ' ' + i
  return proposal
})
const choices = computed(() =>
  data.value.nodes.filter(
    (n) =>
      !n.disabled &&
      (!group.value || n.groups.includes(group.value)) &&
      (n.name + ' ' + n.type + ' ' + n.server + ' ' + n.tags.join(' '))
        .toLowerCase()
        .includes(search.value.trim().toLowerCase()),
  ),
)
const chosen = computed(() => new Set(ids.value))
const all = computed(() => choices.value.length > 0 && choices.value.every((n) => chosen.value.has(n.id)))
function toggleAll() {
  const v = new Set(chosen.value)
  for (const n of choices.value)
    if (all.value) v.delete(n.id)
    else v.add(n.id)
  ids.value = [...v]
}
const text = computed(() => {
  if (source.value !== 'paste') return ''
  const value = raw.value.replace(/^\uFEFF/, '')
  return /^\s*\w+:\/\//.test(value) ? value.replace(/\|\s*(?=[a-z][a-z0-9+.-]*:\/\/)/gi, '\n') : value
})
const remote = computed(() => {
  const result: { line: number; host: string }[] = []
  const lines = text.value.split('\n')
  const first = lines.find((l) => l.trim() && !l.trim().startsWith('#'))?.trim() || ''
  if (!/^[a-z][a-z0-9+.-]*:\/\//i.test(first)) return result
  lines.forEach((line, i) => {
    const s = line.trim()
    if (!/^https:\/\//i.test(s) && !(local && /^http:\/\//i.test(s))) return
    try {
      result.push({ line: i + 1, host: new URL(s).hostname })
    } catch {
      result.push({ line: i + 1, host: '无效地址' })
    }
  })
  return result
})
const waiting = computed(() => Boolean(pending.value || busy.value || issuing.value))
const missing = computed(() => (source.value === 'library' ? !ids.value.length : !text.value.trim()))
const needsRead = computed(() => remote.value.length > 0 && !ticket.value)
const blocked = computed(
  () =>
    waiting.value ||
    missing.value ||
    needsRead.value ||
    Boolean(error.value && !preview.value) ||
    Boolean(preview.value && (!preview.value.count || (preview.value.invalid && !skip.value))),
)
const issues = computed(
  () =>
    preview.value?.rows.filter(
      (r) => r.status !== 'ready' || r.message.includes('重命名') || r.message.includes('复用节点库名称'),
    ) || [],
)
function rowLocation(r: ImportItem) {
  return (r.sourceLine ? '来源第 ' + r.sourceLine + ' 行 · ' : '') + '第 ' + r.line + ' 行'
}
const rowLimit = ref(100)
const visibleRows = computed(() => preview.value?.rows.slice(0, rowLimit.value) ?? [])
const firstError = computed(() => preview.value?.rows.find((r) => r.status === 'error'))
// Encoded subscriptions, remote files and pipe-separated links have their own
// line numbers. Only offer a jump for a one-to-one source line mapping.
const errorLine = computed(() => {
  const row = firstError.value
  if (
    error.value ||
    !row ||
    row.sourceLine ||
    ticket.value ||
    raw.value.includes('|') ||
    !raw.value.includes(':')
  )
    return 0
  return row.line > 0 && row.line <= lineCount.value ? row.line : 0
})
function locateError() {
  const area = editor.value
  if (!area || !errorLine.value) return
  const lines = area.value.split('\n')
  const start = lines.slice(0, errorLine.value - 1).reduce((offset, line) => offset + line.length + 1, 0)
  // A logical line may wrap many times. Measure its actual offset at the
  // editor's current content width without changing the value or undo history.
  const measure = document.createElement('textarea')
  measure.className = area.className
  measure.setAttribute('aria-hidden', 'true')
  measure.tabIndex = -1
  measure.spellcheck = false
  Object.assign(measure.style, {
    position: 'fixed',
    visibility: 'hidden',
    width: area.clientWidth + 'px',
    height: '0',
    minHeight: '0',
    overflow: 'hidden',
  })
  area.after(measure)
  const emptyHeight = measure.scrollHeight
  measure.value = area.value.slice(0, start) + 'x'
  const offset = measure.scrollHeight - emptyHeight
  measure.remove()
  area.focus({ preventScroll: true })
  area.setSelectionRange(start, start + lines[errorLine.value - 1].length, 'backward')
  area.scrollTop = Math.max(0, offset - area.clientHeight / 3)
  area.scrollIntoView({ block: 'center' })
}
const conversionError = computed(() => {
  if (error.value) return error.value
  const report = preview.value
  if (!report || skip.value) return ''
  const first = firstError.value
  if (first) return rowLocation(first) + '，' + first.message
  if (!report.count)
    return report.filtered ? '筛选后没有可用节点，请调整高级设置。' : '未发现有效节点，请检查输入内容。'
  return ''
})
const policy = computed(() => data.value.policies.find((p) => p.id === template.value))
const isDemoInput = computed(() => raw.value === sample && source.value === 'paste')
// Only the static Wasm worker may see keystrokes. In the panel, all requests
// (including remote reads) require an explicit action. Never show a stale result.
let revision = 0
let autoTimer = 0
let autoTask: Promise<void> | undefined
let reviewed = false
async function previewLocal(): Promise<void> {
  if (!local || !active || waiting.value || missing.value || needsRead.value || preview.value) return
  if (autoTask) {
    await autoTask
    return previewLocal()
  }
  const id = revision
  autoBusy.value = true
  autoTask = api<Report>('convert/preview', payload())
    .then((report) => {
      if (active && revision === id) showReport(report)
    })
    .catch((e) => {
      if (active && revision === id) error.value = e instanceof Error ? e.message : '转换失败，请检查输入'
    })
    .finally(() => {
      autoBusy.value = false
      autoTask = undefined
    })
  await autoTask
}
function showReport(report: Report) {
  rowLimit.value = 100
  foldedCode.value = false
  preview.value = report
  details.value = Boolean(resolveNames.value)
  if (summary.value) summary.value.scrollTop = 0
}
function invalidate() {
  revision++
  reviewed = false
  showCode.value = false
  foldedCode.value = false
  if (local) {
    window.clearTimeout(autoTimer)
    autoTimer = window.setTimeout(previewLocal, 320)
  }
  preview.value = undefined
  error.value = ''
  skip.value = false
  details.value = false
}
function forget() {
  const key = ticket.value
  ticket.value = ''
  if (key) void api('convert/forget', { ticket: key }).catch(() => {})
}
let active = true,
  visit = 0
// Keep typed drafts in this tab only. Remote content and its ticket are dropped on navigation.
onActivated(() => {
  active = true
  // Changing the destination from a shortcut keeps the same unsaved draft.
  const request = conversionStart.value
  if (request) {
    delivery.value = request.delivery
    conversionStart.value = null
  }
})
onDeactivated(() => {
  active = false
  visit++
  if (ticket.value) {
    forget()
    invalidate()
  }
})
watch(data, (next, prev) => {
  if (next.rev !== prev.rev) invalidate()
  if (sent.value && !next.subs.some((s) => s.id === sent.value && s.current)) sent.value = ''
  if (ids.value.length) {
    const enabled = new Set(next.nodes.filter((n) => !n.disabled).map((n) => n.id))
    const kept = ids.value.filter((id) => enabled.has(id))
    if (kept.length !== ids.value.length) ids.value = kept
  }
  if (group.value && !next.groups.some((g) => g.id === group.value)) group.value = ''
  if (template.value !== 'provider' && !next.policies.some((p) => p.id === template.value))
    template.value = 'select'
})
onMounted(() => {
  if (initial?.ids.length && ids.value.length) void operate('preview', true)
})
onBeforeUnmount(() => {
  active = false
  window.clearTimeout(autoTimer)
  forget()
})
watch(
  [raw, source],
  () => {
    forget()
    resolveNames.value = false
  },
  { flush: 'sync' },
)
watch(
  [source, raw, ids, clientKey, template, rename, resolveNames, include, exclude, protocol],
  () => {
    sent.value = ''
    invalidate()
  },
  { flush: 'sync' },
)
function resolveConflicts() {
  resolveNames.value = true
  void operate('preview')
}
function useSample() {
  const run = () => {
    source.value = 'paste'
    raw.value = sample
    resetFilters()
    void operate('preview', true)
  }
  if (raw.value.trim() && raw.value !== sample)
    confirmAction(
      '替换当前输入？',
      '试用示例会清除输入框中的内容，已保存的节点不受影响。',
      '替换为示例',
      run,
      false,
    )
  else run()
}
function resetFilters() {
  include.value = exclude.value = protocol.value = ''
  rename.value = true
}
function clear() {
  raw.value = ''
  ids.value = []
  search.value = ''
  group.value = ''
  resetFilters()
  skip.value = false
  label.value = ''
  device.value = ''
  ttl.value = 0
  advanced.value = false
  showCode.value = false
  moreLink.value = false
  if (!local) delivery.value = 'file'
  invalidate()
  void nextTick(() => editor.value?.focus())
}
async function readFile(file?: File) {
  if (!file || waiting.value) return
  if (file.size > 2097152) {
    if (input.value) input.value.value = ''
    notify('文件不能超过 2 MiB，当前输入未替换', true)
    return
  }
  pending.value = 'file'
  const origin = visit
  try {
    const result = await file.text()
    if (!active || origin !== visit) return
    raw.value = result
    error.value = ''
  } catch {
    notify('文件读取失败，当前输入未替换。也可打开文件后粘贴内容。', true)
  } finally {
    if (input.value) input.value.value = ''
    pending.value = ''
  }
}
function payload() {
  return {
    rev: data.value.rev,
    ...(source.value === 'library'
      ? { ids: ids.value }
      : ticket.value
        ? { ticket: ticket.value }
        : { text: text.value }),
    sub: {
      format: format.value,
      policyId: format.value === 'full' ? template.value : '',
      name: label.value.trim() || defaultName.value,
    },
    rename: rename.value,
    resolveNames: resolveNames.value,
    skipInvalid: skip.value,
    include: include.value,
    exclude: exclude.value,
    protocol: protocol.value,
  }
}
// Re-render just the selected nodes as canonical URIs. Never forward raw files,
// rejected lines, excluded credentials, masked previews or remote sources.
async function prepareDraft(): Promise<OnlineDraft | undefined> {
  if (!local || !subscription.value || blocked.value) return
  const start = revision
  if (!preview.value) await operate('preview', true)
  if (!active || start !== revision || !preview.value?.count || blocked.value) return
  pending.value = 'transfer'
  try {
    const result = await api<Report>('convert/export', { ...payload(), sub: { format: 'links' } })
    if (active && start === revision && result.count === preview.value?.count)
      return { text: result.data, client: clientKey.value, template: template.value }
  } catch (e) {
    notify(e instanceof Error ? e.message : '生成节点链接失败，请检查输入。', true)
  } finally {
    pending.value = ''
  }
}
async function operate(action: 'preview' | 'download' | 'copy' | 'issue' | 'reload', automatic = false) {
  if (
    waiting.value ||
    missing.value ||
    (action === 'issue' && (local || !subscription.value)) ||
    (local && (needsRead.value || action === 'reload'))
  )
    return
  const rev = data.value.rev,
    owner = session.value,
    origin = visit
  const current = () => active && origin === visit && data.value.rev === rev && session.value === owner
  pending.value = action
  error.value = ''
  window.clearTimeout(autoTimer)
  try {
    // A download started during automatic conversion joins the existing job.
    if (autoTask) await autoTask
    if (!current()) return
    if (action === 'reload') {
      forget()
      invalidate()
    }
    if (needsRead.value) {
      if (action !== 'preview' && action !== 'reload') return
      const result = await api<{ ticket: string }>('convert/read', {
        rev,
        text: text.value,
        indices: remote.value.map((item) => item.line),
      })
      if (!current()) {
        if (owner === session.value && owner.authenticated)
          void api('convert/forget', { ticket: result.ticket }).catch(() => {})
        return
      }
      ticket.value = result.ticket
    }
    if (!preview.value || (!local && action === 'preview') || action === 'reload') {
      const report = await api<Report>('convert/preview', payload())
      if (!current()) return
      showReport(report)
      if (!report.count) return
    }
    if (action === 'preview' || action === 'reload') {
      reviewed = !automatic
      showCode.value = true
    }
    if (
      !preview.value ||
      action === 'preview' ||
      action === 'reload' ||
      (preview.value.invalid && !skip.value)
    )
      return
    if (!reviewed && preview.value.warnings.length) {
      const verb = { issue: '生成订阅链接', download: '下载配置', copy: '复制配置' }[action]
      const shown = preview.value
      confirmAction(
        '请核对转换提示',
        shown.warnings.join('\n'),
        '继续' + verb,
        () => {
          if (active && preview.value === shown) {
            reviewed = true
            void operate(action)
          }
        },
        false,
      )
      return
    }
    if (action === 'issue') {
      if (preview.value.blocked || issuing.value || sent.value) return
      const issuedFormat = format.value
      const base = data.value.publicUrl || location.origin
      issuing.value = true
      let answer: Result
      try {
        answer = await api<Result>('convert/issue', {
          ...payload(),
          name: device.value.trim() || client.value.device,
          expires: ttl.value ? Math.floor(Date.now() / 1000) + ttl.value * 86400 : 0,
        })
      } finally {
        issuing.value = false
      }
      if (session.value !== owner || !owner.authenticated || owner.role === 'member') return
      if (!answer.token || !answer.id) throw new Error('未能生成订阅链接')
      const link = base + '/s/' + answer.token
      switchSub(answer.id)
      deliverLink(answer.id, link, issuedFormat)
      sent.value = answer.id
      label.value = device.value = ''
      moreLink.value = false
      ttl.value = 0
      try {
        await refresh()
      } catch {
        notify('链接已生成，请稍后刷新订阅列表', true)
      }
      return
    }
    const report = await api<Report>('convert/export', payload())
    if (!current()) return
    if (action === 'copy')
      await copy(
        report.data,
        '已复制完整配置，含节点凭据',
        '复制权限受限，请下载配置。预览已隐藏凭据，不能直接导入。',
      )
    else {
      const href = URL.createObjectURL(new Blob([report.data], { type: report.mime + ';charset=utf-8' }))
      const a = document.createElement('a')
      a.href = href
      a.download = report.filename
      a.click()
      notify('已请求下载 ' + report.filename + '，请在客户端导入')
      window.setTimeout(() => URL.revokeObjectURL(href), 10000)
    }
  } catch (e) {
    if (session.value !== owner || (!local && !owner.authenticated)) return
    if (!current() && action !== 'issue') return
    error.value = e instanceof Error ? e.message : '转换失败，请检查输入'
    if (!active && action === 'issue') notify(error.value, true)
    if (error.value.includes('已过期')) {
      forget()
      preview.value = undefined
    }
  } finally {
    pending.value = ''
    await nextTick()
    if (!current() || !panel.value || automatic) return
    if (
      action === 'preview' ||
      action === 'reload' ||
      conversionError.value ||
      (subscription.value && preview.value?.blocked)
    ) {
      if (summary.value) summary.value.scrollTop = 0
      if (
        panel.value.getBoundingClientRect().top > window.innerHeight * 0.68 ||
        innerWidth < 800 ||
        conversionError.value
      )
        jumpTo(panel.value)
      else panel.value?.focus({ preventScroll: true })
    }
  }
}
function handlePreview() {
  if (preview.value?.data && !conversionError.value && (local || !subscription.value)) {
    showCode.value = true
    foldedCode.value = false
    reviewed = true
    void nextTick(() => jumpTo(panel.value))
    return
  }
  void operate('preview')
}
</script>
<template>
  <div class="converter" :class="{ standalone: local, linking: subscription }">
    <div class="site-title" v-if="local">
      <h1>在线转换</h1>
      <span class="privacy-note">
        <ShieldCheck />
        {{ subscription ? '预览在本机完成' : '本地转换，数据不上传' }}
      </span>
    </div>
    <PageHeader v-else>
      <div class="privacy-note">
        <ShieldCheck />
        {{
          session.demo
            ? subscription
              ? '演示仅限本机，请用虚构节点'
              : '演示请用虚构节点'
            : '仅由当前实例处理'
        }}
      </div>
      <button
        class="flat guide-action"
        @click="openDialog('help', '使用帮助')"
        aria-label="使用帮助"
        title="使用帮助"
      >
        <CircleHelp />
        <span>使用帮助</span>
      </button>
    </PageHeader>
    <fieldset class="convert-grid" :disabled="waiting" @keydown.enter="previewShortcut" aria-label="转换工具">
      <section ref="inputPanel" tabindex="-1" class="source-card" aria-labelledby="input-title">
        <div class="convert-heading">
          <h2 id="input-title">输入节点</h2>
          <div v-if="!local" class="switcher" role="group" aria-label="节点来源">
            <button :aria-pressed="source === 'paste'" @click="source = 'paste'">粘贴链接</button>
            <button :aria-pressed="source === 'library'" @click="source = 'library'">节点库</button>
          </div>
          <span v-else class="muted local-input">支持链接和配置文件</span>
        </div>
        <div class="input-body">
          <template v-if="source === 'paste'">
            <div class="input-editor">
              <textarea
                ref="editor"
                class="code convert-input"
                v-model="raw"
                spellcheck="false"
                autocapitalize="off"
                autocomplete="off"
                autocorrect="off"
                :aria-label="local ? '节点链接或配置' : '订阅地址或节点链接'"
                :placeholder="
                  local
                    ? '粘贴节点链接，每行一个。\n也可以拖入配置文件。'
                    : '粘贴节点链接或 HTTPS 订阅地址，每行一个。\n也可以拖入配置文件。'
                "
                @dragover.prevent
                @drop.prevent="readFile($event.dataTransfer?.files?.[0])"
              ></textarea>
              <div class="file-row">
                <button class="flat" @click="input?.click()">
                  <FileUp />
                  选择文件
                </button>
                <input
                  type="file"
                  ref="input"
                  hidden
                  accept=".txt,.yaml,.yml,.conf,.json"
                  @change="readFile(input?.files?.[0])"
                />
                <button class="flat example" @click="useSample">
                  <FlaskConical />
                  试用示例
                </button>
                <small class="push" v-if="isDemoInput">虚构示例</small>
                <small class="push" v-else-if="lineCount">{{ lineCount.toLocaleString('zh-CN') }} 行</small>
                <small class="push limit" v-else>2 MiB 以内</small>
                <button class="flat erase" v-if="raw" @click="clear" aria-label="清空" title="清空输入与筛选">
                  <Trash2 />
                  <span>清空</span>
                </button>
              </div>
            </div>
            <div v-if="local && remote.length" class="notice remote-note" role="alert">
              <ShieldCheck />
              <div>浏览器版不会读取远程地址。请先下载订阅文件再导入，或使用自托管版。</div>
            </div>
            <div v-else-if="remote.length" class="notice remote-note">
              <ShieldCheck />
              <div>
                {{
                  ticket
                    ? '已读取，临时内容保留 10 分钟。'
                    : '点击「读取并预览」后，由 NodeHub 服务器访问以下来源。'
                }}
                <strong>{{ remote.map((i) => i.host).join('、') }}</strong>
                <button v-if="ticket" class="flat on" @click="operate('reload')">
                  <RefreshCw />
                  重新读取
                </button>
              </div>
            </div>
          </template>
          <div v-else class="picker">
            <div class="target-fields">
              <div class="input-wrap">
                <Search />
                <input v-model="search" type="search" aria-label="搜索节点" placeholder="搜索节点" />
              </div>
              <select v-model="group" aria-label="按节点组筛选">
                <option value="">全部节点组</option>
                <option v-for="g in data.groups" :key="g.id" :value="g.id">{{ g.name }}</option>
              </select>
            </div>
            <div class="pick-list">
              <label v-for="n in choices" :key="n.id" class="check">
                <input type="checkbox" v-model="ids" :value="n.id" />
                {{ n.name }}
                <span class="protocol push" :class="n.type">{{ protocols[n.type] }}</span>
              </label>
              <p class="padded" v-if="!choices.length">
                {{
                  data.nodes.length
                    ? '没有符合条件的已启用节点。'
                    : '节点库为空，请先添加节点或切换到粘贴链接。'
                }}
              </p>
            </div>
            <div class="file-row">
              <button class="flat" @click="toggleAll" :disabled="!choices.length">
                {{ all ? '取消当前结果' : '全选当前结果' }}
              </button>
              <small class="push">已选 {{ ids.length }} 个节点</small>
              <button class="flat erase" aria-label="清空选择" :disabled="!ids.length" @click="ids = []">
                <Trash2 />
              </button>
            </div>
          </div>
        </div>
        <div class="input-tail">
          <button class="advanced-toggle" :aria-expanded="advanced" @click="advanced = !advanced">
            <SlidersHorizontal />
            高级设置
            <span v-if="activeFilters || (!rename && source === 'paste')">
              {{ activeFilters ? activeFilters + ' 项筛选' : '同名报错' }}
            </span>
            <ChevronDown />
          </button>
          <button class="formats-toggle" :aria-expanded="expandedHelp" @click="expandedHelp = !expandedHelp">
            支持哪些格式？
          </button>
        </div>
        <div class="format-help" v-if="expandedHelp">
          <p>
            {{ Object.values(protocols).join('、') }}。支持 Base64、Mihomo YAML 和 sing-box JSON，文件最大 2
            MiB，每次最多转换 3,000 个节点。
          </p>
          <p v-if="local">加载后可离线使用。远程订阅请先另存为文件。</p>
        </div>
        <div v-if="advanced" class="advanced-fields">
          <label class="field">
            名称包含
            <input v-model="include" maxlength="64" placeholder="例如 东京" />
          </label>
          <label class="field">
            名称排除
            <input v-model="exclude" maxlength="64" placeholder="例如 备用" />
          </label>
          <label class="field">
            节点协议
            <select v-model="protocol">
              <option value="">全部协议</option>
              <option v-for="(v, k) in protocols" :key="k" :value="k">{{ v }}</option>
            </select>
          </label>
          <label v-if="source === 'paste'" class="field">
            同名节点
            <select v-model="rename">
              <option :value="true">自动重命名</option>
              <option :value="false">标为错误</option>
            </select>
          </label>
          <button v-if="activeFilters || !rename" class="flat" @click="resetFilters">重置筛选</button>
        </div>
      </section>
      <section class="delivery" aria-labelledby="output-title">
        <div class="convert-heading">
          <h2 id="output-title">输出方式</h2>
          <div class="switcher" role="group" aria-label="输出方式">
            <button :aria-pressed="!subscription" @click="delivery = 'file'">
              <FileText />
              配置文件
            </button>
            <button :aria-pressed="subscription" @click="delivery = 'link'">
              <Link2 />
              订阅链接
            </button>
          </div>
        </div>
        <div class="target-fields">
          <label class="field">
            客户端
            <select v-model="clientKey" aria-label="目标客户端">
              <optgroup label="Mihomo 客户端">
                <option v-for="c in clients.filter((c) => c.format === 'full')" :key="c.key" :value="c.key">
                  {{ c.title }}
                </option>
              </optgroup>
              <optgroup label="其他客户端和格式">
                <option v-for="c in clients.filter((c) => c.format !== 'full')" :key="c.key" :value="c.key">
                  {{ c.title }}
                </option>
              </optgroup>
            </select>
          </label>
          <label v-if="client.format === 'full'" class="field">
            转换模板
            <select v-model="template" aria-label="转换模板">
              <optgroup label="完整配置">
                <option v-for="p in data.policies" :key="p.id" :value="p.id">
                  {{ p.name }}{{ p.id === 'select' ? '（推荐）' : '' }}
                </option>
              </optgroup>
              <option value="provider">仅节点 Provider</option>
            </select>
          </label>

          <div v-else class="field">
            输出格式
            <div class="read-format">{{ output.name }} · {{ output.extension }}</div>
          </div>
        </div>
        <div class="target-note" v-if="!subscription || format !== 'full' || policy?.mode !== 'select'">
          <span v-if="!local || !subscription || format !== 'full'">
            {{ !subscription || format === 'provider' ? localNotes[format] : client.note }}
          </span>
          <span v-if="format === 'full' && policy?.mode !== 'select'">
            客户端会每 300 秒向 www.gstatic.com 检查可用性。
          </span>
        </div>
        <slot
          v-if="local && subscription"
          name="online"
          :prepare="prepareDraft"
          :preview="handlePreview"
          :disabled="missing || needsRead"
          :blocked="blocked"
          :report="preview"
          :skip="skip"
          :client="client.title"
        />
        <template v-else-if="subscription">
          <div v-if="!sent" class="subscription-meta">
            <button
              class="link-preferences"
              :aria-expanded="moreLink"
              aria-label="设置名称和有效期"
              @click="moreLink = !moreLink"
            >
              <span>
                <strong>{{ label.trim() || defaultName }}</strong>
                <small>{{ device.trim() || client.device }} · {{ expiryText }}</small>
              </span>
              <span>
                {{ moreLink ? '收起' : '修改' }}
                <ChevronDown />
              </span>
            </button>
            <template v-if="moreLink">
              <label class="field">
                订阅名称
                <input v-model="label" :placeholder="defaultName" maxlength="60" />
              </label>
              <label class="field">
                设备名称
                <input v-model="device" :placeholder="client.device" maxlength="50" />
              </label>
              <label class="field">
                有效期
                <select v-model="ttl" aria-label="链接有效期">
                  <option :value="0">长期有效</option>
                  <option :value="1">1 天</option>
                  <option :value="7">7 天</option>
                  <option :value="30">30 天</option>
                  <option :value="90">90 天</option>
                </select>
              </label>
            </template>
          </div>
          <div class="issue-info" id="link-safety" v-if="!sent">
            <p>
              {{
                preview?.count && !preview.blocked
                  ? '新增 ' + preview.new + ' 个、复用 ' + (preview.count - preview.new) + ' 个节点并发布。'
                  : '保存节点并发布新订阅。'
              }}链接仅显示一次，持有人可下载完整配置。
            </p>
            <p v-if="remote.length">只保存本次读取的节点，不保留上游地址。</p>
          </div>
          <div class="issue-info" v-else role="status">
            已发布「{{
              data.subs.find((s) => s.id === sent)?.name || '新订阅'
            }}」。要在另一台设备使用，可为它单独生成链接。
          </div>
        </template>
        <div v-if="!local || !subscription" class="output-footer">
          <div v-if="!subscription" class="output-safety">
            <LockKeyhole />
            预览已脱敏，下载和复制含完整凭据。
          </div>
          <div class="convert-actions">
            <button
              v-if="!local && needsRead && !(subscription && sent)"
              class="primary read-first"
              :disabled="missing"
              @click="operate('preview')"
            >
              <LoaderCircle v-if="pending === 'preview'" class="spin" />
              <Download v-else />
              读取并预览
            </button>
            <button
              v-else-if="!subscription || !sent"
              class="flat preview-btn"
              :disabled="missing || (local && needsRead)"
              @click="handlePreview"
              :title="(subscription ? '检查节点' : '预览配置') + ' (' + shortcut + ' + Enter)'"
              :aria-label="subscription ? '检查节点' : '预览配置'"
            >
              <LoaderCircle v-if="pending === 'preview'" class="spin" />
              <Eye v-else />
              <span>{{ subscription ? '检查节点' : '预览配置' }}</span>
            </button>
            <button v-if="subscription && sent" class="flat preview-btn" @click="sent = ''">另建订阅</button>
            <button
              v-if="subscription && sent"
              class="primary export-primary"
              :disabled="!data.subs.some((s) => s.id === sent && s.current)"
              @click="openDialog('device', '签发设备链接', { id: sent })"
            >
              <Plus />
              添加其他设备
            </button>
            <button
              v-else-if="subscription"
              class="primary export-primary"
              aria-describedby="link-safety"
              :disabled="blocked || Boolean(preview?.blocked)"
              @click="operate('issue')"
            >
              <LoaderCircle v-if="pending === 'issue'" class="spin" />
              <Link2 v-else />
              生成订阅链接
            </button>
            <template v-else>
              <button
                class="secondary copy-action"
                :disabled="blocked"
                aria-label="复制配置"
                title="复制配置"
                @click="operate('copy')"
              >
                <Copy />
                <span>
                  复制
                  <span class="copy-suffix">配置</span>
                </span>
              </button>
              <button class="primary export-primary" :disabled="blocked" @click="operate('download')">
                <LoaderCircle v-if="pending === 'download'" class="spin" />
                <Download v-else />
                下载配置
              </button>
            </template>
          </div>
        </div>
      </section>
      <section
        ref="panel"
        tabindex="-1"
        class="results"
        :class="{ populated: preview || conversionError || autoBusy }"
        aria-label="转换结果"
        :aria-busy="autoBusy || !!pending"
      >
        <div v-if="autoBusy && !preview" class="row converting" role="status">
          <LoaderCircle class="spin" />
          本地转换中…
        </div>
        <div class="summary" ref="summary" v-if="conversionError || preview">
          <div v-if="conversionError" role="alert" class="error">
            <TriangleAlert />
            <span>{{ conversionError }}</span>
            <button v-if="errorLine" class="locate push" @click="locateError">定位输入</button>
          </div>
          <template v-if="preview">
            <div class="row wrap report-count" role="status">
              <span class="badge" :class="preview.count ? 'success' : 'neutral'">
                <CircleCheck v-if="preview.count" />
                有效 {{ preview.count }}
              </span>
              <span class="badge neutral" v-if="preview.duplicates">去重 {{ preview.duplicates }}</span>
              <span class="badge neutral" v-if="preview.filtered">筛除 {{ preview.filtered }}</span>
              <span class="badge invalid" v-if="preview.invalid">错误 {{ preview.invalid }}</span>
              <button
                class="flat push"
                v-if="preview.rows.length"
                :aria-expanded="details"
                @click="details = !details"
              >
                <ListFilter />
                解析明细
                <span v-if="issues.length">({{ issues.length }} 条需留意)</span>
                <ChevronDown />
              </button>
            </div>
            <div class="notice warn" v-for="w in preview.warnings" :key="w">
              <Info />
              {{ w }}
            </div>
            <div v-if="subscription && preview.blocked" class="notice warn">
              <TriangleAlert />
              <div>
                {{ preview.blocked }} 可以切换到配置文件下载或复制。
                <button v-if="preview.canResolve" class="flat on" @click="resolveConflicts">
                  自动处理名称并重新预览
                </button>
              </div>
            </div>
            <label v-if="resolveNames" class="check">
              <input v-model="resolveNames" type="checkbox" />
              使用节点库中的名称，为重名的新节点添加序号
            </label>
            <div v-if="details" class="pick-list">
              <div class="import-row" v-for="r in visibleRows" :key="r.index">
                <small>{{ rowLocation(r) }}</small>
                <span v-if="r.type" class="protocol" :class="r.type">{{ protocols[r.type] }}</span>
                <strong>{{ r.name }}</strong>
                <small class="push" :class="{ red: r.status === 'error' }">{{ r.message }}</small>
              </div>
              <button
                v-if="visibleRows.length < preview.rows.length"
                class="flat on"
                @click="rowLimit += 100"
              >
                继续显示明细（剩余 {{ preview.rows.length - visibleRows.length }} 条）
              </button>
            </div>
            <label v-if="preview.invalid && preview.count" class="check">
              <input v-model="skip" type="checkbox" />
              跳过 {{ preview.invalid }} 条错误，只转换 {{ preview.count }} 个有效节点
            </label>
          </template>
        </div>
        <template v-if="preview?.data && (local || (!subscription && showCode))">
          <PreviewPane
            v-model:folded="foldedCode"
            :title="format === 'base64' ? '编码前的链接' : preview.filename"
            :redacted="preview.data"
          />
        </template>
        <button v-if="preview || conversionError" class="flat back-input" @click="backToInput">
          <ArrowUp />
          返回输入
        </button>
      </section>
    </fieldset>
  </div>
</template>

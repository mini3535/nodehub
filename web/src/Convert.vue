<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch, nextTick } from 'vue'
import {
  FileUp,
  Eraser,
  FlaskConical,
  ShieldCheck,
  ChevronDown,
  SlidersHorizontal,
  Eye,
  Copy,
  Download,
  Link2,
  TriangleAlert,
  FileCheck2,
  RefreshCw,
  Check,
  ListFilter,
  Search,
  Info,
  LoaderCircle,
} from '@lucide/vue'
import {
  api as panelAPI,
  data,
  busy,
  session,
  notify,
  confirmAction,
  copy,
  openDialog,
  refresh,
  switchSub,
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
    title: 'OpenClash / Mihomo / Clash Meta',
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
    title: 'Shadowrocket / 通用混合',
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
  full: '下载完整 YAML 后在客户端导入本地配置。已有分流规则时可选择「仅节点 Provider」。',
  provider: '只生成 proxies 列表。将文件保存到客户端配置目录，用本地 proxy-providers 引用。',
  singbox: '生成 sing-box JSON，包含节点选择器和本机混合代理端口 2080。',
  base64: '将编码后的分享链接保存为文本文件，请确认目标客户端支持对应格式。',
  links: '每个节点一行，可直接复制到支持对应协议的客户端。',
}
const sample = [
  'vless://12345678-1234-4234-9234-000000000745@edge.example.invalid:1443?encryption=none&flow=xtls-rprx-vision&fp=chrome&pbk=MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY&security=reality&sid=0123abcd&sni=cdn.example.invalid&spx=%2Fdemo&type=tcp#东京%20·%20自建',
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
  clientKey = ref('mihomo'),
  template = ref('select'),
  rename = ref(true),
  include = ref(''),
  exclude = ref(''),
  protocol = ref('')
const label = ref(''),
  device = ref(''),
  ttl = ref(0),
  advanced = ref(false),
  error = ref(''),
  pending = ref(''),
  ticket = ref(''),
  skip = ref(false),
  resolveNames = ref(false),
  preview = shallowRef<Report>(),
  details = ref(false),
  panel = ref<HTMLElement>()
const client = computed(() => clients.find((c) => c.key === clientKey.value)!)
const format = computed<Format>(() =>
  client.value.format === 'full' && template.value === 'provider' ? 'provider' : client.value.format,
)
const output = computed(() => formats[format.value])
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
const waiting = computed(() => Boolean(pending.value || busy.value))
const missing = computed(() => (source.value === 'library' ? !ids.value.length : !text.value.trim()))
const needsRead = computed(() => remote.value.length > 0 && !ticket.value)
const blocked = computed(
  () =>
    waiting.value ||
    missing.value ||
    needsRead.value ||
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
const conversionError = computed(() => {
  if (error.value) return error.value
  const report = preview.value
  if (!report || skip.value) return ''
  const first = report.rows.find((r) => r.status === 'error')
  if (first) return rowLocation(first) + '，' + first.message
  if (!report.count)
    return report.filtered ? '筛选后没有可用节点，请调整高级设置。' : '未发现有效节点，请检查输入内容。'
  return ''
})
const policy = computed(() => data.value.policies.find((p) => p.id === template.value))
const isDemoInput = computed(() => raw.value === sample && source.value === 'paste')
function invalidate() {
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
let active = true
onBeforeUnmount(() => {
  active = false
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
  [
    source,
    raw,
    ids,
    clientKey,
    template,
    rename,
    resolveNames,
    include,
    exclude,
    protocol,
    () => data.value.rev,
  ],
  invalidate,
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
    include.value = exclude.value = protocol.value = ''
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
function clear() {
  raw.value = ''
  ids.value = []
  search.value = ''
  group.value = ''
  include.value = ''
  exclude.value = ''
  protocol.value = ''
  skip.value = false
  label.value = ''
  device.value = ''
  ttl.value = 0
  rename.value = true
  invalidate()
}
async function readFile(file?: File) {
  if (!file || waiting.value) return
  if (input.value) input.value.value = ''
  if (file.size > 2097152) {
    notify('文件不能超过 2 MiB，当前输入未替换', true)
    return
  }
  pending.value = 'file'
  try {
    raw.value = await file.text()
    error.value = ''
  } catch {
    error.value = '文件读取失败'
  } finally {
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
async function operate(action: 'preview' | 'download' | 'copy' | 'issue' | 'reload') {
  if (
    waiting.value ||
    missing.value ||
    (local && (needsRead.value || action === 'issue' || action === 'reload'))
  )
    return
  const rev = data.value.rev
  pending.value = action
  error.value = ''
  const firstPreview = !preview.value
  try {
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
      ticket.value = result.ticket
      if (!active) {
        forget()
        return
      }
    }
    if (!preview.value || action === 'preview' || action === 'reload') {
      const report = await api<Report>('convert/preview', payload())
      if (!active || data.value.rev !== rev) return
      preview.value = report
      details.value = Boolean(report.invalid || resolveNames.value)
      if (!report.count) return
    }
    if (
      !preview.value ||
      action === 'preview' ||
      action === 'reload' ||
      (preview.value.invalid && !skip.value)
    )
      return
    if (firstPreview && preview.value.warnings.length) {
      const verb = { issue: '生成订阅链接', download: '下载配置', copy: '复制配置' }[action]
      const shown = preview.value
      confirmAction(
        '请核对转换提示',
        shown.warnings.join('\n'),
        '继续' + verb,
        () => {
          if (preview.value === shown) void operate(action)
        },
        false,
      )
      return
    }
    if (action === 'issue') {
      if (preview.value.blocked) {
        error.value = preview.value.blocked
        return
      }
      const answer = await api<Result>('convert/issue', {
        ...payload(),
        name: device.value.trim() || client.value.device,
        expires: ttl.value ? Math.floor(Date.now() / 1000) + ttl.value * 86400 : 0,
      })
      if (!answer.token || !answer.id) throw new Error('未能生成订阅链接')
      const link = (data.value.publicUrl || location.origin) + '/s/' + answer.token
      switchSub(answer.id)
      openDialog('link', '订阅链接已生成', { id: answer.id, text: link, mode: format.value })
      label.value = ''
      try {
        await refresh()
      } catch {
        notify('链接已生成，请稍后刷新订阅列表', true)
      }
      return
    }
    const report = await api<Report>('convert/export', payload())
    if (!active || data.value.rev !== rev) return
    if (action === 'copy') await copy(report.data, '已复制完整配置，含节点凭据')
    else {
      const href = URL.createObjectURL(new Blob([report.data], { type: report.mime + ';charset=utf-8' }))
      const a = document.createElement('a')
      a.href = href
      a.download = report.filename
      a.click()
      window.setTimeout(() => URL.revokeObjectURL(href), 10000)
    }
  } catch (e) {
    error.value = e instanceof Error ? e.message : '转换失败，请检查输入'
    if (error.value.includes('已过期')) {
      forget()
      preview.value = undefined
    }
  } finally {
    pending.value = ''
    await nextTick()
    if (
      active &&
      (action === 'preview' || conversionError.value) &&
      panel.value &&
      panel.value.getBoundingClientRect().top > window.innerHeight * 0.6
    )
      panel.value.scrollIntoView({ block: 'start', behavior: 'smooth' })
  }
}
</script>
<template>
  <div class="converter">
    <div class="page-head">
      <div>
        <h1>{{ local ? '节点转换' : '订阅转换' }}</h1>
        <p v-if="local" class="muted">把自建节点转成 Clash、OpenClash 或 sing-box 可导入的配置文件</p>
        <p v-else class="muted">将自建节点或已有订阅转换为客户端配置</p>
      </div>
      <button class="secondary" :disabled="waiting" @click="useSample">
        <FlaskConical />
        试用示例
      </button>
    </div>
    <fieldset class="convert-grid" :disabled="waiting">
      <section class="panel stack source-card">
        <div class="row wrap step-title">
          <b class="step">1</b>
          <h2>{{ local ? '粘贴节点或导入文件' : '选择来源' }}</h2>
          <div v-if="!local" class="source-tabs push">
            <button :aria-pressed="source === 'paste'" @click="source = 'paste'">粘贴链接</button>
            <button :aria-pressed="source === 'library'" @click="source = 'library'">节点库</button>
          </div>
        </div>
        <template v-if="source === 'paste'">
          <textarea
            class="code convert-input"
            v-model="raw"
            spellcheck="false"
            autocapitalize="off"
            autocomplete="off"
            :aria-label="local ? '节点链接或配置' : '订阅地址或节点链接'"
            :placeholder="
              local
                ? '每行粘贴一个节点分享链接，或将配置文件拖到这里。支持 Base64、Mihomo YAML 和 sing-box JSON。'
                : '粘贴节点分享链接或 HTTPS 订阅地址，每行一个。支持 Base64、Mihomo YAML、sing-box JSON，也可拖入文件。'
            "
            @dragover.prevent
            @drop.prevent="readFile($event.dataTransfer?.files?.[0])"
          ></textarea>
          <div class="row wrap file-row">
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
            <small class="push" v-if="isDemoInput">虚构地址 · 仅供试用</small>
            <small class="push" v-else-if="!remote.length">2 MiB 以内 · 最多 3,000 条</small>
            <small class="push" v-else>检测到 {{ remote.length }} 个订阅地址</small>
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
        <template v-else>
          <div class="form-grid">
            <div class="input-wrap">
              <Search />
              <input v-model="search" type="search" placeholder="搜索节点" />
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
            <p class="padded" v-if="!choices.length">没有符合条件的已启用节点。</p>
          </div>
          <div class="row wrap">
            <button class="flat on" @click="toggleAll" :disabled="!choices.length">
              {{ all ? '取消当前结果' : '全选当前结果' }}
            </button>
            <small class="push">已选 {{ ids.length }} 个节点</small>
          </div>
        </template>
      </section>
      <section class="panel stack target-card">
        <div class="row step-title">
          <b class="step">2</b>
          <h2>选择客户端</h2>
          <span class="badge push">{{ output.extension }}</span>
        </div>
        <label class="field">
          目标客户端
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
                {{ p.name }}{{ p.id === 'select' ? ' · 默认' : '' }}
              </option>
            </optgroup>
            <option value="provider">仅节点 Provider · 保留本地规则</option>
          </select>
        </label>
        <div class="field" v-else>
          输出格式
          <div class="inset">{{ output.name }} · {{ output.detail }}</div>
        </div>
        <p class="target-note">
          <Info />
          {{
            local
              ? localNotes[format]
              : format === 'provider'
                ? '只生成 proxies 列表，需通过已有配置的 proxy-providers 引用。'
                : client.note
          }}
        </p>
        <small v-if="format === 'full' && policy?.mode !== 'select'">
          客户端会按需每 300 秒向 www.gstatic.com 检查可用性。
        </small>
      </section>
      <section class="panel advanced-panel span2">
        <button class="advanced-toggle" :aria-expanded="advanced" @click="advanced = !advanced">
          <SlidersHorizontal />
          高级设置
          <small>
            {{ [include, exclude, protocol].some(Boolean) ? '筛选已启用' : '节点筛选与同名处理' }}
          </small>
          <ChevronDown class="push" />
        </button>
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
        </div>
      </section>
      <section ref="panel" class="panel stack span2 results">
        <div class="row wrap step-title">
          <b class="step">3</b>
          <h2>{{ local ? '导出配置' : '生成订阅' }}</h2>
          <button class="flat push" @click="clear">
            <Eraser />
            清空
          </button>
        </div>
        <div v-if="!local" class="subscription-meta">
          <label class="field">
            订阅名称
            <input v-model="label" :placeholder="defaultName" maxlength="60" />
          </label>
          <label class="field">
            设备名称
            <input v-model="device" :placeholder="client.device" maxlength="50" />
          </label>
          <label class="field">
            链接有效期
            <select v-model="ttl">
              <option :value="0">长期有效</option>
              <option :value="1">1 天</option>
              <option :value="7">7 天</option>
              <option :value="30">30 天</option>
              <option :value="90">90 天</option>
            </select>
          </label>
        </div>
        <div class="actions wrap convert-actions">
          <button v-if="!local && needsRead" class="primary" :disabled="missing" @click="operate('preview')">
            <Download />
            读取并预览
          </button>
          <button
            v-else-if="!local"
            class="primary"
            :disabled="blocked || Boolean(preview?.blocked)"
            @click="operate('issue')"
          >
            <Link2 />
            生成订阅链接
          </button>
          <button
            v-if="local || !needsRead"
            :class="local ? 'primary' : 'secondary'"
            :disabled="missing || (local && needsRead)"
            @click="operate('preview')"
          >
            <Eye />
            预览配置
          </button>
          <button class="secondary" :disabled="blocked" @click="operate('download')">
            <Download />
            下载配置
          </button>
          <button class="secondary" :disabled="blocked" @click="operate('copy')">
            <Copy />
            复制配置
          </button>
          <LoaderCircle v-if="pending" class="spin" />
        </div>
        <small v-if="local">预览会隐藏凭据。下载和复制的配置包含完整凭据，请妥善保管。</small>
        <small v-else-if="session.demo">
          本机演示 v{{ session.version }} ·
          订阅链接仅限本机，重启后失效。给路由器使用请下载配置，或在自托管面板生成订阅。请用虚构节点试用。
        </small>
        <small v-else>
          生成链接会在节点库中保存节点并发布新订阅。预览、下载和复制不入库。文件及剪贴板含完整凭据。
        </small>
        <div v-if="remote.length && !local" class="notice">
          <Info />
          保存当前内容，不保留上游地址。设备刷新时读取最近发布的版本。
        </div>
        <div v-if="conversionError" role="alert" class="error">
          <TriangleAlert />
          {{ conversionError }}
        </div>
        <template v-if="preview">
          <div class="row wrap report-count" role="status">
            <FileCheck2 />
            <strong>{{ output.name }}</strong>
            <span class="badge success">有效 {{ preview.count }}</span>
            <span class="badge neutral" v-if="preview.duplicates">去重 {{ preview.duplicates }}</span>
            <span class="badge neutral" v-if="preview.filtered">筛除 {{ preview.filtered }}</span>
            <span class="badge" v-if="preview.invalid">错误 {{ preview.invalid }}</span>
            <small class="push" v-if="!local && preview.count && !preview.blocked">
              生成链接时新增 {{ preview.new }} 个，复用 {{ preview.count - preview.new }} 个
            </small>
          </div>
          <div class="notice warn" v-for="w in preview.warnings" :key="w">
            <Info />
            {{ w }}
          </div>
          <div v-if="preview.blocked" class="notice warn">
            <TriangleAlert />
            <div>
              {{ preview.blocked }} 仍可下载或复制配置。
              <button v-if="preview.canResolve" class="flat on" @click="resolveConflicts">
                自动处理名称并重新预览
              </button>
            </div>
          </div>
          <label v-if="resolveNames" class="check">
            <input v-model="resolveNames" type="checkbox" />
            使用节点库中的名称，为重名的新节点添加序号
          </label>
          <button
            class="advanced-toggle"
            v-if="preview.rows.length"
            :aria-expanded="details"
            @click="details = !details"
          >
            <ListFilter />
            解析明细
            <small>{{ issues.length }} 条需留意</small>
            <ChevronDown class="push" />
          </button>
          <div v-if="details" class="pick-list">
            <div class="import-row" v-for="r in preview.rows" :key="r.index">
              <small>{{ rowLocation(r) }}</small>
              <span v-if="r.type" class="protocol" :class="r.type">{{ protocols[r.type] }}</span>
              <strong>{{ r.name }}</strong>
              <small class="push" :class="{ red: r.status === 'error' }">{{ r.message }}</small>
            </div>
          </div>
          <label v-if="preview.invalid && preview.count" class="check">
            <input v-model="skip" type="checkbox" />
            跳过 {{ preview.invalid }} 条错误，只转换 {{ preview.count }} 个有效节点
          </label>
          <div class="stack slim" v-if="preview.data">
            <div class="row wrap">
              <Check />
              <strong>脱敏预览</strong>
              <small>{{ format === 'base64' ? '编码前的链接' : preview.filename }}</small>
            </div>
            <pre>{{ preview.data }}</pre>
          </div>
        </template>
      </section>
    </fieldset>
    <div class="row wrap supported">
      <ShieldCheck />
      <small v-if="local">仅在当前浏览器处理，节点数据不会上传。</small>
      <small v-else>由当前 NodeHub 实例转换，不使用第三方转换服务。</small>
      <small class="push">{{ Object.values(protocols).join(' · ') }}</small>
    </div>
  </div>
</template>

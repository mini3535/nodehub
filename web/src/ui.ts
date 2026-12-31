import type { OnlineDraft } from './online'
import { computed, nextTick, ref, shallowRef, watch } from 'vue'

export type Kind = 'vless' | 'vmess' | 'trojan' | 'anytls' | 'ss' | 'socks5' | 'hysteria2' | 'tuic'
export type ProxyEntry = {
  id: string
  name: string
  type: Kind
  server: string
  port: number
  options?: Record<string, any>
  tags: string[]
  groups: string[]
  serverId: string
  source: string
  disabled: boolean
  spiderX?: string
}
export type Group = { id: string; name: string }
export type Host = Group & { host: string; note: string }
export type Policy = Group & { mode: 'select' | 'url-test' | 'fallback'; rules: string[]; default: string }
export const formats = {
  full: { name: '完整配置', detail: 'Clash / Mihomo · 带策略和规则', extension: 'YAML' },
  provider: { name: '仅节点 Provider', detail: '由已有 Mihomo 配置引用', extension: 'YAML' },
  singbox: { name: 'sing-box', detail: '选择器与本机 2080 端口', extension: 'JSON' },
  base64: { name: '通用 Base64', detail: '编码后的分享链接集合', extension: 'TXT' },
  links: { name: '逐行分享链接', detail: '每个节点一行 URI', extension: 'TXT' },
}
export type Format = keyof typeof formats
export type Sub = Group & {
  format: Format
  ordered?: boolean
  scope: 'all' | 'nodes' | 'groups' | 'chains'
  chains?: string[]
  groups: string[]
  nodes: string[]
  excluded: string[]
  policyId: string
  current: number
  last: number
  single?: boolean
}
export type Chain = Group & { nodes: string[]; disabled: boolean }
export type User = Group & { subs: string[]; limit: number; expires: number; disabled: boolean }
export type Probe = { serverId: string; created: number }
export type Point = {
  serverId: string
  at: number
  cpu: number
  memoryUsed: number
  memoryTotal: number
  diskUsed: number
  diskTotal: number
  uptime: number
}
export type Device = Group & {
  userId?: string
  subId: string
  created: number
  expires: number
  revoked: boolean
}
export type Release = {
  chains?: boolean
  subId: string
  version: number
  time: number
  count: number
  format: Format
}
export type Catalog = {
  rev: number
  publicUrl: string
  nodes: ProxyEntry[]
  groups: Group[]
  servers: Host[]
  probes: Probe[]
  chains: Chain[]
  users: User[]
  policies: Policy[]
  subs: Sub[]
  devices: Device[]
  releases: Release[]
  events: { action: string; time: number; detail: string }[]
}
export type Session = {
  version: string
  role?: 'admin' | 'member' | ''
  account?: string
  authenticated: boolean
  initialized: boolean
  demo: boolean
  requiresKey: boolean
}
export type ImportItem = {
  index: number
  name: string
  type: Kind
  line: number
  sourceLine?: number
  status: 'ready' | 'error' | 'duplicate' | 'filtered'
  message: string
}
export type Preview = {
  id: string
  name: string
  count: number
  devices: string[]
  yaml: string
  format: Format
  warnings?: string[]
  diff: { added: string[]; removed: string[]; changed: string[]; dirty: boolean; formatChanged: boolean }
}
export type Page =
  | 'overview'
  | 'servers'
  | 'probes'
  | 'chains'
  | 'nodes'
  | 'convert'
  | 'policies'
  | 'subscriptions'
  | 'devices'
  | 'settings'
export const titles: Record<Page, string> = {
  overview: '工作台',
  servers: '服务器',
  probes: '探针中心',
  chains: '链式代理',
  nodes: '节点管理',
  convert: '订阅转换',
  policies: '分流策略',
  subscriptions: '订阅管理',
  devices: '用户与访问',
  settings: '系统设置',
}
export const protocols: Record<Kind, string> = {
  vless: 'VLESS',
  vmess: 'VMess',
  trojan: 'Trojan',
  anytls: 'AnyTLS',
  ss: 'SS',
  hysteria2: 'Hysteria2',
  socks5: 'SOCKS5',
  tuic: 'TUIC',
}
export const sources: Record<string, string> = {
  sample: '示例数据',
  manual: '手动添加',
  link: '链接导入',
  yaml: 'YAML 导入',
  singbox: 'sing-box 导入',
}
export const modes = { select: '手动选择', 'url-test': '自动选择', fallback: '故障转移' }
export const blank = (): Catalog => ({
  rev: 0,
  publicUrl: '',
  nodes: [],
  groups: [],
  servers: [],
  probes: [],
  chains: [],
  users: [],
  policies: [],
  subs: [],
  devices: [],
  events: [],
  releases: [],
})
export const data = shallowRef<Catalog>(blank())
export const session = ref<Session>({
  version: '',
  authenticated: false,
  initialized: false,
  demo: false,
  requiresKey: false,
})
export const loaded = ref(false),
  busy = ref(false),
  refreshing = ref(false),
  startError = ref('')
export const current = ref(''),
  currentSub = computed(() => data.value.subs.find((s) => s.id === current.value))
export const page = ref<Page>('convert'),
  mobileMenu = ref(false)
// A one-time handoff from the overview. A regular visit shows the entire library.
export const nextNodeFilter = ref<Kind | ''>('')
export function browseProtocol(protocol: Kind) {
  nextNodeFilter.value = protocol
  go('nodes')
}
export const conversionStart = shallowRef<
  | ({ ids: string[]; text: string; delivery: 'file' | 'link' } & Partial<
      Pick<OnlineDraft, 'client' | 'template'>
    >)
  | null
>(null)
export function startConversion(ids: string[] = [], text = '', delivery: 'file' | 'link' = 'file') {
  conversionStart.value = { ids: ids.slice(), text, delivery }
  go('convert')
}
type Preference = 'nh-theme' | 'nh-current' | 'nh-folded' | 'nh-view' | 'nh-client'
export function preference(key: Preference) {
  try {
    return localStorage.getItem(key)
  } catch {
    return null
  }
}
export function remember(key: Preference, value: string) {
  try {
    localStorage.setItem(key, value)
  } catch {
    // Optional UI preferences should not prevent the panel or converter from opening.
  }
}
export const theme = ref(preference('nh-theme') === 'dark' ? 'dark' : 'light')
export function setTheme(next: string) {
  theme.value = next
  document.documentElement.dataset.theme = next
  remember('nh-theme', next)
}
setTheme(theme.value)
export function go(to: Page) {
  closeDialog()
  mobileMenu.value = false
  page.value = to
  if (location.hash !== '#' + to) location.hash = to
  document.title = titles[to] + ' · NodeHub'
  window.scrollTo(0, 0)
}
export function readHash() {
  const to = location.hash.slice(1)
  if (to !== page.value) go(Object.hasOwn(titles, to) ? (to as Page) : 'convert')
  else document.title = titles[page.value] + ' · NodeHub'
}
export type DialogName =
  | 'node'
  | 'group'
  | 'server'
  | 'user'
  | 'chain'
  | 'chainPreview'
  | 'probe'
  | 'probeConfig'
  | 'trend'
  | 'policy'
  | 'subscription'
  | 'import'
  | 'preview'
  | 'history'
  | 'device'
  | 'share'
  | 'renew'
  | 'link'
  | 'batch'
  | 'health'
  | 'assign'
  | 'password'
  | 'help'
  | 'search'
  | 'provider'
export type Dialog = {
  kind: DialogName
  title: string
  chainPreset?: { format: 'full' | 'singbox'; policyId: string }
  ownerId?: string
  id: string
  ids: string[]
  mode: string
  text: string
  rev: number
}
export const dialog = ref<Dialog | null>(null),
  dialogError = ref('')
export function openDialog(kind: DialogName, title: string, props: Partial<Dialog> = {}) {
  dialogError.value = ''
  toast.value.text = ''
  dialog.value = { kind, title, id: '', ids: [], mode: '', text: '', rev: data.value.rev, ...props }
}
export function closeDialog() {
  dialog.value = null
  dialogError.value = ''
}
export const promptInfo = shallowRef<{
  title: string
  body: string
  label: string
  danger: boolean
  run: () => void
} | null>(null)
export function confirmAction(title: string, body: string, label: string, run: () => void, danger = true) {
  promptInfo.value = { title, body, label, run, danger }
}
// A one-time result must not replace a form opened while the request was in flight.
const readyLinks = ref<Partial<Dialog>[]>([])
export const issuing = ref(false)
export function deliverLink(id: string, text: string, mode: Format) {
  readyLinks.value.push({ id, text, mode })
}
watch([() => readyLinks.value.length, dialog, promptInfo], () => {
  if (!dialog.value && !promptInfo.value && session.value.authenticated && session.value.role !== 'member') {
    const result = readyLinks.value.shift()
    if (result) openDialog('link', '订阅链接已生成', result)
  }
})
export const toast = ref({ text: '', bad: false })
let timer = 0
export function notify(text: string, bad = false) {
  window.clearTimeout(timer)
  toast.value = { text, bad }
  timer = window.setTimeout(
    () => {
      toast.value.text = ''
    },
    bad ? 5500 : 2700,
  )
}
export function failure(e: unknown) {
  const message = e instanceof Error ? e.message : '操作失败，请重试'
  if (dialog.value) {
    dialogError.value = message
  } else {
    notify(message, true)
  }
}
export const dateText = (n: number, short = false) =>
  n
    ? new Intl.DateTimeFormat('zh-CN', {
        month: '2-digit',
        day: '2-digit',
        hour: '2-digit',
        minute: '2-digit',
        ...(!short ? { year: 'numeric' as const } : {}),
      }).format(new Date(n * 1000))
    : '长期有效'
export const endpoint = (n: ProxyEntry) =>
  (n.server.includes(':') ? '[' + n.server + ']' : n.server) + ':' + n.port
const now = ref(Date.now() / 1000)
window.setInterval(() => {
  now.value = Date.now() / 1000
}, 15000)
export const enabledUser = (u?: User) =>
  !!u && !u.disabled && (!u.expires || u.expires > Math.max(now.value, Date.now() / 1000))
export const isValid = (d: Device) =>
  !d.revoked &&
  (!d.expires || d.expires > Math.max(now.value, Date.now() / 1000)) &&
  (!d.userId || enabledUser(byId(data.value.users, d.userId)))
export const userDeviceCount = (id: string) =>
  data.value.devices.filter((d) => d.userId === id && isValid(d)).length
export const parseTags = (s: string) => [
  ...new Set(
    s
      .split(/[,，\n\s]+/)
      .map((x) => x.trim())
      .filter(Boolean),
  ),
]
export function chainReady(c?: Chain) {
  return !!c && !c.disabled && c.nodes.every((id) => data.value.nodes.some((n) => n.id === id && !n.disabled))
}
export function within(sub: Sub, n: ProxyEntry) {
  if (sub.scope === 'chains')
    return !!sub.chains?.some((id) => byId(data.value.chains, id)?.nodes.includes(n.id))
  return (
    !sub.excluded.includes(n.id) &&
    (sub.scope === 'all' ||
      (sub.scope === 'nodes' ? sub.nodes.includes(n.id) : n.groups.some((id) => sub.groups.includes(id))))
  )
}
export function members(sub: Sub) {
  return data.value.nodes.filter((n) => !n.disabled && within(sub, n))
}
export function draftCount(s: Sub) {
  return s.scope === 'chains'
    ? s.chains?.filter((id) => chainReady(byId(data.value.chains, id))).length || 0
    : members(s).length
}
export function releases(id: string) {
  return data.value.releases.filter((r) => r.subId === id)
}
export function liveFormat(s?: Sub) {
  return s && releases(s.id).find((r) => r.version === s.current)?.format
}
export function affected(ids: string[]) {
  const list = new Set(ids)
  const ns = data.value.nodes.filter((n) => list.has(n.id))
  return (
    data.value.subs
      .filter((a) => ns.some((n) => within(a, n)))
      .map((a) => a.name)
      .join('、') || '无'
  )
}
export const byId = <T extends Group>(arr: T[], id: string) => arr.find((v) => v.id === id)
export function switchSub(id: string) {
  current.value = id
  remember('nh-current', id)
}
export async function copy(
  value: string,
  msg = '已复制到剪贴板',
  fallback = '复制权限受限，请选中文字手动复制',
) {
  try {
    await navigator.clipboard.writeText(value)
    notify(msg)
  } catch {
    const box = document.createElement('textarea')
    box.value = value
    box.style.position = 'fixed'
    box.style.opacity = '0'
    ;(document.querySelector('dialog[open]') || document.body).appendChild(box)
    const focused = document.activeElement
    let copied = false
    try {
      box.readOnly = true
      box.select()
      copied = document.execCommand('copy')
    } catch {
      // Some HTTP and restricted contexts block both clipboard APIs.
    } finally {
      box.value = ''
      box.remove()
      if (focused instanceof HTMLElement) focused.focus({ preventScroll: true })
    }
    notify(copied ? msg : fallback, !copied)
  }
}
// Tell other tabs to re-check their own session without sharing account data.
export const authChanges = (() => {
  try {
    return new BroadcastChannel('nodehub-session')
  } catch {
    return null
  }
})()
export async function api<T = any>(op: string, payload?: unknown): Promise<T> {
  const options: RequestInit =
    payload === undefined
      ? {}
      : {
          method: 'POST',
          headers: { 'Content-Type': 'application/json', 'X-NodeHub': '1' },
          body: JSON.stringify(payload),
        }
  if (session.value.authenticated && session.value.account && op !== 'session') {
    options.headers = { ...options.headers, 'X-NodeHub-Account': session.value.account }
  }
  const owner = session.value
  let res: Response
  try {
    res = await fetch('/api/' + op, { ...options, cache: 'no-store', signal: AbortSignal.timeout(35000) })
  } catch {
    throw new Error('连接服务失败，请检查网络后刷新')
  }
  const answer = await res.json().catch(() => {
    throw new Error('服务返回格式错误，请检查反向代理')
  })
  if (!res.ok) {
    if (res.status === 401 && owner === session.value && session.value.authenticated) {
      signOutLocal()
    }
    throw new Error(answer.error || '提交失败')
  }
  if (['login', 'logout', 'setup'].includes(op)) authChanges?.postMessage('changed')
  return answer as T
}
function signOutLocal() {
  readyLinks.value = []
  session.value.authenticated = false
  session.value.role = ''
  session.value.account = ''
  toast.value.text = ''
  conversionStart.value = null
  nextNodeFilter.value = ''
  data.value = blank()
  closeDialog()
  promptInfo.value = null
  current.value = ''
  mobileMenu.value = false
}
export async function refresh(announce = false) {
  refreshing.value = true
  try {
    const owner = session.value
    const fresh = await api<Catalog>('state')
    if (owner !== session.value || !session.value.authenticated || fresh.rev < data.value.rev) return
    data.value = fresh
    const chosen = current.value || preference('nh-current') || ''
    current.value = byId(fresh.subs, chosen)?.id || fresh.subs[0]?.id || ''
    if (announce) notify('已刷新')
  } finally {
    refreshing.value = false
  }
}
export async function boot() {
  startError.value = ''
  try {
    session.value = await api<Session>('session')
    if (session.value.authenticated && session.value.role !== 'member') await refresh()
  } catch (e) {
    startError.value = (e as Error).message
  } finally {
    loaded.value = true
  }
}
export async function logout() {
  try {
    await api('logout', {})
    signOutLocal()
  } catch (e) {
    failure(e)
  }
}
export async function readPreview<T>(op: string, payload: Record<string, unknown>) {
  return api<T>(op, { ...payload, rev: dialog.value?.rev || data.value.rev })
}
export type Result = { ok: true; id?: string; count?: number; token?: string; probeToken?: string }
export async function save(
  op: string,
  payload: Record<string, unknown>,
  message = '',
  after?: (res: Result) => void,
) {
  if (busy.value) return
  const prev = dialog.value
  busy.value = true
  dialogError.value = ''
  try {
    const answer = await api<Result>(op, { ...payload, rev: prev?.rev || data.value.rev })
    if (prev === dialog.value) closeDialog()
    if (answer.probeToken)
      openDialog('probeConfig', '部署探针', {
        id: String(payload.id),
        text: answer.probeToken,
        mode: String(payload.mode || ''),
      })
    const link = answer.token ? (data.value.publicUrl || location.origin) + '/s/' + answer.token : ''
    if (link) openDialog('link', '设备链接已生成', { text: link, id: answer.id || String(payload.id || '') })
    try {
      await refresh()
    } catch {
      notify('操作已完成，列表未刷新，请手动刷新', true)
      return answer
    }
    if (message) notify(message)
    if (after) after(answer)
    return answer
  } catch (e) {
    failure(e)
  } finally {
    busy.value = false
  }
}
export function editNode(id = '') {
  openDialog('node', id ? '编辑节点' : '新增节点', { id })
}
export function editSub(id = '', ids: string[] = []) {
  openDialog('subscription', id ? '编辑订阅' : '新建订阅', { id, ids })
}
export function newChainSub(id: string, format: 'full' | 'singbox' = 'full', policyId = 'select') {
  openDialog('subscription', '新建链路订阅', { ids: [id], mode: 'chains', chainPreset: { format, policyId } })
}
export function preview(ids: string[]) {
  openDialog('preview', '预览并发布', { ids })
}
export async function focusSearch() {
  go('nodes')
  await nextTick()
  document.getElementById('node-search')?.focus()
}
export function confirmNodes(
  ids: string[],
  mode: 'delete' | 'disable' | 'enable' | 'exclude',
  done?: () => void,
) {
  const referenced = data.value.chains.filter((c) => c.nodes.some((id) => ids.includes(id)))
  if (mode === 'delete' && referenced.length) {
    notify('请先从链路「' + referenced[0].name + '」移除要删除的节点', true)
    return
  }
  const verb = { delete: '删除', disable: '停用', enable: '启用', exclude: '移出订阅' }[mode]
  const who = ids.length === 1 ? '「' + byId(data.value.nodes, ids[0])?.name + '」' : ids.length + ' 个节点'
  const impact =
    mode === 'exclude'
      ? '仅从「' + currentSub.value?.name + '」移出，节点库和其他订阅保持不变。'
      : '影响订阅草稿：' + affected(ids) + '。'
  confirmAction(
    verb + ' ' + who,
    impact +
      (mode === 'disable' && referenced.length
        ? '涉及 ' + referenced.length + ' 条链路，停用后将无法重新发布这些链路。'
        : '') +
      '已发布的配置会保留到下一次发布。' +
      (mode === 'delete' ? '删除后无法从节点库撤销。' : ''),
    verb,
    () => save('nodes/batch', { ids, mode, id: current.value }, '节点已' + verb, done),
    mode === 'delete' || mode === 'disable',
  )
}

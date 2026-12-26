<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  Plus,
  Layers,
  SquarePen,
  KeyRound,
  Trash2,
  ArrowUpRight,
  Rss,
  Smartphone,
  History,
  Server,
  Waypoints,
  Globe,
  ChevronRight,
  BookOpen,
  Send,
  MonitorSmartphone,
  Download,
  Sun,
  Moon,
  LockKeyhole,
  RefreshCw,
  ShieldCheck,
  ShieldOff,
  Activity,
  HardDrive,
  Info,
  Check,
  Link2,
} from '@lucide/vue'
import {
  data,
  session,
  page,
  titles,
  go,
  openDialog,
  editSub,
  preview,
  byId,
  dateText,
  isValid,
  members,
  releases,
  liveFormat,
  formats,
  save,
  confirmAction,
  theme,
  setTheme,
  current,
  switchSub,
  modes,
  notify,
  failure,
  busy,
  type Sub,
  type Device,
} from './ui'
const originFallback = () => location.origin
const origin = ref(data.value.publicUrl),
  selected = ref<string[]>([]),
  filter = ref(''),
  showAll = ref(false),
  backupBusy = ref(false)
const descriptions = {
  overview: '查看节点、订阅和设备授权的最新情况',
  servers: '登记已有的服务器，关联节点与主机信息',
  nodes: '',
  convert: '',
  policies: '为完整配置设置节点选择方式与分流规则',
  subscriptions: '管理发布范围、配置版本与设备分配',
  devices: '为不同设备单独签发链接，管理到期和撤销',
  settings: '管理访问安全、订阅地址、备份与外观',
}
watch(data, (fresh, old) => {
  if (origin.value === old.publicUrl) origin.value = fresh.publicUrl
  selected.value = selected.value.filter((id) => byId(fresh.subs, id))
  if (filter.value && !byId(fresh.subs, filter.value)) filter.value = ''
})
const activeCount = computed(() => data.value.devices.filter(isValid).length)
const metrics = computed(() => [
  {
    name: '可用配置',
    value: data.value.nodes.filter((n) => !n.disabled).length,
    meta: '共 ' + data.value.nodes.length + ' 个节点',
    icon: Layers,
    route: 'nodes' as const,
  },
  {
    name: '已发布订阅',
    value: data.value.subs.filter((a) => a.current > 0).length,
    meta: '共 ' + data.value.subs.length + ' 份订阅',
    icon: Rss,
    route: 'subscriptions' as const,
  },
  {
    name: '有效授权',
    value: activeCount.value,
    meta: '共 ' + data.value.devices.length + ' 条记录',
    icon: MonitorSmartphone,
    route: 'devices' as const,
  },
  {
    name: '服务器',
    value: data.value.servers.length,
    meta: '已登记的主机',
    icon: Server,
    route: 'servers' as const,
  },
])
const deviceRows = computed(() => data.value.devices.filter((d) => !filter.value || d.subId === filter.value))
function remove(kind: 'servers' | 'policies' | 'subs', id: string, name: string) {
  const text = {
    servers: '只移除登记和节点关联，保留节点与远端主机。',
    policies: '被订阅引用的策略需先解除引用。',
    subs: '该订阅的全部发布历史和设备链接将失效。节点库中的节点会保留。',
  }
  confirmAction('删除「' + name + '」', text[kind], '确认删除', () =>
    save(kind + '/delete', { id }, '已删除', () => {
      selected.value = []
    }),
  )
}
function scopeText(s: Sub) {
  return s.scope === 'all'
    ? '全部节点'
    : s.scope === 'groups'
      ? s.groups.map((id) => byId(data.value.groups, id)?.name).join('、')
      : '指定节点'
}
function manageDevice(d: Device) {
  if (isValid(d)) {
    confirmAction(
      '撤销「' + d.name + '」的链接',
      '撤销后此链接无法再次下载。已导入的配置仍可能可用，若凭据泄露还需在节点服务上更换凭据。',
      '撤销链接',
      () => save('devices/revoke', { id: d.id }, '链接已撤销'),
    )
  } else {
    confirmAction('删除授权记录', '这条失效记录将从列表移除。', '删除记录', () =>
      save('devices/delete', { id: d.id }, '记录已移除'),
    )
  }
}
async function downloadBackup() {
  backupBusy.value = true
  try {
    const res = await fetch('/api/backup', { cache: 'no-store' })
    if (!res.ok) throw new Error('备份下载失败，请重新登录后再试')
    const url = URL.createObjectURL(await res.blob())
    const a = document.createElement('a')
    a.download = 'nodehub-' + new Date().toISOString().slice(0, 10) + '.db'
    a.href = url
    a.click()
    window.setTimeout(() => URL.revokeObjectURL(url), 5000)
    notify('已生成备份，请单独保管主密钥')
  } catch (e) {
    failure(e)
  } finally {
    backupBusy.value = false
  }
}
</script>
<template>
  <div class="page-head">
    <div>
      <h1>{{ titles[page] }}</h1>
      <p class="muted">{{ descriptions[page] }}</p>
    </div>
    <div class="actions wrap">
      <button v-if="page === 'overview'" class="primary" @click="go('nodes')">
        管理节点
        <ChevronRight />
      </button>
      <button v-if="page === 'servers'" class="primary" @click="openDialog('server', '登记服务器')">
        <Plus />
        登记服务器
      </button>
      <button v-if="page === 'policies'" class="primary" @click="openDialog('policy', '新增分流策略')">
        <Plus />
        新增策略
      </button>
      <template v-if="page === 'subscriptions'">
        <button class="secondary" @click="go('convert')">从链接转换</button>
        <button class="secondary" v-if="selected.length" @click="preview(selected.slice())">
          <Send />
          发布选中 ({{ selected.length }})
        </button>
        <button class="primary" @click="editSub()">
          <Plus />
          新建订阅
        </button>
      </template>
      <button
        v-if="page === 'devices'"
        class="primary"
        @click="openDialog('device', '签发设备链接', { id: filter || current })"
      >
        <Plus />
        添加设备
      </button>
      <button v-if="page === 'settings'" class="secondary" @click="openDialog('help', '使用帮助')">
        <BookOpen />
        使用帮助
      </button>
    </div>
  </div>
  <template v-if="page === 'overview'">
    <div class="metrics">
      <button class="tile metric" v-for="m in metrics" :key="m.name" @click="go(m.route)">
        <div class="row">
          <span class="symbol"><component :is="m.icon" /></span>
          <strong>{{ m.name }}</strong>
          <ArrowUpRight class="push" />
        </div>
        <div class="row">
          <b>{{ m.value }}</b>
          <small>{{ m.meta }}</small>
        </div>
      </button>
    </div>
    <div class="overview-grid">
      <div class="panel">
        <div class="block-title">
          <h2>最近操作</h2>
          <button v-if="data.events.length > 8" class="flat" @click="showAll = !showAll">
            {{ showAll ? '收起' : '全部记录' }}
          </button>
        </div>
        <div class="event" v-for="(evt, i) in data.events.slice(0, showAll ? 150 : 8)" :key="i">
          <span class="event-mark"></span>
          <b>{{ evt.action }}</b>
          <span>{{ evt.detail }}</span>
          <small>{{ dateText(evt.time, true) }}</small>
        </div>
        <p class="muted" v-if="!data.events.length">操作记录会显示在这里。</p>
      </div>
      <div class="panel">
        <div class="block-title">
          <h2>发布概览</h2>
          <button class="flat" @click="go('subscriptions')">
            全部
            <ChevronRight />
          </button>
        </div>
        <button
          class="wide-row"
          v-for="s in data.subs.slice(0, 8)"
          :key="s.id"
          @click="openDialog('history', '发布记录', { id: s.id })"
        >
          <span class="symbol"><Rss /></span>
          <div>
            <strong>{{ s.name }}</strong>
            <small>
              {{ s.current ? '已发布 v' + s.current : '尚未发布' }} ·
              {{ s.format === 'full' ? '完整配置' : '仅节点' }}
            </small>
          </div>
          <ChevronRight class="push" />
        </button>
        <button v-if="!data.subs.length" class="wide-row" @click="editSub()">
          <Plus />
          创建第一份订阅
        </button>
        <button class="wide-row" @click="openDialog('health', '节点体检')">
          <span class="symbol"><Activity /></span>
          <div>
            <strong>配置检查</strong>
            <small>查看停用、重复和证书设置</small>
          </div>
          <ChevronRight class="push" />
        </button>
      </div>
    </div>
  </template>
  <template v-if="page === 'servers'">
    <div class="notice">
      <Info />
      这里仅登记服务器资产，便于按主机筛选节点。不会登录主机或修改远程服务。
    </div>
    <div class="tile-grid" v-if="data.servers.length">
      <article class="tile" v-for="s in data.servers" :key="s.id">
        <div class="row">
          <span class="symbol"><Server /></span>
          <div>
            <h3>{{ s.name }}</h3>
            <small>{{ s.host }}</small>
          </div>
        </div>
        <p>{{ s.note || '暂无备注' }}</p>
        <small>关联 {{ data.nodes.filter((n) => n.serverId === s.id).length }} 个节点</small>
        <div class="actions">
          <button class="secondary compact" @click="openDialog('server', '编辑服务器', { id: s.id })">
            <SquarePen />
            编辑
          </button>
          <button class="flat" @click="openDialog('node', '新增关联节点', { text: s.id })">
            <Plus />
            关联新节点
          </button>
          <button class="icon red push" title="删除服务器" @click="remove('servers', s.id, s.name)">
            <Trash2 />
          </button>
        </div>
      </article>
    </div>
    <div v-else class="empty">
      <Server />
      <h2>还没有登记服务器</h2>
      <p>外部导入的节点无需登记主机，也可以直接使用。</p>
      <button class="secondary" @click="openDialog('server', '登记服务器')">登记第一台主机</button>
    </div>
  </template>
  <template v-if="page === 'policies'">
    <div class="tile-grid">
      <article class="tile" v-for="p in data.policies" :key="p.id">
        <div class="row">
          <span class="symbol"><Waypoints /></span>
          <h3>{{ p.name }}</h3>
        </div>
        <div class="row wrap">
          <span class="badge">{{ modes[p.mode] }}</span>
          <small>{{ p.rules.length }} 条自定义规则</small>
        </div>
        <p>
          默认动作 · {{ p.default }}
          <br />
          {{ data.subs.filter((s) => s.policyId === p.id).length }} 份订阅引用
        </p>
        <div class="actions">
          <button class="secondary compact" @click="openDialog('policy', '编辑分流策略', { id: p.id })">
            <SquarePen />
            编辑
          </button>
          <button class="flat" @click="openDialog('policy', '复制为新策略', { id: p.id, mode: 'copy' })">
            复制策略
          </button>
          <button
            v-if="!['select', 'backup', 'speed'].includes(p.id)"
            class="icon red push"
            title="删除策略"
            @click="remove('policies', p.id, p.name)"
          >
            <Trash2 />
          </button>
        </div>
      </article>
    </div>
    <div class="notice">
      <Info />
      只有完整配置包含策略与规则。修改后需要在订阅管理中重新发布。
    </div>
  </template>
  <template v-if="page === 'subscriptions'">
    <div v-if="data.subs.length" class="stack sub-list">
      <article v-for="s in data.subs" :key="s.id" class="panel sub-card">
        <div class="row wrap">
          <input type="checkbox" :aria-label="'选择 ' + s.name" :value="s.id" v-model="selected" />
          <h2>{{ s.name }}</h2>
          <span class="badge">{{ formats[s.format].name }}</span>
          <span class="badge neutral" v-if="s.current && liveFormat(s) !== s.format">
            线上为{{ formats[liveFormat(s)!]?.name }}
          </span>
          <span class="badge" :class="s.current ? 'success' : 'neutral'">
            {{ s.current ? '已发布 v' + s.current : '草稿' }}
          </span>
          <button class="flat push" @click="switchSub(s.id)" :disabled="s.id === current">
            <Check v-if="s.id === current" />
            {{ s.id === current ? '当前订阅' : '设为当前' }}
          </button>
        </div>
        <div class="sub-info">
          <div>
            <small>草稿范围</small>
            <b>{{ scopeText(s) }}{{ s.excluded.length ? ' · 排除 ' + s.excluded.length : '' }}</b>
          </div>
          <div>
            <small>草稿 / 已发布节点</small>
            <b>
              {{ members(s).length }} /
              {{ releases(s.id).find((r) => r.version === s.current)?.count ?? '—' }}
            </b>
          </div>
          <div>
            <small>分流策略</small>
            <b>{{ s.format === 'full' ? byId(data.policies, s.policyId)?.name : '由客户端管理' }}</b>
          </div>
          <div>
            <small>有效授权</small>
            <b>{{ data.devices.filter((d) => d.subId === s.id && isValid(d)).length }} 台设备</b>
          </div>
        </div>
        <div class="actions wrap">
          <button class="primary compact" @click="preview([s.id])">
            <Send />
            预览并发布
          </button>
          <button
            class="secondary compact"
            v-if="s.current"
            @click="openDialog('device', '签发设备链接', { id: s.id })"
          >
            <Link2 />
            分配设备
          </button>
          <button class="flat" @click="editSub(s.id)">
            <SquarePen />
            编辑
          </button>
          <button v-if="s.current" class="flat" @click="openDialog('history', '发布记录', { id: s.id })">
            <History />
            历史版本
          </button>
          <button
            v-if="s.format === 'provider' || liveFormat(s) === 'provider'"
            class="flat"
            @click="openDialog('provider', '引用节点集合', { id: s.id })"
          >
            <BookOpen />
            使用说明
          </button>
          <button class="icon red push" title="删除订阅" @click="remove('subs', s.id, s.name)">
            <Trash2 />
          </button>
        </div>
      </article>
    </div>
    <div v-else class="empty">
      <Rss />
      <h2>为设备创建一份订阅</h2>
      <p>选择节点范围和输出格式，发布后即可签发独立链接。</p>
      <button class="primary" @click="editSub()">新建订阅</button>
    </div>
  </template>
  <template v-if="page === 'devices'">
    <div class="notice">
      <ShieldCheck />
      每台设备建议使用独立链接。链接仅在签发时可见，遗失后可重新签发。持有链接的人都可以下载配置。
    </div>
    <section class="panel">
      <div class="block-title wrap">
        <h2>
          设备授权
          <small>{{ activeCount }} 个生效中</small>
        </h2>
        <select v-model="filter" aria-label="选择订阅">
          <option value="">全部订阅</option>
          <option v-for="s in data.subs" :key="s.id" :value="s.id">{{ s.name }}</option>
        </select>
      </div>
      <div class="device-row" v-for="d in deviceRows" :key="d.id">
        <span class="symbol"><Smartphone /></span>
        <div>
          <strong>{{ d.name }}</strong>
          <small>{{ byId(data.subs, d.subId)?.name }}</small>
        </div>
        <span class="badge" :class="isValid(d) ? 'success' : 'neutral'">
          {{ isValid(d) ? '有效' : d.revoked ? '已撤销' : '已过期' }}
        </span>
        <div class="device-time">
          <small>签发于 {{ dateText(d.created) }}</small>
          <small>{{ d.expires ? '到期于 ' : '' }}{{ dateText(d.expires) }}</small>
        </div>
        <div class="actions">
          <button class="flat" @click="openDialog('renew', '重发设备链接', { id: d.id })">
            <RefreshCw />
            重发
          </button>
          <button class="flat red" @click="manageDevice(d)">
            <ShieldOff />
            {{ isValid(d) ? '撤销' : '清理' }}
          </button>
        </div>
      </div>
      <div class="empty plain" v-if="!deviceRows.length">
        <MonitorSmartphone />
        <h2>暂无设备授权</h2>
        <p>先发布订阅，再把链接添加到你的电脑或路由器。</p>
        <button class="secondary" @click="go('subscriptions')">查看订阅</button>
      </div>
    </section>
  </template>
  <template v-if="page === 'settings'">
    <div class="settings-grid">
      <form class="panel stack" @submit.prevent="save('settings/url', { text: origin }, '订阅地址已更新')">
        <div class="row">
          <span class="symbol"><Globe /></span>
          <h2>订阅地址</h2>
        </div>
        <label class="field">
          公开根地址
          <input v-model.trim="origin" type="url" :placeholder="'默认 ' + originFallback()" />
          <small>留空使用当前页面的来源。跨设备访问时填写独立的 HTTPS 根地址。</small>
        </label>
        <div>
          <button class="primary compact" :disabled="busy || origin === data.publicUrl">保存地址</button>
        </div>
      </form>
      <section class="panel stack">
        <div class="row">
          <span class="symbol"><LockKeyhole /></span>
          <h2>管理员安全</h2>
        </div>
        <p class="muted">
          {{
            session.demo
              ? '演示数据仅存在内存中，请勿输入真实的节点凭据。'
              : '会话最长有效 12 小时。修改密码将使其他设备的管理会话过期。'
          }}
        </p>
        <div v-if="!session.demo">
          <button class="secondary compact" @click="openDialog('password', '修改管理员密码')">
            <KeyRound />
            修改密码
          </button>
        </div>
        <span class="badge" v-else>演示模式</span>
      </section>
      <section class="panel stack">
        <div class="row">
          <span class="symbol"><HardDrive /></span>
          <h2>备份与恢复</h2>
        </div>
        <p class="muted">
          {{
            session.demo
              ? '演示环境不保存数据。正式环境可下载加密数据库备份。'
              : '备份包含加密的节点、发布历史和授权，不含主密钥。请在服务器上单独备份 master.key。'
          }}
        </p>
        <div class="actions wrap">
          <button
            v-if="!session.demo"
            class="secondary compact"
            :disabled="backupBusy"
            @click="downloadBackup"
          >
            <Download />
            {{ backupBusy ? '备份中…' : '下载备份' }}
          </button>
          <button class="flat" @click="openDialog('help', '备份与恢复', { mode: 'restore' })">
            恢复步骤
            <ChevronRight />
          </button>
        </div>
      </section>
      <section class="panel stack">
        <div class="row">
          <span class="symbol"><Sun /></span>
          <h2>外观</h2>
        </div>
        <p class="muted">偏好保存在当前浏览器。</p>
        <div class="actions">
          <button class="secondary" :class="{ on: theme === 'light' }" @click="setTheme('light')">
            <Sun />
            浅色
          </button>
          <button class="secondary" :class="{ on: theme === 'dark' }" @click="setTheme('dark')">
            <Moon />
            深色
          </button>
        </div>
      </section>
    </div>
    <small>NodeHub v{{ session.version }} · Apache-2.0</small>
  </template>
</template>

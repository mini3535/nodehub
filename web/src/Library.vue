<script setup lang="ts">
import PageHeader from './PageHeader.vue'
import { computed, ref, watch } from 'vue'
import Overview from './Overview.vue'
import Subscriptions from './Subscriptions.vue'
import UsersPanel from './Users.vue'
import { monitor, probeFocus, accessFocus } from './monitor'
import {
  Plus,
  SquarePen,
  KeyRound,
  Trash2,
  Smartphone,
  Server,
  Waypoints,
  ChevronRight,
  BookOpen,
  MonitorSmartphone,
  Download,
  Sun,
  Moon,
  RefreshCw,
  ShieldCheck,
  ShieldOff,
  Info,
  Search,
  ArrowRightLeft,
  Import,
  Gauge,
  Users,
  UserRoundPlus,
  Copy,
} from '@lucide/vue'
import {
  data,
  copy,
  session,
  page,
  go,
  openDialog,
  editSub,
  startConversion,
  byId,
  dateText,
  isValid,
  enabledUser,
  userDeviceCount,
  save,
  confirmAction,
  theme,
  setTheme,
  current,
  modes,
  notify,
  failure,
  busy,
  type Device,
} from './ui'
const accessTab = ref(accessFocus.value)
if (page.value === 'devices') accessFocus.value = 'devices'
const owner = ref('')
const { state: probeState } = monitor('', page.value === 'servers')
function showDevices(id: string) {
  accessTab.value = 'devices'
  resetFilters()
  owner.value = id
}
function newUser() {
  accessTab.value = 'users'
  openDialog('user', '新增用户')
}
function visitProbe(id: string) {
  probeFocus.value = id
  go('probes')
}
const originFallback = () => location.origin
const origin = ref(data.value.publicUrl),
  filter = ref(''),
  query = ref(''),
  status = ref(''),
  backupBusy = ref(false)
watch(data, (fresh, old) => {
  if (origin.value === old.publicUrl) origin.value = fresh.publicUrl
  if (owner.value && !byId(fresh.users, owner.value)) owner.value = ''
  if (filter.value && !byId(fresh.subs, filter.value)) filter.value = ''
})
const ownerFull = computed(() => {
  const u = byId(data.value.users, owner.value)
  return !!u && enabledUser(u) && userDeviceCount(u.id) >= u.limit
})
const canAdd = computed(() => {
  if (!owner.value) return hasPublished.value
  const u = byId(data.value.users, owner.value)
  return (
    !ownerFull.value && enabledUser(u) && data.value.subs.some((s) => s.current && u?.subs.includes(s.id))
  )
})
const needle = computed(() => query.value.trim().toLowerCase())
const deviceRows = computed(() =>
  data.value.devices.filter(
    (d) =>
      (!owner.value || d.userId === owner.value) &&
      (!filter.value || d.subId === filter.value) &&
      (!status.value || status.value === (isValid(d) ? 'active' : d.revoked ? 'revoked' : 'expired')) &&
      [d.name, byId(data.value.users, d.userId || '')?.name].join(' ').toLowerCase().includes(needle.value),
  ),
)
const hasPublished = computed(() => data.value.subs.some((s) => s.current))
function resetFilters() {
  owner.value = ''
  clearSearch()
}
function clearSearch() {
  query.value = status.value = filter.value = ''
}
function remove(kind: 'servers' | 'policies', id: string, name: string) {
  const text = {
    servers: '移除服务器登记、探针和监测历史。保留节点与远端主机。',
    policies: '被订阅引用的策略需先解除引用。',
  }
  confirmAction('删除「' + name + '」', text[kind], '确认删除', () =>
    save(kind + '/delete', { id }, '已删除'),
  )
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
  <PageHeader :class="'heading-' + page">
    <template v-if="page === 'overview'">
      <button class="secondary" @click="openDialog('import', '批量导入')">
        <Import />
        批量导入
      </button>
      <button class="primary" @click="go('convert')">
        <ArrowRightLeft />
        开始转换
      </button>
    </template>
    <button v-if="page === 'servers'" class="primary" @click="openDialog('server', '登记服务器')">
      <Plus />
      登记服务器
    </button>
    <button v-if="page === 'policies'" class="primary" @click="openDialog('policy', '新增分流策略')">
      <Plus />
      新增策略
    </button>
    <template v-if="page === 'subscriptions'">
      <button class="secondary" @click="startConversion([], '', 'link')">
        <ArrowRightLeft />
        从链接转换
      </button>
      <button class="primary" @click="editSub()">
        <Plus />
        新建订阅
      </button>
    </template>
    <button
      v-if="page === 'devices' && canAdd && accessTab === 'devices'"
      class="primary"
      @click="openDialog('device', '签发设备链接', { id: filter || current, ownerId: owner })"
    >
      <Plus />
      添加设备
    </button>
    <button
      v-if="page === 'devices'"
      :class="accessTab === 'devices' && canAdd ? 'secondary' : 'primary'"
      @click="newUser"
    >
      <UserRoundPlus />
      新增用户
    </button>
    <button v-if="page === 'settings'" class="secondary" @click="openDialog('help', '使用帮助')">
      <BookOpen />
      使用帮助
    </button>
  </PageHeader>
  <Overview v-if="page === 'overview'" />
  <template v-if="page === 'servers'">
    <div class="resource-list" v-if="data.servers.length">
      <article class="resource-row" v-for="s in data.servers" :key="s.id">
        <span class="symbol"><Server /></span>
        <div class="resource-info">
          <h2>{{ s.name }}</h2>
          <small>{{ s.host }} · {{ data.nodes.filter((n) => n.serverId === s.id).length }} 个节点</small>
          <small v-if="s.note">{{ s.note }}</small>
        </div>
        <button
          class="probe-jump"
          @click="visitProbe(s.id)"
          :aria-label="s.name + ' 探针中心 · ' + probeState(s.id)"
        >
          <Gauge />
          探针{{ probeState(s.id) }}
          <ChevronRight />
        </button>
        <div class="actions">
          <button class="flat" @click="openDialog('server', '编辑服务器', { id: s.id })">
            <SquarePen />
            编辑
          </button>
          <button class="flat" @click="openDialog('node', '新增关联节点', { text: s.id })">
            <Plus />
            关联新节点
          </button>
          <button
            class="icon red"
            title="删除服务器"
            :aria-label="'删除服务器 ' + s.name"
            @click="remove('servers', s.id, s.name)"
          >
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
    <p class="hint-row">
      <Info />
      登记仅用于关联节点和探针。面板不会登录或修改主机。
    </p>
  </template>
  <template v-if="page === 'policies'">
    <div class="resource-list">
      <article class="resource-row" v-for="p in data.policies" :key="p.id">
        <span class="symbol"><Waypoints /></span>
        <div class="resource-info">
          <div class="row wrap">
            <h2>{{ p.name }}</h2>
            <span v-if="p.name !== modes[p.mode]" class="badge">{{ modes[p.mode] }}</span>
          </div>
          <small>
            默认动作 {{ p.default }} · {{ p.rules.length }} 条自定义规则 ·
            {{ data.subs.filter((s) => s.policyId === p.id).length }} 份订阅
          </small>
        </div>
        <div class="actions">
          <button class="flat" @click="openDialog('policy', '编辑分流策略', { id: p.id })">
            <SquarePen />
            编辑
          </button>
          <button class="flat" @click="openDialog('policy', '复制为新策略', { id: p.id, mode: 'copy' })">
            <Copy />
            复制策略
          </button>
          <button
            v-if="!['select', 'backup', 'speed'].includes(p.id)"
            class="icon red"
            title="删除策略"
            :aria-label="'删除策略 ' + p.name"
            @click="remove('policies', p.id, p.name)"
          >
            <Trash2 />
          </button>
        </div>
      </article>
    </div>
    <div class="hint-row">
      <Info />
      只有完整配置包含策略与规则。修改后需要在订阅管理中重新发布。
    </div>
  </template>
  <Subscriptions v-if="page === 'subscriptions'" />
  <template v-if="page === 'devices'">
    <div class="access-switch" role="group" aria-label="访问管理方式">
      <button :aria-pressed="accessTab === 'users'" @click="accessTab = 'users'">
        <Users />
        订阅用户
        <small>{{ data.users.length }}</small>
      </button>
      <button :aria-pressed="accessTab === 'devices'" @click="showDevices('')">
        <Smartphone />
        设备授权
        <small>{{ data.devices.length }}</small>
      </button>
    </div>
    <UsersPanel v-if="accessTab === 'users'" @devices="showDevices" />
    <template v-else>
      <div v-if="owner" class="row wrap notice">
        当前用户 · {{ byId(data.users, owner)?.name }}
        <small v-if="ownerFull">设备已达上限，请先撤销旧链接或调整设备上限。</small>
        <button class="flat push" @click="resetFilters">查看全部设备</button>
      </div>
      <div class="collection-filters device-filters" v-if="data.devices.length">
        <div class="input-wrap">
          <Search />
          <input v-model="query" type="search" placeholder="搜索设备或用户名" aria-label="搜索设备" />
        </div>
        <select v-model="filter" aria-label="选择订阅">
          <option value="">全部订阅</option>
          <option v-for="s in data.subs.filter((s) => s.current)" :key="s.id" :value="s.id">
            {{ s.name }}
          </option>
        </select>
        <select v-model="status" aria-label="授权状态">
          <option value="">全部状态</option>
          <option value="active">有效</option>
          <option value="revoked">已撤销</option>
          <option value="expired">已过期</option>
        </select>
      </div>
      <section class="panel device-panel">
        <div class="block-title wrap" v-if="data.devices.length">
          <h2>
            设备授权
            <small>共 {{ deviceRows.length }} 条，{{ deviceRows.filter(isValid).length }} 条有效</small>
          </h2>
          <button class="flat" v-if="query || status || filter" @click="clearSearch">清除筛选</button>
        </div>
        <div class="device-row" v-for="d in deviceRows" :key="d.id">
          <span class="symbol"><Smartphone /></span>
          <div>
            <strong>{{ d.name }}</strong>
            <small>
              {{ byId(data.subs, d.subId)?.name }} · {{ byId(data.users, d.userId || '')?.name || '管理员' }}
            </small>
          </div>
          <span class="badge" :class="isValid(d) ? 'success' : 'neutral'">
            {{ isValid(d) ? '有效' : d.revoked ? '已撤销' : '已过期' }}
          </span>
          <div class="device-time">
            <small>签发于 {{ dateText(d.created) }}</small>
            <small>{{ d.expires ? '到期于 ' : '' }}{{ dateText(d.expires) }}</small>
          </div>
          <div class="actions">
            <button
              class="flat"
              v-if="
                !d.userId ||
                (enabledUser(byId(data.users, d.userId)) &&
                  byId(data.users, d.userId)?.subs.includes(d.subId) &&
                  (isValid(d) || userDeviceCount(d.userId) < byId(data.users, d.userId)!.limit))
              "
              @click="openDialog('renew', '重发设备链接', { id: d.id })"
            >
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
          <h2>
            {{ owner ? '该用户暂无匹配设备' : data.devices.length ? '没有匹配的设备' : '暂无设备授权' }}
          </h2>
          <p v-if="owner && !canAdd">请确认用户状态，并给用户分配已发布的订阅。</p>
          <p v-else-if="data.devices.length">请尝试其他设备名称或筛选条件。</p>
          <p v-else-if="hasPublished">点击「添加设备」，为电脑、手机或路由器签发独立链接。</p>
          <template v-else>
            <p>发布一份订阅后，就可以为设备签发链接。</p>
            <button class="secondary" @click="go('subscriptions')">查看订阅</button>
          </template>
        </div>
      </section>
      <p class="hint-row">
        <ShieldCheck />
        设备链接仅在签发时显示，持有人可下载配置。遗失后请重发。
      </p>
    </template>
  </template>
  <div v-if="page === 'settings'" class="settings-list">
    <section class="settings-section">
      <div class="setting-line access-address">
        <div>
          <h2>当前面板网址</h2>
          <a :href="originFallback()" target="_blank" rel="noopener noreferrer">{{ originFallback() }}</a>
        </div>
        <button class="flat" @click="copy(originFallback(), '已复制面板网址')">
          <Copy />
          复制网址
        </button>
      </div>
      <form
        class="setting-line address-form"
        @submit.prevent="save('settings/url', { text: origin }, '订阅地址已更新')"
      >
        <div>
          <label for="public-url">订阅地址</label>
          <p id="public-url-help">留空使用面板网址。设备从其他入口访问时，填写 HTTPS 根地址，可带端口。</p>
        </div>
        <div class="actions">
          <input
            id="public-url"
            type="url"
            v-model.trim="origin"
            :placeholder="originFallback()"
            aria-describedby="public-url-help"
          />
          <button class="primary compact" :disabled="busy || origin === data.publicUrl">保存地址</button>
        </div>
      </form>
    </section>
    <section class="settings-section">
      <div class="setting-line">
        <div>
          <h2>管理员安全</h2>
          <p>
            {{
              session.demo
                ? '演示数据仅存在内存中，请勿输入真实凭据。'
                : '会话最长有效 12 小时。修改密码将使其他设备的管理会话过期。'
            }}
          </p>
        </div>
        <button
          v-if="!session.demo"
          class="secondary compact"
          @click="openDialog('password', '修改管理员密码')"
        >
          <KeyRound />
          修改密码
        </button>
        <span class="badge" v-else>演示模式</span>
      </div>
      <div class="setting-line">
        <div>
          <h2>备份与恢复</h2>
          <p>
            {{
              session.demo
                ? '演示环境不保存数据。正式环境可下载加密数据库备份。'
                : '备份包含加密的节点、发布历史和授权。请在服务器上单独保存主密钥 master.key。'
            }}
          </p>
        </div>
        <div class="actions">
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
      </div>
      <div class="setting-line">
        <div>
          <h2>外观</h2>
          <p>仅在此浏览器生效</p>
        </div>
        <div class="switcher" role="group" aria-label="外观">
          <button :aria-pressed="theme === 'light'" @click="setTheme('light')">
            <Sun />
            浅色
          </button>
          <button :aria-pressed="theme === 'dark'" @click="setTheme('dark')">
            <Moon />
            深色
          </button>
        </div>
      </div>
    </section>
    <small>NodeHub v{{ session.version }} · Apache-2.0</small>
  </div>
</template>

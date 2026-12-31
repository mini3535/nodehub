<script setup lang="ts">
import { ref, watch, onMounted, onUnmounted, nextTick } from 'vue'
import {
  PanelsTopLeft,
  Server,
  Gauge,
  Network,
  Layers,
  Waypoints,
  Rss,
  ShieldCheck,
  Settings,
  Search,
  Command,
  RefreshCw,
  Moon,
  Sun,
  Ellipsis,
  LogOut,
  Eye,
  EyeOff,
  LockKeyhole,
  KeyRound,
  PanelLeftClose,
  PanelLeftOpen,
  ChevronDown,
  UserRound,
  Plus,
  CircleHelp,
  X,
  ArrowRight,
  ArrowRightLeft,
} from '@lucide/vue'
import {
  data,
  preference,
  remember,
  session,
  loaded,
  boot,
  logout,
  refresh,
  refreshing,
  page,
  titles,
  go,
  readHash,
  mobileMenu,
  theme,
  setTheme,
  dialog,
  openDialog,
  promptInfo,
  api,
  busy,
  failure,
  editSub,
  type Page,
  conversionStart,
  authChanges,
  type Session,
} from './ui'
import { receiveOnlineDraft } from './receive'
import Nodes from './Nodes.vue'
import Convert from './Convert.vue'
import Library from './Library.vue'
import Chains from './Chains.vue'
import Probes from './Probes.vue'
import Portal from './Portal.vue'
import DialogHost from './DialogHost.vue'
import Feedback from './Feedback.vue'
import { startError } from './ui'
const { receiving, cancel: stopReceiving } = receiveOnlineDraft()
const items: { id: Page; icon: any; section?: string; short?: string }[] = [
  { id: 'overview', icon: PanelsTopLeft, section: '常用', short: '工作台' },
  { id: 'convert', icon: ArrowRightLeft, short: '转换' },
  { id: 'nodes', icon: Layers, short: '节点' },
  { id: 'subscriptions', icon: Rss, short: '订阅' },
  { id: 'policies', icon: Waypoints, section: '配置与资源' },
  { id: 'chains', icon: Network },
  { id: 'servers', icon: Server },
  { id: 'probes', icon: Gauge },
  { id: 'devices', icon: ShieldCheck, section: '管理' },
  { id: 'settings', icon: Settings },
]
const shortcuts = items.filter((item) => item.short)
const mac = /Mac|iPad|iPhone/.test(navigator.platform)
const username = ref('admin')
const folded = ref(preference('nh-folded') === '1'),
  menu = ref(''),
  password = ref(''),
  repeat = ref(''),
  setupKey = ref(''),
  show = ref(false),
  loginError = ref('')
const reachable = ref(true)
const nav = ref<HTMLElement>()
const navButton = ref<HTMLButtonElement>()
const accountButton = ref<HTMLButtonElement>()
// Explicit handoffs replace the current in-memory draft.
const conversionKey = ref(0)
watch(
  conversionStart,
  (start) => {
    if (start?.ids.length || start?.text) conversionKey.value++
  },
  { flush: 'sync' },
)
const compact = window.matchMedia('(max-width: 900px)')
function closeDrawer() {
  menu.value = ''
  mobileMenu.value = false
}
watch(mobileMenu, async (open) => {
  await nextTick()
  if (open) {
    const current = nav.value?.querySelector<HTMLButtonElement>('.nav-link[aria-current]')
    const closeButton = nav.value?.querySelector<HTMLButtonElement>('.close-nav')
    const target = current?.getClientRects().length ? current : closeButton
    target?.focus()
  } else if (!dialog.value && compact.matches) navButton.value?.focus({ preventScroll: true })
})
let statusTimer = 0
async function statusCheck(event?: Event) {
  if ((!document.hidden || event?.type === 'message') && session.value.authenticated) {
    try {
      const status = await api<Session>('session')
      reachable.value = true
      if (
        !status.authenticated ||
        status.role !== session.value.role ||
        status.account !== session.value.account
      )
        location.reload()
    } catch {
      reachable.value = false
    }
  }
}
watch(
  () => session.value.authenticated,
  (active) => {
    if (active) reachable.value = true
    else {
      username.value = 'admin'
      document.title = '登录 · NodeHub'
    }
  },
)
function toggleFold() {
  folded.value = !folded.value
  remember('nh-folded', folded.value ? '1' : '0')
}
function keydown(e: KeyboardEvent) {
  if (e.key === 'Escape' && menu.value) {
    menu.value = ''
    accountButton.value?.focus({ preventScroll: true })
    return
  }
  if (e.key === 'Escape') {
    mobileMenu.value = false
  }
  if (
    session.value.authenticated &&
    session.value.role !== 'member' &&
    (e.metaKey || e.ctrlKey) &&
    e.key.toLowerCase() === 'k' &&
    !dialog.value &&
    !promptInfo.value &&
    !document.querySelector('dialog[open]')
  ) {
    e.preventDefault()
    openDialog('search', '搜索功能与节点')
  }
}
function outside(e: Event) {
  if (!(e.target as Element).closest('.has-menu')) menu.value = ''
}
function toggle(name: string) {
  menu.value = menu.value === name ? '' : name
}
watch([page, dialog], () => {
  menu.value = ''
  mobileMenu.value = false
})
async function signIn() {
  if (busy.value) return
  loginError.value = ''
  if (!session.value.initialized && repeat.value !== password.value) {
    loginError.value = '两次输入的密码不一致'
    return
  }
  busy.value = true
  try {
    await api(session.value.initialized ? 'login' : 'setup', {
      username: session.value.initialized ? username.value.trim() : 'admin',
      password: password.value,
      key: setupKey.value,
    })
    password.value = repeat.value = setupKey.value = ''
    show.value = false
    await boot()
    if (session.value.role === 'admin') document.title = titles[page.value] + ' · NodeHub'
  } catch (e) {
    loginError.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
onMounted(() => {
  readHash()
  compact.addEventListener('change', closeDrawer)
  boot()
  statusTimer = window.setInterval(statusCheck, 60000)
  document.addEventListener('visibilitychange', statusCheck)
  authChanges?.addEventListener('message', statusCheck)
  window.addEventListener('hashchange', readHash)
  window.addEventListener('keydown', keydown)
  document.addEventListener('click', outside)
})
onUnmounted(() => {
  compact.removeEventListener('change', closeDrawer)
  window.clearInterval(statusTimer)
  document.removeEventListener('visibilitychange', statusCheck)
  authChanges?.removeEventListener('message', statusCheck)
  window.removeEventListener('hashchange', readHash)
  window.removeEventListener('keydown', keydown)
  document.removeEventListener('click', outside)
})
function openSettings() {
  menu.value = ''
  go('settings')
}
</script>
<template>
  <Portal v-if="loaded && session.authenticated && session.role === 'member'" />
  <div
    v-else-if="!loaded || startError || !session.authenticated || !data.rev || receiving"
    class="gate"
    role="main"
  >
    <div v-if="!loaded || startError || (session.authenticated && !data.rev)" class="gate-status">
      <img src="/mark.svg" alt="" width="58" />
      <h2>{{ startError || '正在打开 NodeHub' }}</h2>
      <button v-if="startError" class="primary" @click="boot">重新连接</button>
    </div>
    <div v-else-if="receiving && session.authenticated" class="gate-status" role="status">
      <h2>正在接收在线转换的节点…</h2>
      <button class="secondary" @click="stopReceiving">取消接收</button>
    </div>
    <form v-else class="access-card" @submit.prevent="signIn">
      <div class="login-brand">
        <div class="brand">
          <img src="/mark.svg" alt="" />
          <span class="brand-text">NodeHub</span>
        </div>
      </div>
      <div class="access-fields stack">
        <div>
          <h1>{{ session.initialized ? '欢迎回来' : '创建管理员' }}</h1>
          <p v-if="receiving" class="muted">
            登录管理员账号后接收在线转换的节点，核对后再生成订阅链接。
            <button type="button" class="flat on" @click="stopReceiving">取消接收</button>
          </p>
          <p v-else class="muted">
            {{
              session.initialized
                ? '管理员使用 admin，订阅用户使用分配的账号。'
                : '首次使用，请设置管理员登录密码。'
            }}
          </p>
        </div>
        <label class="field" v-if="session.initialized">
          用户名
          <div class="input-wrap">
            <UserRound />
            <input
              type="text"
              name="username"
              autocomplete="username"
              required
              v-model.trim="username"
              placeholder="管理员为 admin"
            />
          </div>
        </label>
        <input
          v-else
          type="text"
          name="username"
          value="admin"
          autocomplete="username"
          hidden
          readonly
          aria-label="管理员"
        />
        <label v-if="session.requiresKey" class="field">
          初始化密钥
          <div class="input-wrap">
            <KeyRound />
            <input
              required
              type="password"
              autocomplete="off"
              v-model.trim="setupKey"
              placeholder="数据目录中的 setup.key"
            />
          </div>
          <small>请在服务器上查看 setup.key，初始化后自动失效。</small>
        </label>
        <label class="field">
          {{ session.initialized ? '密码' : '管理员密码' }}
          <div class="input-wrap">
            <LockKeyhole />
            <input
              required
              :type="show ? 'text' : 'password'"
              :autocomplete="session.initialized ? 'current-password' : 'new-password'"
              v-model="password"
              :minlength="session.initialized ? 1 : 12"
              :placeholder="session.initialized ? '输入密码' : '至少 12 个字符'"
            />
            <button type="button" class="icon" aria-label="切换密码可见性" @click="show = !show">
              <EyeOff v-if="show" />
              <Eye v-else />
            </button>
          </div>
        </label>
        <label v-if="!session.initialized" class="field">
          确认密码
          <input
            required
            v-model="repeat"
            :type="show ? 'text' : 'password'"
            placeholder="再次输入密码"
            autocomplete="new-password"
          />
        </label>
        <div v-if="loginError" class="error" role="alert">{{ loginError }}</div>
        <button class="primary large" :disabled="busy">
          {{ busy ? '处理中…' : session.initialized ? '登录控制台' : '开始使用' }}
          <ArrowRight />
        </button>
      </div>
    </form>
  </div>
  <div v-else class="shell" :class="{ folded, drawer: mobileMenu }">
    <div class="shade" v-if="mobileMenu" @click="mobileMenu = false"></div>
    <aside ref="nav" class="sidebar" id="console-nav" aria-label="控制台导航">
      <div class="brand-line">
        <button class="brand" @click="go('convert')" aria-label="NodeHub 首页">
          <img src="/mark.svg" alt="" />
          <span class="brand-text">NodeHub</span>
        </button>
        <button
          class="icon desktop-only fold-button"
          :aria-label="folded ? '展开侧边栏' : '折叠侧边栏'"
          :title="folded ? '展开侧边栏' : '折叠侧边栏'"
          :aria-expanded="!folded"
          @click="toggleFold"
        >
          <PanelLeftClose v-if="!folded" />
          <PanelLeftOpen v-else />
        </button>
        <button
          v-if="mobileMenu"
          class="icon mobile-only close-nav"
          aria-label="关闭菜单"
          @click="closeDrawer"
        >
          <X />
        </button>
      </div>
      <button
        class="find-button"
        @click="openDialog('search', '搜索功能与节点')"
        aria-label="全局搜索"
        title="全局搜索"
      >
        <Search />
        <span>快速搜索</span>
        <kbd class="desktop-only">
          <Command v-if="mac" />
          <template v-else>Ctrl</template>
          K
        </kbd>
      </button>
      <nav aria-label="主要导航">
        <template v-for="item in items" :key="item.id">
          <div v-if="item.section" class="nav-section" :class="{ 'dock-entry': item.short }">
            <span>{{ item.section }}</span>
          </div>
          <div class="nav-row" :class="{ 'dock-entry': item.short }">
            <button
              class="nav-link"
              :aria-label="titles[item.id]"
              :title="titles[item.id]"
              :aria-current="page === item.id ? 'page' : undefined"
              @click="go(item.id)"
            >
              <component :is="item.icon" />
              <span>{{ titles[item.id] }}</span>
              <b v-if="item.id === 'nodes' && data.nodes.length" aria-hidden="true">
                {{ data.nodes.length }}
              </b>
              <b v-if="item.id === 'subscriptions' && data.subs.length" aria-hidden="true">
                {{ data.subs.length }}
              </b>
            </button>
            <button
              v-if="item.id === 'subscriptions' && !data.subs.length && page !== 'subscriptions'"
              class="icon quick-create"
              aria-label="快速新建订阅"
              title="新建订阅"
              @click="editSub()"
            >
              <Plus />
            </button>
          </div>
        </template>
      </nav>
      <div class="side-bottom">
        <div class="build" :title="reachable ? '服务运行中' : '连接中断'" role="status">
          <i :class="['dot', reachable ? 'good' : 'bad']"></i>
          <span>{{ reachable ? (session.demo ? '本机演示' : '服务运行中') : '连接中断' }}</span>
          <small>v{{ session.version }}</small>
        </div>
        <div class="side-tools">
          <div class="has-menu">
            <button
              ref="accountButton"
              class="account"
              title="管理员菜单"
              :aria-expanded="menu === 'account'"
              aria-label="管理员菜单"
              @click="toggle('account')"
            >
              <span class="avatar"><UserRound /></span>
              <span>管理员</span>
              <ChevronDown />
            </button>
            <div class="menu" v-if="menu === 'account'">
              <button @click="openSettings()">
                <Settings />
                系统设置
              </button>
              <button @click="openDialog('help', '使用帮助')">
                <CircleHelp />
                使用帮助
              </button>
              <button v-if="!session.demo" @click="logout">
                <LogOut />
                退出登录
              </button>
            </div>
          </div>
          <button
            class="icon refresh-btn"
            title="刷新"
            aria-label="刷新"
            :disabled="refreshing || busy"
            @click="refresh(true).catch(failure)"
          >
            <RefreshCw :class="{ spin: refreshing }" />
          </button>
          <button
            class="icon"
            title="切换外观"
            aria-label="切换外观"
            @click="setTheme(theme === 'dark' ? 'light' : 'dark')"
          >
            <Moon v-if="theme === 'light'" />
            <Sun v-else />
          </button>
        </div>
      </div>
    </aside>
    <div class="main" :inert="mobileMenu">
      <main :class="'page-' + page">
        <KeepAlive :max="1"><Convert v-if="page === 'convert'" :key="conversionKey" /></KeepAlive>
        <Nodes v-if="page === 'nodes'" />
        <Probes v-else-if="page === 'probes'" />
        <Chains v-else-if="page === 'chains'" />
        <Library v-else-if="page !== 'convert'" :key="page" />
      </main>
      <nav class="mobile-tabs" aria-label="常用功能">
        <a
          v-for="item in shortcuts"
          :key="item.id"
          :href="'#' + item.id"
          :aria-current="page === item.id ? 'page' : undefined"
          @click.prevent="go(item.id)"
        >
          <component :is="item.icon" />
          {{ item.short }}
        </a>
        <button
          ref="navButton"
          aria-label="打开菜单"
          aria-controls="console-nav"
          :aria-expanded="mobileMenu"
          :class="{ active: !shortcuts.some((i) => i.id === page) }"
          @click="mobileMenu = true"
        >
          <Ellipsis />
          更多
        </button>
      </nav>
    </div>
    <DialogHost v-if="dialog" :key="dialog.kind + '-' + dialog.id" />
  </div>
  <Feedback />
</template>

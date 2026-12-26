<script setup lang="ts">
import { ref, watch, onMounted, onUnmounted, nextTick } from 'vue'
import {
  PanelsTopLeft,
  Server,
  Layers,
  Waypoints,
  Rss,
  ShieldCheck,
  Settings,
  Search,
  Command,
  ChevronsUpDown,
  RefreshCw,
  Moon,
  Sun,
  Menu,
  LogOut,
  Eye,
  EyeOff,
  LockKeyhole,
  KeyRound,
  Check,
  TriangleAlert,
  X,
  PanelLeftClose,
  PanelLeftOpen,
  ChevronDown,
  ChevronRight,
  FlaskConical,
  CloudCheck,
  UserRound,
  Plus,
  Flower2,
  ArrowRight,
  ArrowRightLeft,
} from '@lucide/vue'
import {
  data,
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
  toast,
  api,
  busy,
  failure,
  current,
  currentSub,
  switchSub,
  editSub,
  type Page,
} from './ui'
import Nodes from './Nodes.vue'
import Convert from './Convert.vue'
import Library from './Library.vue'
import DialogHost from './DialogHost.vue'
import { startError } from './ui'
const items: { id: Page; icon: any; section?: string }[] = [
  { id: 'overview', icon: PanelsTopLeft, section: '工作空间' },
  { id: 'servers', icon: Server },
  { id: 'nodes', icon: Layers },
  { id: 'convert', icon: ArrowRightLeft },
  { id: 'policies', icon: Waypoints },
  { id: 'subscriptions', icon: Rss },
  { id: 'devices', icon: ShieldCheck, section: '系统' },
  { id: 'settings', icon: Settings },
]
const folded = ref(localStorage.getItem('nh-folded') === '1'),
  menu = ref(''),
  password = ref(''),
  repeat = ref(''),
  setupKey = ref(''),
  show = ref(false),
  loginError = ref('')
const confirmBox = ref<HTMLDialogElement>()
const reachable = ref(true)
let statusTimer = 0
async function statusCheck() {
  if (!document.hidden && session.value.authenticated) {
    try {
      const status = await api<{ authenticated: boolean }>('session')
      reachable.value = true
      if (!status.authenticated && session.value.authenticated) await refresh()
    } catch {
      reachable.value = false
    }
  }
}
watch(
  () => session.value.authenticated,
  (active) => {
    if (active) reachable.value = true
  },
)
function toggleFold() {
  folded.value = !folded.value
  localStorage.setItem('nh-folded', folded.value ? '1' : '0')
}
function keydown(e: KeyboardEvent) {
  if (e.key === 'Escape') {
    menu.value = ''
    mobileMenu.value = false
  }
  if (
    session.value.authenticated &&
    (e.metaKey || e.ctrlKey) &&
    e.key.toLowerCase() === 'k' &&
    !dialog.value &&
    !promptInfo.value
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
  if (dialog.value) mobileMenu.value = false
})
watch(promptInfo, async (value) => {
  await nextTick()
  if (value) confirmBox.value?.showModal()
  else confirmBox.value?.close()
})
function accept() {
  const p = promptInfo.value
  promptInfo.value = null
  p?.run()
}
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
      password: password.value,
      key: setupKey.value,
    })
    password.value = repeat.value = setupKey.value = ''
    show.value = false
    await boot()
  } catch (e) {
    loginError.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
onMounted(() => {
  readHash()
  boot()
  statusTimer = window.setInterval(statusCheck, 60000)
  document.addEventListener('visibilitychange', statusCheck)
  window.addEventListener('hashchange', readHash)
  window.addEventListener('keydown', keydown)
  document.addEventListener('click', outside)
})
onUnmounted(() => {
  window.clearInterval(statusTimer)
  document.removeEventListener('visibilitychange', statusCheck)
  window.removeEventListener('hashchange', readHash)
  window.removeEventListener('keydown', keydown)
  document.removeEventListener('click', outside)
})
function selectSubscription(id: string) {
  switchSub(id)
  menu.value = ''
}
function openSettings() {
  menu.value = ''
  go('settings')
}
</script>
<template>
  <div v-if="!loaded || startError || !session.authenticated || !data.rev" class="gate">
    <div v-if="!loaded || startError || (session.authenticated && !data.rev)" class="gate-status">
      <img src="/mark.svg" alt="" width="58" />
      <h2>{{ startError || '正在打开 NodeHub' }}</h2>
      <button v-if="startError" class="primary" @click="boot">重新连接</button>
    </div>
    <form v-else class="access-card" @submit.prevent="signIn">
      <div class="access-garden">
        <div class="brand">
          <img src="/mark.svg" alt="" />
          Node
          <span>Hub</span>
        </div>
      </div>
      <div class="access-fields stack">
        <div>
          <h1>{{ session.initialized ? '欢迎回来' : '创建管理员' }}</h1>
          <p class="muted">
            {{ session.initialized ? '登录以管理你的节点与订阅' : '首次使用，请设置管理员登录密码。' }}
          </p>
        </div>
        <input
          type="text"
          name="username"
          value="admin"
          autocomplete="username"
          class="visually-hidden"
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
          管理员密码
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
    <aside class="sidebar">
      <button class="brand" @click="go('nodes')" aria-label="NodeHub 首页">
        <img src="/mark.svg" alt="" />
        <span class="brand-text">
          Node
          <span>Hub</span>
        </span>
      </button>
      <button class="find-button" @click="openDialog('search', '搜索功能与节点')" aria-label="全局搜索">
        <Search />
        <span>快速搜索</span>
        <kbd>
          <Command />
          K
        </kbd>
      </button>
      <nav aria-label="主要导航">
        <template v-for="item in items" :key="item.id">
          <div v-if="item.section" class="nav-section">
            <span>{{ item.section }}</span>
          </div>
          <button
            class="nav-link"
            :aria-label="titles[item.id]"
            :title="titles[item.id]"
            :aria-current="page === item.id ? 'page' : undefined"
            @click="go(item.id)"
          >
            <component :is="item.icon" />
            <span>{{ titles[item.id] }}</span>
            <b v-if="item.id === 'nodes' && data.nodes.length">{{ data.nodes.length }}</b>
          </button>
        </template>
      </nav>
      <div class="side-bottom">
        <div class="workspace" :title="session.demo ? '演示模式，重启后重置' : '自托管服务'">
          <span class="workspace-icon">
            <FlaskConical v-if="session.demo" />
            <CloudCheck v-else />
          </span>
          <div>
            <strong>{{ session.demo ? '演示空间' : '本地工作区' }}</strong>
            <small>{{ session.demo ? '数据仅在本次运行有效' : '自托管 · v' + session.version }}</small>
          </div>
        </div>
        <div class="build">
          <i :class="['dot', reachable ? 'good' : 'hysteria2']"></i>
          <span>{{ reachable ? '服务运行中' : '连接中断' }}</span>
          <small>v{{ session.version }}</small>
        </div>
      </div>
    </aside>
    <div class="main">
      <header class="topbar">
        <button class="icon mobile-only" aria-label="打开菜单" @click="mobileMenu = true"><Menu /></button>
        <button class="icon desktop-only" aria-label="折叠侧边栏" @click="toggleFold">
          <PanelLeftClose v-if="!folded" />
          <PanelLeftOpen v-else />
        </button>
        <div class="crumb">
          <span>控制台</span>
          <ChevronRight />
          <strong>{{ titles[page] }}</strong>
        </div>
        <div class="right-tools">
          <div class="has-menu" v-if="data.subs.length">
            <button class="current" :aria-expanded="menu === 'sub'" @click="toggle('sub')">
              <Rss />
              <span>{{ currentSub?.name || '切换订阅' }}</span>
              <ChevronsUpDown />
            </button>
            <div class="menu" v-if="menu === 'sub'">
              <div class="menu-label">当前订阅</div>
              <div class="menu-list">
                <button
                  v-for="sub in data.subs"
                  :key="sub.id"
                  @click="selectSubscription(sub.id)"
                  :class="{ picked: sub.id === current }"
                >
                  <span>{{ sub.name }}</span>
                  <Check v-if="sub.id === current" />
                </button>
              </div>
              <hr />
              <button @click="editSub()">
                <Plus />
                新建订阅
              </button>
            </div>
          </div>
          <button v-else class="current" @click="editSub()">
            <Plus />
            新建订阅
          </button>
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
          <span class="divider"></span>
          <div class="has-menu">
            <button class="account" aria-label="管理员菜单" @click="toggle('account')">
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
                <Flower2 />
                使用帮助
              </button>
              <button v-if="!session.demo" @click="logout">
                <LogOut />
                退出登录
              </button>
            </div>
          </div>
        </div>
      </header>
      <main>
        <Nodes v-if="page === 'nodes'" />
        <Convert v-else-if="page === 'convert'" />
        <Library v-else :key="page" />
      </main>
    </div>
    <DialogHost v-if="dialog" :key="dialog.kind + '-' + dialog.id" />
    <dialog
      ref="confirmBox"
      class="modal confirm-box"
      @cancel.prevent="promptInfo = null"
      aria-labelledby="confirm-title"
    >
      <template v-if="promptInfo">
        <div class="modal-head">
          <h2 id="confirm-title">{{ promptInfo.title }}</h2>
          <button class="icon" aria-label="关闭" @click="promptInfo = null"><X /></button>
        </div>
        <div class="modal-body">
          <p class="confirm-text">{{ promptInfo.body }}</p>
        </div>
        <div class="modal-foot">
          <button class="secondary" autofocus @click="promptInfo = null">取消</button>
          <button :class="promptInfo.danger ? 'danger' : 'primary'" @click="accept">
            {{ promptInfo.label }}
          </button>
        </div>
      </template>
    </dialog>
  </div>
  <Teleport :to="dialog ? 'dialog.main-dialog' : 'body'" defer v-if="toast.text && !dialog">
    <div class="toast" :class="{ failed: toast.bad }" role="status">
      <TriangleAlert v-if="toast.bad" />
      <Check v-else />
      {{ toast.text }}
    </div>
  </Teleport>
</template>

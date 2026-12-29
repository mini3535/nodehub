<script setup lang="ts">
import { onMounted, ref, computed } from 'vue'
import { RefreshCw, LogOut, KeyRound, Rss, Link2, Smartphone, ShieldOff, Sun, Moon } from '@lucide/vue'
import {
  api,
  busy,
  logout,
  openDialog,
  dialog,
  confirmAction,
  formats,
  byId,
  dateText,
  notify,
  failure,
  theme,
  setTheme,
  type Device,
  type Group,
  type Format,
} from './ui'
import DialogHost from './DialogHost.vue'
type Portal = {
  name: string
  limit: number
  expires: number
  publicUrl: string
  subs: (Group & { format: Format; version: number })[]
  devices: Device[]
}
const me = ref<Portal>(),
  subId = ref(''),
  name = ref(''),
  error = ref('')
const full = computed(() => !!me.value && me.value.devices.length >= me.value.limit)
const chosen = computed(() => byId(me.value?.subs || [], subId.value))
async function load() {
  error.value = ''
  try {
    me.value = await api<Portal>('me')
    if (!chosen.value) subId.value = me.value.subs[0]?.id || ''
  } catch (e) {
    error.value = (e as Error).message
  }
}
onMounted(() => {
  document.title = '我的订阅 · NodeHub'
  load()
})
async function action(op: 'issue' | 'renew' | 'revoke', dev?: Device) {
  if (busy.value || !me.value) return
  busy.value = true
  try {
    const sub = dev ? byId(me.value.subs, dev.subId) : chosen.value
    const r = await api<{ token?: string }>('me/' + op, {
      id: dev?.id || subId.value,
      name: dev?.name || name.value,
    })
    if (r.token) {
      openDialog('link', '设备链接已生成', {
        mode: sub?.format,
        text: (me.value.publicUrl || location.origin) + '/s/' + r.token,
      })
      name.value = ''
    } else notify('链接已撤销')
    await load()
  } catch (e) {
    failure(e)
    await load()
  } finally {
    busy.value = false
  }
}
function manage(dev: Device, renew = false) {
  confirmAction(
    (renew ? '重发' : '撤销') + '「' + dev.name + '」的链接',
    '原链接将立即失效。设备上已保存的配置仍可能可用。',
    renew ? '确认重发' : '撤销链接',
    () => action(renew ? 'renew' : 'revoke', dev),
  )
}
</script>
<template>
  <header class="portal-header">
    <div class="row">
      <div class="brand">
        <img src="/mark.svg" alt="" />
        <span class="brand-text">NodeHub</span>
      </div>
      <button class="icon push" aria-label="切换外观" @click="setTheme(theme === 'light' ? 'dark' : 'light')">
        <Moon v-if="theme === 'light'" />
        <Sun v-else />
      </button>
      <button class="flat" @click="logout" :disabled="busy">
        <LogOut />
        退出登录
      </button>
    </div>
  </header>
  <main class="portal">
    <div class="page-head">
      <div>
        <h1>我的订阅</h1>
        <p v-if="me">{{ me.name }} · {{ me.expires ? '到期于 ' : '' }}{{ dateText(me.expires) }}</p>
      </div>
      <div class="actions">
        <button class="flat" @click="openDialog('password', '修改密码')">
          <KeyRound />
          修改密码
        </button>
        <button class="icon" aria-label="刷新" @click="load"><RefreshCw /></button>
      </div>
    </div>
    <div v-if="error" class="error" role="alert">{{ error }}</div>
    <template v-if="me">
      <form class="panel stack" v-if="me.subs.length && !full" @submit.prevent="action('issue')">
        <div class="row wrap">
          <span class="symbol"><Rss /></span>
          <h2>添加设备</h2>
          <small class="push">{{ me.subs.length }} 份可用订阅</small>
        </div>
        <div class="form-grid">
          <label class="field">
            选择订阅
            <select v-model="subId">
              <option v-for="s in me.subs" :value="s.id" :key="s.id">
                {{ s.name }} · {{ formats[s.format].name }} · v{{ s.version }}
              </option>
            </select>
          </label>
          <label class="field">
            设备名称
            <input required v-model.trim="name" placeholder="如 家庭路由器" maxlength="50" />
          </label>
        </div>
        <div class="row wrap">
          <small>链接只显示一次，请妥善保存。</small>
          <button class="primary push" :disabled="busy || !chosen">
            <Link2 />
            生成设备链接
          </button>
        </div>
      </form>
      <section v-if="!me.subs.length" class="empty">
        <Rss />
        <h2>暂时没有可用订阅</h2>
        <p>请联系管理员分配并发布订阅。</p>
      </section>
      <section class="panel">
        <div class="block-title wrap">
          <h2>我的设备</h2>
          <small>{{ me.devices.length }} / {{ me.limit }} 台</small>
        </div>
        <p v-if="full && me.subs.length" class="portal-limit">设备已达上限。要添加新设备，请先撤销一个旧链接。</p>
        <p v-else-if="!me.devices.length">生成链接后，可在这里重发或撤销。</p>
        <div class="portal-device row wrap" v-for="d in me.devices" :key="d.id">
          <span class="symbol"><Smartphone /></span>
          <div>
            <strong>{{ d.name }}</strong>
            <small>
              {{ byId(me.subs, d.subId)?.name }} · {{ d.expires ? '到期于 ' : '' }}{{ dateText(d.expires) }}
            </small>
          </div>
          <div class="actions push">
            <button class="flat" :disabled="busy" @click="manage(d, true)">
              <RefreshCw />
              重发
            </button>
            <button class="flat red" :disabled="busy" @click="manage(d)">
              <ShieldOff />
              撤销
            </button>
          </div>
        </div>
      </section>
    </template>
  </main>
  <DialogHost v-if="dialog && ['link', 'password'].includes(dialog.kind)" :key="dialog.kind" />
</template>

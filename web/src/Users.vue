<script setup lang="ts">
import { computed, ref } from 'vue'
import { Search, Users, SquarePen, Trash2, UserRoundPlus, Copy, Smartphone, ArrowRight } from '@lucide/vue'
import {
  data,
  openDialog,
  byId,
  copy,
  session,
  enabledUser,
  dateText,
  userDeviceCount,
  confirmAction,
  save,
  type User,
} from './ui'
const locationURL = location.origin + '/'
const emit = defineEmits<{ devices: [id: string] }>()
const query = ref(''),
  status = ref('')
const active = computed(() => data.value.users.filter((u) => enabledUser(u)).length)
const subs = (u: User) => u.subs.map((id) => byId(data.value.subs, id)?.name).join('、')
const list = computed(() =>
  data.value.users.filter(
    (u) =>
      (!status.value || status.value === (enabledUser(u) ? 'active' : u.disabled ? 'disabled' : 'expired')) &&
      [u.name, subs(u)].join(' ').toLowerCase().includes(query.value.trim().toLowerCase()),
  ),
)
function remove(u: User) {
  confirmAction(
    '删除用户「' + u.name + '」',
    '删除账号和该用户的全部设备授权记录。之前签发的链接将立即失效。',
    '确认删除',
    () => save('users/delete', { id: u.id }, '用户已删除'),
  )
}
</script>
<template>
  <div class="manage-filter" v-if="data.users.length">
    <span>
      <strong>{{ active }}</strong>
      / {{ data.users.length }} 个有效
    </span>
    <div class="input-wrap">
      <Search />
      <input type="search" aria-label="搜索用户" placeholder="搜索用户名或订阅" v-model="query" />
    </div>
    <select v-model="status" aria-label="用户状态">
      <option value="">全部状态</option>
      <option value="active">有效</option>
      <option value="disabled">已停用</option>
      <option value="expired">已到期</option>
    </select>
  </div>
  <section class="panel user-list" v-if="list.length">
    <div class="user-row" v-for="u in list" :key="u.id">
      <div class="row">
        <span class="avatar">{{ Array.from(u.name)[0].toUpperCase() }}</span>
        <div>
          <strong>{{ u.name }}</strong>
          <small>{{ u.expires ? '到期于 ' : '' }}{{ dateText(u.expires) }}</small>
        </div>
      </div>
      <div>
        <small>分配订阅 · {{ u.subs.length }}</small>
        <span>{{ subs(u) || '未分配' }}</span>
      </div>
      <button class="flat" @click="emit('devices', u.id)">
        <Smartphone />
        {{ userDeviceCount(u.id) }} / {{ u.limit }} 台
        <ArrowRight />
      </button>
      <span :class="['badge', enabledUser(u) ? 'success' : 'neutral']">
        {{ enabledUser(u) ? '有效' : u.disabled ? '已停用' : '已到期' }}
      </span>
      <div class="actions">
        <button class="flat" @click="openDialog('user', '编辑用户', { id: u.id })">
          <SquarePen />
          编辑
        </button>
        <button class="icon red" title="删除用户" :aria-label="'删除用户 ' + u.name" @click="remove(u)">
          <Trash2 />
        </button>
      </div>
    </div>
  </section>
  <section class="empty setup-empty" v-else-if="!data.users.length">
    <Users />
    <h2>创建第一个订阅用户</h2>
    <p>选择用户可以使用的订阅，设置设备数量和有效期。用户登录后自行获取链接。</p>
    <button class="primary" @click="openDialog('user', '新增用户')">
      <UserRoundPlus />
      创建用户
    </button>
  </section>
  <section class="empty" v-else>
    <Search />
    <h2>没有匹配的用户</h2>
    <button class="secondary" @click="status = query = ''">清除筛选</button>
  </section>
  <div class="panel login-link row wrap">
    <div>
      <h2>用户登录网址</h2>
      <small>
        {{
          session.demo
            ? '演示模式自动以管理员身份进入。用户登录在正式部署中可用。'
            : '用户输入分配的用户名和密码即可登录，只有 admin 可以管理面板。'
        }}
      </small>
    </div>
    <button v-if="!session.demo" class="secondary compact push" @click="copy(locationURL, '登录网址已复制')">
      <Copy />
      复制登录网址
    </button>
  </div>
</template>

<script setup lang="ts">
import { ref, computed } from 'vue'
import { Info, Check, Search } from '@lucide/vue'
import { data, dialog, byId, busy, closeDialog, save, dialogError, confirmAction, type User } from './ui'
const ctx = dialog.value!
const original = byId(data.value.users, ctx.id)
const draft = ref<User>(
  structuredClone(original || { id: '', name: '', subs: [], limit: 3, expires: 0, disabled: false }),
)
function localISO(n: number) {
  const d = new Date(n * 1000)
  return new Date(d.getTime() - d.getTimezoneOffset() * 60000).toISOString().slice(0, 16)
}
const expires = ref(original?.expires ? localISO(original.expires) : '')
const password = ref(''),
  query = ref('')
const selected = computed(() =>
  data.value.subs.filter((s) => s.name.toLowerCase().includes(query.value.trim().toLowerCase())),
)
function submit() {
  const expiry = expires.value ? Math.floor(new Date(expires.value).getTime() / 1000) : 0
  if (!Number.isFinite(expiry) || (expiry !== 0 && expiry <= Date.now() / 1000)) {
    dialogError.value = '请选择未来的时间，或清空到期时间'
    return
  }
  const user = { ...draft.value, expires: expiry }
  const commit = () => save('users/save', { user, password: password.value }, '用户已保存')
  if (
    original &&
    (original.subs.some((id) => !user.subs.includes(id)) || (!original.disabled && user.disabled))
  ) {
    confirmAction(
      '确认收回访问权限',
      '停用用户会撤销名下全部链接。移除订阅会撤销对应链接。恢复授权后需要重新签发。',
      '确认保存',
      commit,
    )
    return
  }
  commit()
}
</script>
<template>
  <form @submit.prevent="submit">
    <div class="modal-body stack">
      <div class="notice">
        <Info />
        用户从同一网址登录，只能管理已分配订阅的设备链接。{{ original ? '保存后该用户需重新登录。' : '' }}
      </div>
      <label class="field">
        用户名
        <input
          type="text"
          v-model.trim="draft.name"
          placeholder="如 小林、family-01"
          minlength="2"
          maxlength="32"
          required
          autofocus
          autocomplete="off"
        />
        <small>2–32 位，支持汉字、字母、数字、点、下划线和短横线。</small>
      </label>
      <label class="field">
        {{ original ? '重置密码' : '登录密码' }}
        <input
          type="password"
          v-model="password"
          :placeholder="original ? '留空保持原密码' : '至少 12 个字符'"
          minlength="12"
          :required="!original"
          autocomplete="new-password"
        />
      </label>
      <div class="form-grid">
        <label class="field">
          设备上限
          <input v-model.number="draft.limit" type="number" min="1" max="20" required />
          <small>1–20 台，同时生效的链接数</small>
        </label>
        <label class="field">
          账号到期时间
          <input v-model="expires" type="datetime-local" />
          <small>本地时间，留空长期有效</small>
        </label>
      </div>
      <div class="stack slim">
        <div class="row wrap">
          <strong>分配订阅</strong>
          <small>已选 {{ draft.subs.length }} 份</small>
        </div>
        <div class="input-wrap" v-if="data.subs.length > 6">
          <Search />
          <input v-model="query" placeholder="搜索订阅" aria-label="搜索订阅" type="search" />
        </div>
        <div class="pick-list" v-if="selected.length">
          <label class="check" v-for="s in selected" :key="s.id">
            <input type="checkbox" v-model="draft.subs" :value="s.id" />
            <span>{{ s.name }}</span>
            <small class="push">{{ s.current ? 'v' + s.current : '发布后可见' }}</small>
          </label>
        </div>
        <small v-else>{{ query ? '没有匹配的订阅' : '还没有订阅。创建后可返回这里分配。' }}</small>
      </div>
      <label v-if="original" class="check">
        <input type="checkbox" v-model="draft.disabled" />
        停用账号并撤销全部设备链接
      </label>
    </div>
    <div class="modal-foot">
      <button class="secondary" type="button" @click="closeDialog">取消</button>
      <button class="primary" :disabled="busy">
        <Check />
        保存用户
      </button>
    </div>
  </form>
</template>

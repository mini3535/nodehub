<script setup lang="ts">
import { computed, ref } from 'vue'
import { Check, Info, Search } from '@lucide/vue'
import {
  data,
  dialog,
  closeDialog,
  dialogError,
  save,
  busy,
  byId,
  modes,
  parseTags,
  protocols,
  formats,
  switchSub,
  api,
  refresh,
  session,
  failure,
  notify,
  go,
  draftCount,
  chainReady,
  type Sub,
  type Host,
  type Policy,
} from './ui'
const ctx = dialog.value!,
  kind = ctx.kind,
  id = ctx.id
const item =
  kind === 'group'
    ? byId(data.value.groups, id)
    : kind === 'server'
      ? byId(data.value.servers, id)
      : kind === 'policy'
        ? byId(data.value.policies, id)
        : byId(data.value.subs, id)
const name = ref((item?.name || '') + (ctx.mode === 'copy' ? ' 副本' : '')),
  search = ref(''),
  tags = ref(''),
  batchGroup = ref(data.value.groups[0]?.id || '')
const host = ref<Host>({ ...(byId(data.value.servers, id) || { id: '', name: '', host: '', note: '' }) })
const policy = ref<Policy>({
  ...(byId(data.value.policies, id) || { id: '', name: '', mode: 'select', rules: [], default: '节点选择' }),
})
const rules = ref(policy.value.rules.join('\n'))
const sub = ref<Sub>(
  structuredClone(
    byId(data.value.subs, id) || {
      id: '',
      name: '',
      scope: ctx.ids.length ? 'nodes' : 'all',
      groups: [],
      nodes: [...ctx.ids],
      format: 'full',
      excluded: [],
      policyId: 'select',
      current: 0,
      last: 0,
    },
  ),
)
if (ctx.mode === 'chains') {
  sub.value.scope = 'chains'
  if (ctx.chainPreset) Object.assign(sub.value, ctx.chainPreset)
  sub.value.chains = ctx.ids.slice()
  sub.value.nodes = []
  name.value = (byId(data.value.chains, ctx.ids[0])?.name || '链路') + ' · 订阅'
}
sub.value.chains ??= []
if (!sub.value.policyId) sub.value.policyId = 'select'
const ids = ref<string[]>(
  kind === 'group' && id
    ? data.value.nodes.filter((n) => n.groups.includes(id)).map((n) => n.id)
    : [...sub.value.nodes],
)
const list = computed(() =>
  data.value.nodes.filter((n) =>
    (n.name + ' ' + n.server + ' ' + n.type).toLowerCase().includes(search.value.toLowerCase()),
  ),
)
const count = computed(() => draftCount({ ...sub.value, nodes: ids.value }))
const currentPassword = ref(''),
  password = ref(''),
  confirmation = ref('')
function selectList() {
  const selected = new Set(ids.value)
  if (list.value.every((n) => selected.has(n.id))) list.value.forEach((n) => selected.delete(n.id))
  else list.value.forEach((n) => selected.add(n.id))
  ids.value = Array.from(selected)
}
async function submit() {
  dialogError.value = ''
  switch (kind) {
    case 'server':
      return save('servers/save', { server: { ...host.value, name: name.value } }, '服务器已保存')
    case 'group':
      return save('groups/save', { group: { id, name: name.value }, ids: ids.value }, '分组已保存')
    case 'policy':
      return save(
        'policies/save',
        {
          policy: {
            ...policy.value,
            id: ctx.mode === 'copy' ? '' : id,
            name: name.value,
            rules: rules.value
              .split('\n')
              .map((r) => r.trim())
              .filter(Boolean),
          },
        },
        '分流策略已保存',
      )
    case 'subscription':
      return save(
        'subs/save',
        { sub: { ...sub.value, id, name: name.value, nodes: ids.value } },
        '订阅草稿已保存',
        (res) => {
          switchSub(res.id!)
          go('subscriptions')
        },
      )
    case 'batch':
      return save(
        'nodes/batch',
        { ids: ctx.ids, id: batchGroup.value, tags: parseTags(tags.value), mode: ctx.mode },
        ctx.mode === 'tags' ? '已添加标签' : '已加入分组',
      )
    case 'password':
      if (password.value !== confirmation.value) {
        dialogError.value = '两次输入的新密码不一致'
        return
      }
      busy.value = true
      try {
        await api('password', { current: currentPassword.value, password: password.value })
        closeDialog()
        if (session.value.role !== 'member') await refresh()
        notify('登录密码已更新')
      } catch (e) {
        failure(e)
      } finally {
        busy.value = false
      }
  }
}
</script>
<template>
  <form @submit.prevent="submit">
    <div class="modal-body stack">
      <template v-if="kind === 'password'">
        <label class="field">
          当前密码
          <input
            autofocus
            type="password"
            v-model="currentPassword"
            required
            autocomplete="current-password"
          />
        </label>
        <label class="field">
          新密码
          <input
            type="password"
            v-model="password"
            placeholder="至少 12 个字符"
            minlength="12"
            required
            autocomplete="new-password"
          />
        </label>
        <label class="field">
          再次输入
          <input type="password" v-model="confirmation" required autocomplete="new-password" />
        </label>
      </template>
      <template v-else-if="kind === 'batch'">
        <div class="notice">
          <Info />
          选中 {{ ctx.ids.length }} 个节点，将保留已有标签和分组。
        </div>
        <label v-if="ctx.mode === 'tags'" class="field">
          标签
          <input v-model="tags" required autofocus placeholder="多个标签用空格分隔" />
        </label>
        <label v-else-if="data.groups.length" class="field">
          目标节点组
          <select v-model="batchGroup">
            <option v-for="g in data.groups" :value="g.id" :key="g.id">{{ g.name }}</option>
          </select>
        </label>
        <p v-else class="muted">请先到「节点组」创建分组。</p>
      </template>
      <template v-else>
        <label class="field">
          {{
            kind === 'subscription'
              ? '订阅名称'
              : kind === 'group'
                ? '节点组名称'
                : kind === 'policy'
                  ? '策略名称'
                  : '服务器名称'
          }}
          <input
            v-model.trim="name"
            required
            autofocus
            :maxlength="kind === 'group' ? 40 : kind === 'policy' ? 50 : 60"
            :placeholder="
              kind === 'subscription'
                ? '例如 电脑日常订阅'
                : kind === 'group'
                  ? '例如 家庭网络'
                  : kind === 'policy'
                    ? '例如 日常分流'
                    : '例如 个人云主机'
            "
          />
        </label>
        <template v-if="kind === 'server'">
          <label class="field">
            主机地址
            <input v-model.trim="host.host" required placeholder="IP 或域名，不含端口" />
          </label>
          <label class="field">
            备注
            <textarea
              v-model.trim="host.note"
              maxlength="300"
              placeholder="可选，请勿在这里存放密码或密钥"
            ></textarea>
          </label>
        </template>
        <template v-if="kind === 'policy'">
          <div class="form-grid">
            <label class="field">
              选择方式
              <select v-model="policy.mode">
                <option v-for="(title, k) in modes" :key="k" :value="k">{{ title }}</option>
              </select>
            </label>
            <label class="field">
              默认动作
              <select v-model="policy.default">
                <option>节点选择</option>
                <option>DIRECT</option>
                <option>REJECT</option>
              </select>
            </label>
          </div>
          <div v-if="policy.mode !== 'select'" class="notice">
            <Info />
            启用此策略后，Mihomo 客户端按需每 300 秒检查一次可用性，目标为 www.gstatic.com/generate_204。
          </div>
          <label class="field">
            分流规则
            <textarea
              class="code"
              rows="6"
              v-model="rules"
              placeholder="DOMAIN-SUFFIX,example.org,DIRECT"
              spellcheck="false"
            ></textarea>
            <small>
              每行一条，按从上至下的顺序匹配。可用类型包括
              DOMAIN、DOMAIN-SUFFIX、DOMAIN-KEYWORD、IP-CIDR、IP-CIDR6。末尾自动添加 MATCH 规则。
            </small>
          </label>
        </template>
        <template v-if="kind === 'subscription'">
          <div class="field">
            配置格式
            <div class="format-options">
              <label
                v-for="(item, key) in sub.scope === 'chains'
                  ? { full: formats.full, singbox: formats.singbox }
                  : formats"
                :key="key"
                :class="{ picked: sub.format === key }"
              >
                <input type="radio" :value="key" v-model="sub.format" />
                <div>
                  {{ item.name }}
                  <small>{{ item.detail }}</small>
                </div>
              </label>
            </div>
          </div>
          <div class="form-grid">
            <label class="field">
              节点范围
              <select
                v-model="sub.scope"
                @change="sub.scope === 'chains' && sub.format !== 'singbox' && (sub.format = 'full')"
              >
                <option value="all">全部已启用节点</option>
                <option value="groups">指定节点组</option>
                <option value="nodes">指定节点</option>
                <option value="chains">链式代理</option>
              </select>
            </label>
            <label class="field" v-if="sub.format === 'full'">
              分流策略
              <select v-model="sub.policyId">
                <option v-for="p in data.policies" :key="p.id" :value="p.id">{{ p.name }}</option>
              </select>
            </label>
          </div>
          <div class="field" v-if="sub.scope === 'groups'">
            选择节点组
            <div class="choices">
              <label class="check" v-for="g in data.groups" :key="g.id">
                <input type="checkbox" v-model="sub.groups" :value="g.id" />
                {{ g.name }}
              </label>
              <small v-if="!data.groups.length">请先在节点管理中创建分组。</small>
            </div>
          </div>
          <div class="field" v-if="sub.scope === 'chains'">
            选择链路
            <div class="pick-list" v-if="data.chains.length">
              <label v-for="c in data.chains" :key="c.id" class="check">
                <input
                  type="checkbox"
                  v-model="sub.chains"
                  :value="c.id"
                  :disabled="!chainReady(c) && !sub.chains?.includes(c.id)"
                />
                {{ c.name }}
                <small class="push">{{ chainReady(c) ? c.nodes.length + ' 跳' : '不可用' }}</small>
              </label>
            </div>
            <small v-else>请先到「链式代理」创建一条链路。</small>
            <small>按勾选顺序显示各条链路的出口，配置含所有中间节点的凭据。</small>
          </div>
          <div class="field" v-if="sub.scope !== 'chains' && sub.excluded.length">
            已手动移出的节点
            <div class="choices">
              <button
                v-for="ex in sub.excluded"
                type="button"
                :key="ex"
                class="flat"
                @click="sub.excluded = sub.excluded.filter((x) => x !== ex)"
              >
                {{ byId(data.nodes, ex)?.name }} · 恢复
              </button>
            </div>
          </div>
        </template>
        <div v-if="kind === 'group' || (kind === 'subscription' && sub.scope === 'nodes')" class="stack slim">
          <div class="row">
            <strong>选择节点 · {{ ids.length }}</strong>
            <button type="button" class="flat push" @click="selectList">全选 / 取消当前结果</button>
          </div>
          <div class="input-wrap">
            <Search />
            <input type="search" v-model="search" placeholder="搜索名称、协议或地址" />
          </div>
          <div class="pick-list">
            <label v-for="n in list" :key="n.id" class="check">
              <input type="checkbox" v-model="ids" :value="n.id" />
              {{ n.name }}
              <small v-if="n.disabled">已停用</small>
              <span :class="['protocol', 'push', n.type]">{{ protocols[n.type] }}</span>
            </label>
            <p class="padded muted" v-if="!list.length">没有匹配的节点</p>
          </div>
        </div>
        <div v-if="kind === 'subscription'" class="notice">
          <Info />
          草稿包含 {{ count }}
          {{
            sub.scope === 'chains' ? '条可用链路' : '个已启用节点'
          }}。保存后需要预览并发布，设备才会收到变更。
        </div>
      </template>
    </div>
    <div class="modal-foot">
      <button type="button" class="secondary" @click="closeDialog">取消</button>
      <button class="primary" :disabled="busy || (kind === 'batch' && ctx.mode === 'group' && !batchGroup)">
        <Check />
        {{ kind === 'subscription' ? '保存草稿' : kind === 'password' ? '更新密码' : '保存' }}
      </button>
    </div>
  </form>
</template>

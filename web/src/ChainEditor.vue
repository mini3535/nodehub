<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ArrowUp, ArrowDown, X, Plus, Check, Info, Search, Download, Rss, ArrowDownUp } from '@lucide/vue'
import {
  dialog,
  closeDialog,
  dialogError,
  data,
  byId,
  protocols,
  save,
  busy,
  readPreview,
  newChainSub,
  go,
  type Chain,
} from './ui'
import ConfigCode from './ConfigCode.vue'
const ctx = dialog.value!
const existing = byId(data.value.chains, ctx.id)
const draft = ref<Chain>(
  structuredClone(existing || { id: '', name: '', nodes: [...ctx.ids], disabled: false }),
)
const query = ref(''),
  format = ref<'full' | 'singbox'>('full'),
  policyId = ref('select'),
  loading = ref(false)
const result = ref<{ data: string; warnings: string[] }>()
const node = (id: string) => byId(data.value.nodes, id)
const hops = computed(() => draft.value.nodes)
const options = computed(() =>
  data.value.nodes.filter(
    (n) =>
      !hops.value.includes(n.id) &&
      !n.disabled &&
      [n.name, n.type, n.server, ...n.tags]
        .join(' ')
        .toLowerCase()
        .includes(query.value.toLowerCase().trim()),
  ),
)
function addHop(id: string) {
  hops.value.push(id)
  query.value = ''
}
function move(i: number, step: number) {
  const order = hops.value
  const [v] = order.splice(i, 1)
  order.splice(i + step, 0, v)
}
function submit() {
  save('chains/save', { chain: draft.value }, '链路已保存', () => go('chains'))
}
let serial = 0
async function render(download = false) {
  const n = ++serial
  if (!download) result.value = undefined
  dialogError.value = ''
  loading.value = true
  try {
    const output = await readPreview<{ data: string; warnings: string[] }>(
      download ? 'chains/export' : 'chains/preview',
      { id: ctx.id, sub: { format: format.value, policyId: policyId.value } },
    )
    if (n !== serial || dialog.value !== ctx) return
    if (!download) {
      result.value = output
      return
    }
    const json = format.value === 'singbox'
    const url = URL.createObjectURL(
      new Blob([output.data], { type: json ? 'application/json' : 'application/yaml' }),
    )
    const a = document.createElement('a')
    a.href = url
    a.download = 'nodehub-chain.' + (json ? 'json' : 'yaml')
    a.click()
    window.setTimeout(() => URL.revokeObjectURL(url), 5000)
  } catch (e) {
    if (n === serial && dialog.value === ctx) dialogError.value = (e as Error).message
  } finally {
    if (n === serial) loading.value = false
  }
}
if (ctx.kind === 'chainPreview') watch([format, policyId], () => render(), { immediate: true })
</script>
<template>
  <template v-if="ctx.kind === 'chainPreview'">
    <div class="modal-body stack">
      <div class="row wrap">
        <strong>{{ draft.name }}</strong>
        <small>{{ hops.map((id) => node(id)?.name).join(' → ') }}</small>
      </div>
      <div class="form-grid">
        <label class="field">
          配置格式
          <select v-model="format">
            <option value="full">Mihomo 完整配置</option>
            <option value="singbox">sing-box</option>
          </select>
        </label>
        <label class="field" v-if="format === 'full'">
          分流策略
          <select v-model="policyId">
            <option v-for="p in data.policies" :value="p.id" :key="p.id">{{ p.name }}</option>
          </select>
        </label>
      </div>
      <div v-if="loading" class="muted">正在生成配置…</div>
      <template v-if="result">
        <small>预览已隐藏凭据。下载的文件包含完整配置。</small>
        <ConfigCode :text="result.data" />
        <small v-for="w in result.warnings" :key="w">{{ w }}</small>
      </template>
    </div>
    <div class="modal-foot wrap">
      <button class="secondary" @click="newChainSub(ctx.id, format, policyId)">
        <Rss />
        新建订阅
      </button>
      <button class="primary" :disabled="!result || loading" @click="render(true)">
        <Download />
        下载配置
      </button>
    </div>
  </template>
  <form v-else @submit.prevent="submit">
    <div class="modal-body stack">
      <label class="field">
        链路名称
        <input v-model.trim="draft.name" placeholder="例如 家庭设备专线" required maxlength="50" autofocus />
      </label>
      <div class="stack slim">
        <div class="row wrap">
          <strong>连接顺序 · {{ hops.length }} / 6</strong>
          <button type="button" class="flat push" :disabled="hops.length < 2" @click="hops.reverse()">
            <ArrowDownUp />
            反转顺序
          </button>
        </div>
        <div class="hop-order" v-if="hops.length">
          <div class="hop-row" v-for="(id, i) in hops" :key="id">
            <span>{{ i + 1 }}</span>
            <div>
              <b>{{ node(id)?.name }}</b>
              <small>
                {{ i === 0 ? '入口' : i === hops.length - 1 ? '出口' : '中转' }} ·
                {{ node(id) ? protocols[node(id)!.type] : '节点缺失' }}
                {{ node(id)?.disabled ? '· 已停用' : '' }}
              </small>
            </div>
            <button
              type="button"
              class="icon"
              :aria-label="'上移第 ' + (i + 1) + ' 跳'"
              :disabled="!i"
              @click="move(i, -1)"
            >
              <ArrowUp />
            </button>
            <button
              type="button"
              class="icon"
              :aria-label="'下移第 ' + (i + 1) + ' 跳'"
              :disabled="i === hops.length - 1"
              @click="move(i, 1)"
            >
              <ArrowDown />
            </button>
            <button
              type="button"
              class="icon red"
              :aria-label="'移除第 ' + (i + 1) + ' 跳'"
              @click="hops.splice(i, 1)"
            >
              <X />
            </button>
          </div>
        </div>
        <div v-else class="notice">
          <Info />
          依次选择 2–6 个不同节点，第一跳为入口，最后一跳为出口。
        </div>
      </div>
      <div class="stack slim" v-if="hops.length < 6">
        <div class="input-wrap">
          <Search />
          <input
            type="search"
            v-model="query"
            aria-label="搜索可用节点"
            placeholder="搜索名称、地址、标签或协议"
            @keydown.enter.prevent
          />
        </div>
        <div class="pick-list route-options">
          <button type="button" v-for="n in options" :key="n.id" @click="addHop(n.id)">
            <Plus />
            <span>{{ n.name }}</span>
            <small :class="['protocol', 'push', n.type]">{{ protocols[n.type] }}</small>
          </button>
          <small class="padded" v-if="!options.length">暂无其他匹配的已启用节点</small>
        </div>
      </div>
      <label class="check" v-if="existing">
        <input type="checkbox" v-model="draft.disabled" />
        停用此链路。已发布的配置会保留，停用期间无法重新发布。
      </label>
    </div>
    <div class="modal-foot">
      <button type="button" class="secondary" @click="closeDialog">取消</button>
      <button class="primary" :disabled="busy || hops.length < 2 || hops.length > 6">
        <Check />
        保存链路
      </button>
    </div>
  </form>
</template>

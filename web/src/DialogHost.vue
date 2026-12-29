<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { X, Check, TriangleAlert, Search, ChevronRight, Layers, ShieldCheck } from '@lucide/vue'
import {
  api,
  dialog,
  dialogError,
  toast,
  busy,
  data,
  closeDialog,
  titles,
  go,
  editNode,
  openDialog,
  protocols,
  endpoint,
  draftCount,
  type Page,
} from './ui'
import NodeForm from './NodeForm.vue'
import ImportDialog from './ImportDialog.vue'
import Editor from './Editor.vue'
import ChainEditor from './ChainEditor.vue'
import UserEditor from './UserEditor.vue'
import ProbeDialog from './ProbeDialog.vue'
import Publishing from './Publishing.vue'
const box = ref<HTMLDialogElement>(),
  ctx = dialog.value!,
  kind = ctx.kind,
  query = ref('')
const hits = computed(() =>
  data.value.nodes
    .filter((n) =>
      (n.name + ' ' + n.server + ' ' + n.type + ' ' + n.tags.join(' '))
        .toLowerCase()
        .includes(query.value.toLowerCase()),
    )
    .slice(0, 12),
)
const routes = computed(() => (Object.keys(titles) as Page[]).filter((k) => titles[k].includes(query.value)))
const subs = computed(() =>
  data.value.subs.filter((s) => s.name.toLowerCase().includes(query.value.toLowerCase())).slice(0, 8),
)
const inspection = ref<{ invalid: Record<string, string>; duplicates: string[] } | null>(null)
onMounted(async () => {
  if (kind === 'health') {
    try {
      inspection.value = await api('diagnostics')
    } catch (e) {
      if (dialog.value === ctx) dialogError.value = (e as Error).message
    }
  }
})
const result = computed(() => {
  const ns = data.value.nodes
  const disabled = ns.filter((n) => n.disabled),
    unsafe = ns.filter((n) => n.options?.['skip-cert-verify']),
    empty = data.value.subs.filter(
      (s) => draftCount(s) === 0 || (s.scope === 'chains' && draftCount(s) !== s.chains?.length),
    )
  const keyCounts = new Map<string, number>()
  for (const n of ns) {
    const k = n.type + ' ' + endpoint(n)
    keyCounts.set(k, 1 + (keyCounts.get(k) || 0))
  }
  const same = ns.filter((n) => keyCounts.get(n.type + ' ' + endpoint(n))! > 1)
  return [
    { text: '字段或引用需要修正', list: ns.filter((n) => inspection.value?.invalid[n.id]), kind: 'invalid' },
    { text: '完全重复', list: ns.filter((n) => inspection.value?.duplicates.includes(n.id)), kind: 'node' },
    { text: '已停用节点', list: disabled, kind: 'node' },
    { text: '跳过证书验证', list: unsafe, kind: 'node' },
    { text: '同协议同地址，身份或参数不同', list: same, kind: 'node' },
    { text: '无可用节点的订阅', list: empty, kind: 'sub' },
  ]
})
function close() {
  if (!busy.value) closeDialog()
}
function clickBackground(e: MouseEvent) {
  if (e.target !== box.value || !box.value) return
  const r = box.value.getBoundingClientRect()
  if (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom) {
    if (
      ![
        'node',
        'policy',
        'subscription',
        'group',
        'server',
        'import',
        'link',
        'user',
        'chain',
        'probe',
        'probeConfig',
      ].includes(kind)
    )
      close()
  }
}
onMounted(() => {
  box.value?.showModal()
  document.body.classList.add('locked')
})
onUnmounted(() => {
  document.body.classList.remove('locked')
})
</script>
<template>
  <dialog
    ref="box"
    aria-labelledby="dialog-title"
    class="modal main-dialog"
    :class="{
      wide: [
        'node',
        'import',
        'subscription',
        'preview',
        'policy',
        'chain',
        'chainPreview',
        'trend',
        'probeConfig',
      ].includes(kind),
    }"
    @click="clickBackground"
    @cancel.prevent="close"
  >
    <div class="modal-head">
      <h2 id="dialog-title">{{ ctx.title }}</h2>
      <button class="icon" aria-label="关闭" :disabled="busy" @click="close"><X /></button>
    </div>
    <div v-if="dialogError" class="error modal-error" role="alert">
      <TriangleAlert />
      {{ dialogError }}
    </div>
    <NodeForm v-if="kind === 'node' || kind === 'assign'" :id="ctx.id" :assign="kind === 'assign'" />
    <ImportDialog v-else-if="kind === 'import'" />
    <ChainEditor v-else-if="kind === 'chain' || kind === 'chainPreview'" />
    <UserEditor v-else-if="kind === 'user'" />
    <ProbeDialog v-else-if="['probe', 'probeConfig', 'trend'].includes(kind)" />
    <Editor v-else-if="['server', 'policy', 'group', 'subscription', 'batch', 'password'].includes(kind)" />
    <Publishing
      v-else-if="['preview', 'history', 'device', 'share', 'link', 'renew', 'provider'].includes(kind)"
    />
    <template v-else-if="kind === 'search'">
      <div class="modal-body stack slim">
        <div class="input-wrap">
          <Search />
          <input
            v-model.trim="query"
            type="search"
            autofocus
            placeholder="搜索页面、订阅、名称、标签或地址"
          />
        </div>
        <div class="search-results">
          <button v-for="r in routes" :key="r" @click="go(r)">
            {{ titles[r] }}
            <ChevronRight class="push" />
          </button>
          <button v-for="s in subs" :key="s.id" @click="openDialog('subscription', '编辑订阅', { id: s.id })">
            <span>订阅 · {{ s.name }}</span>
            <ChevronRight class="push" />
          </button>
          <button v-for="n in hits" :key="n.id" @click="editNode(n.id)">
            <Layers />
            {{ n.name }}
            <span class="protocol push" :class="n.type">{{ protocols[n.type] }}</span>
          </button>
          <p class="padded muted" v-if="!hits.length && !routes.length && !subs.length">没有匹配的结果</p>
        </div>
      </div>
    </template>
    <template v-else-if="kind === 'health'">
      <div class="modal-body stack">
        <div class="notice">
          <ShieldCheck />
          仅检查本地配置。不会发起网络探测，结果不代表实际延迟或在线状态。
        </div>
        <div class="row">
          <h3>共 {{ data.nodes.length }} 个节点</h3>
          <span
            v-if="inspection"
            class="badge push"
            :class="
              inspection.duplicates.length || Object.keys(inspection.invalid).length ? 'neutral' : 'success'
            "
          >
            {{
              inspection.duplicates.length || Object.keys(inspection.invalid).length
                ? '需检查配置'
                : '字段和查重检查通过'
            }}
          </span>
          <small v-else class="push">正在检查…</small>
        </div>
        <small>导入和保存时会拦截缺少必填字段、完全重复和名称冲突的记录。</small>
        <div v-for="r in inspection ? result : []" :key="r.text" class="diagnostic">
          <strong>{{ r.text }}</strong>
          <span class="badge neutral">{{ r.list.length }}</span>
          <div class="choices" v-if="r.list.length">
            <button
              class="flat"
              v-for="v in r.list"
              :key="v.id"
              @click="
                r.kind === 'sub' ? openDialog('subscription', '编辑订阅', { id: v.id }) : editNode(v.id)
              "
            >
              {{ v.name }}
              <span v-if="r.kind === 'invalid'">· {{ inspection?.invalid[v.id] }}</span>
              <ChevronRight />
            </button>
          </div>
        </div>
      </div>
      <div class="modal-foot"><button class="primary" @click="close">完成</button></div>
    </template>
    <template v-else-if="kind === 'help'">
      <div class="modal-body stack prose">
        <template v-if="ctx.mode === 'restore'">
          <h3>在新的数据目录中恢复</h3>
          <p>
            将下载的加密备份和单独保管的原始主密钥放到安全位置。停止待恢复的实例，保留旧数据作为回退副本。
          </p>
          <pre>nodehub -restore backup.db -key-file /secure/master.key -data ./restored</pre>
          <p>
            恢复命令默认撤销全部设备链接。核对备份时间和授权后，再从新目录启动服务并重新签发链接。详情见仓库的备份恢复文档。
          </p>
        </template>
        <template v-else>
          <h3>直接转换</h3>
          <p>
            在「订阅转换」粘贴自建节点链接，选择客户端并预览。「配置文件」可下载或复制，不写入节点库。选择「订阅链接」并生成链接后，会保存并发布这批节点。
          </p>
          <h3>1　添加节点</h3>
          <p>通过表单、分享链接或 YAML 添加配置。分组可以复用，标签用来筛选。</p>
          <h3>2　预览并发布</h3>
          <p>新设备选择完整配置。使用已有本地规则时，可选择仅节点 Provider。草稿在确认发布前不会影响设备。</p>
          <h3>3　分配设备</h3>
          <p>
            每台设备使用独立链接。在 Clash Verge Rev 或 OpenClash
            中添加订阅并刷新。链接仅显示一次，也可以在用户与访问中撤销或重发。
          </p>
          <h3>数据保护</h3>
          <p>
            正式部署建议通过 HTTPS 使用，备份时请单独保管主密钥。演示环境重启后重置，示例地址均不可用于联网。
          </p>
        </template>
      </div>
      <div class="modal-foot"><button class="primary" @click="close">知道了</button></div>
    </template>
    <div v-if="toast.text" class="toast" :class="{ failed: toast.bad }" role="status">
      <TriangleAlert v-if="toast.bad" />
      <Check v-else />
      {{ toast.text }}
    </div>
  </dialog>
</template>

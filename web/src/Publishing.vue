<script setup lang="ts">
import ConfigCode from './ConfigCode.vue'
import { computed, onMounted, ref } from 'vue'
import { renderSVG } from 'uqr'
import {
  QrCode,
  ArrowUpRight,
  Info,
  Send,
  Link2,
  Copy,
  Undo2,
  ShieldCheck,
  ArrowRight,
  AlertTriangle,
} from '@lucide/vue'
import {
  data,
  byId,
  dialog,
  openDialog,
  closeDialog,
  readPreview,
  editSub,
  confirmAction,
  save,
  failure,
  busy,
  go,
  copy,
  dateText,
  releases,
  liveFormat,
  isValid,
  enabledUser,
  userDeviceCount,
  dialogError,
  session,
  formats,
  type Preview,
} from './ui'
const ctx = dialog.value!,
  kind = ctx.kind,
  id = ctx.id
const userId = ref(ctx.ownerId || '')
const device = byId(data.value.devices, id),
  published = computed(() =>
    data.value.subs.filter(
      (s) => s.current > 0 && (!ctx.ownerId || byId(data.value.users, ctx.ownerId)?.subs.includes(s.id)),
    ),
  ),
  subId = ref(
    (kind === 'renew' ? device?.subId : byId(published.value, id)?.id) || published.value[0]?.id || '',
  )
const sub = computed(() => byId(data.value.subs, subId.value)),
  entry = byId(data.value.nodes, id),
  label = ref(kind === 'renew' ? device?.name || '' : ''),
  expires = ref(''),
  ttl = ref(kind === 'renew' && device?.expires ? 'custom' : 'never'),
  loading = ref(false),
  items = ref<Preview[]>([])
function localDate(time: number) {
  const d = new Date(time * 1000)
  return new Date(d.getTime() - d.getTimezoneOffset() * 60000).toISOString().slice(0, 16)
}
if (kind === 'renew' && device?.expires && device.expires > Date.now() / 1000)
  expires.value = localDate(device.expires)
const linkFormat = computed(() => ctx.mode || liveFormat(byId(data.value.subs, device?.subId || id)))
const showQR = ref(false)
const qr = computed(() => {
  if (!showQR.value || kind !== 'link') return ''
  try {
    const svg = renderSVG(ctx.text, { ecc: 'M', border: 4, pixelSize: 4 })
    return 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg)
  } catch {
    return ''
  }
})
const example = `proxy-providers:
  nodehub:
    type: http
    proxy: DIRECT
    url: "<替换成刚签发的设备链接>"
    path: ./providers/nodehub.yaml
    interval: 43200
proxy-groups:
  - name: NodeHub
    type: select
    use: [nodehub]`
async function inspect() {
  loading.value = true
  try {
    items.value = await readPreview<Preview[]>('subs/preview', { ids: ctx.ids })
  } catch (e) {
    failure(e)
  } finally {
    loading.value = false
  }
}
onMounted(() => {
  if (kind === 'preview') inspect()
})
function publish() {
  save('subs/publish', { ids: ctx.ids }, '订阅已发布', () => {
    if (ctx.ids.length === 1 && !data.value.devices.some((d) => d.subId === ctx.ids[0] && isValid(d)))
      openDialog('device', '签发设备链接', { id: ctx.ids[0] })
  })
}
function activate(version: number) {
  confirmAction(
    '切换到 v' + version,
    '设备下一次刷新将获取此版本。草稿保持不变，已撤销的授权不会恢复。',
    '切换版本',
    () => save('subs/rollback', { id, version }, '已切换线上版本'),
    false,
  )
}
function issue() {
  const expiry =
    ttl.value === 'never'
      ? 0
      : ttl.value === 'custom'
        ? Math.floor(new Date(expires.value).getTime() / 1000)
        : Math.floor(Date.now() / 1000) + Number(ttl.value) * 86400
  if (!Number.isFinite(expiry) || (expiry !== 0 && expiry <= Date.now() / 1000)) {
    dialogError.value = '请选择将来的到期时间'
    return
  }
  const op = kind === 'renew' ? 'devices/renew' : kind === 'share' ? 'nodes/share' : 'devices/issue'
  save(op, {
    userId: kind === 'device' ? userId.value : '',
    id: kind === 'device' ? subId.value : id,
    name: label.value,
    expires: expiry,
  })
}
</script>
<template>
  <template v-if="kind === 'preview'">
    <div class="modal-body stack">
      <p v-if="loading" class="muted">正在检查节点与规则…</p>
      <template v-else-if="items.length">
        <div class="notice">
          <ShieldCheck />
          预览已隐藏凭据。发布成功后，已有链接继续有效，设备下次刷新时获取新版本。
        </div>
        <div class="publish-item stack slim" v-for="p in items" :key="p.id">
          <div class="row wrap">
            <h3>{{ p.name }}</h3>
            <small>{{ formats[p.format].name }}</small>
            <small>{{ p.count }} {{ byId(data.subs, p.id)?.scope === 'chains' ? '条链路' : '个节点' }}</small>
            <span class="badge push">{{ p.diff.dirty ? '有变更' : '与线上相同' }}</span>
          </div>
          <div class="row wrap">
            <span class="badge success">新增 {{ p.diff.added.length }}</span>
            <span class="badge neutral">变更 {{ p.diff.changed.length }}</span>
            <span class="badge">移除 {{ p.diff.removed.length }}</span>
          </div>
          <div v-if="p.diff.formatChanged" class="notice warn">
            <AlertTriangle />
            输出格式已变更。请检查现有设备是否兼容。
          </div>
          <details
            v-for="[title, list] in (
              [
                ['新增', p.diff.added],
                ['变更', p.diff.changed],
                ['移除', p.diff.removed],
              ] as [string, string[]][]
            ).filter((x) => x[1].length)"
            :key="title"
          >
            <summary>{{ title }}明细</summary>
            <small>{{ list.join('、') }}</small>
          </details>
          <small>影响的设备 · {{ p.devices.join('、') || '暂无有效授权' }}</small>
          <div v-for="w in p.warnings" :key="w" class="notice warn">
            <AlertTriangle />
            {{ w }}
          </div>
          <details v-if="p.yaml">
            <summary>
              查看脱敏{{ p.format === 'base64' ? '链接（编码前）' : ' ' + formats[p.format].extension }}
            </summary>
            <ConfigCode :text="p.yaml" />
          </details>
        </div>
      </template>
      <p v-else class="muted">本次未发布任何变更。可以返回调整节点范围，之前的版本仍然可用。</p>
    </div>
    <div class="modal-foot">
      <button class="secondary" @click="closeDialog">返回</button>
      <button class="primary" :disabled="loading || busy || !items.length" @click="publish">
        <Send />
        确认发布{{ items.length > 1 ? ' ' + items.length + ' 份' : '' }}
      </button>
    </div>
  </template>
  <template v-else-if="kind === 'history'">
    <div class="modal-body stack">
      <div class="notice">
        <Info />
        {{ byId(data.subs, id)?.name }} · 保留最近 10 个发布版本。切换线上版本不会覆盖当前草稿。
      </div>
      <div class="history-row" v-for="r in releases(id)" :key="r.version">
        <b>v{{ r.version }}</b>
        <div>
          <strong>{{ formats[r.format].name }} · {{ r.count }} {{ r.chains ? '条链路' : '个节点' }}</strong>
          <small>{{ dateText(r.time) }}</small>
        </div>
        <span v-if="r.version === byId(data.subs, id)?.current" class="badge success push">当前版本</span>
        <button v-else class="flat push" @click="activate(r.version)">
          <Undo2 />
          切换至此版
        </button>
      </div>
      <p class="muted" v-if="!releases(id).length">还没有发布记录。</p>
    </div>
    <div class="modal-foot"><button class="secondary" @click="closeDialog">关闭</button></div>
  </template>
  <template v-else-if="kind === 'link'">
    <div class="modal-body stack">
      <div class="notice warn">
        <Info />
        链接仅显示这一次。请立即复制并妥善保存，任何持有链接的人均可获取节点凭据。
      </div>
      <label class="field">
        专属订阅链接
        <textarea
          class="code"
          readonly
          rows="3"
          @focus="($event.target as HTMLTextAreaElement).select()"
          :value="ctx.text"
        ></textarea>
      </label>
      <div class="link-tools">
        <button class="flat on" :aria-expanded="showQR" @click="showQR = !showQR">
          <QrCode />
          {{ showQR ? '收起二维码' : '显示二维码' }}
        </button>
        <a
          v-if="linkFormat === 'full'"
          :href="'clash-verge://install-config?url=' + encodeURIComponent(ctx.text)"
          rel="noreferrer noopener"
          referrerpolicy="no-referrer"
        >
          导入 Clash Verge Rev
          <ArrowUpRight />
        </a>
      </div>
      <div v-if="showQR" class="link-qr">
        <template v-if="qr">
          <img :src="qr" alt="订阅链接二维码" />
          <small>用客户端扫码导入。请勿公开二维码或截图。</small>
        </template>
        <small v-else role="alert">二维码生成失败，请直接复制订阅链接。</small>
      </div>
      <small v-if="session.demo">此链接仅用于本机演示，进程退出后失效。示例节点不能用于联网。</small>
      <small v-else-if="!data.publicUrl">当前链接使用面板地址。跨设备访问时，请先确认该地址可达。</small>
      <p v-if="linkFormat === 'full'" class="muted">
        在 Clash Verge Rev 的「订阅」或 OpenClash 的「配置订阅」中添加此链接，更新后选用。
      </p>
      <p v-else-if="linkFormat === 'singbox'" class="muted">
        用支持 sing-box JSON 的客户端添加远程配置。混合代理监听本机 2080 端口。
      </p>
      <p v-else-if="linkFormat === 'base64'" class="muted">
        将此链接添加为 Base64 订阅。请确认客户端支持本次选用的节点协议。
      </p>
      <p v-else-if="linkFormat === 'links'" class="muted">
        此链接返回纯文本，每行一个节点。可在兼容的客户端中批量导入。
      </p>
      <details v-if="linkFormat === 'provider'">
        <summary>如何保留已有规则</summary>
        <pre>{{ example }}</pre>
      </details>
    </div>
    <div class="modal-foot">
      <button class="secondary" @click="closeDialog">完成</button>
      <button class="primary" @click="copy(ctx.text, '设备链接已复制')">
        <Copy />
        复制链接
      </button>
    </div>
  </template>
  <template v-else-if="kind === 'provider'">
    <div class="modal-body stack">
      <p>
        仅节点订阅由现有的 Mihomo
        配置引用。示例假设订阅地址可以直连。把下方的集合定义合入已有配置，再让需要它的策略组通过 use
        引用。保留原来的规则和其他集合。
      </p>
      <pre>{{ example }}</pre>
      <small>这里是示例片段。请替换占位链接，并检查现有配置是否有同名策略或集合。</small>
    </div>
    <div class="modal-foot">
      <button class="secondary" @click="closeDialog">关闭</button>
      <button class="primary" @click="copy(example)">复制示例</button>
    </div>
  </template>
  <template v-else-if="kind === 'device' && !published.length">
    <div class="modal-body stack"><p>请先创建并发布一份订阅，再签发设备链接。</p></div>
    <div class="modal-foot">
      <button class="secondary" @click="closeDialog">取消</button>
      <button class="primary" @click="data.subs.length ? go('subscriptions') : editSub()">
        {{ data.subs.length ? '前往订阅管理' : '新建订阅' }}
        <ArrowRight />
      </button>
    </div>
  </template>
  <form v-else @submit.prevent="issue">
    <div class="modal-body stack">
      <div v-if="kind === 'share'" class="notice">
        <Link2 />
        为「{{
          entry?.name
        }}」签发独立链接。首次分享会发布单节点完整配置，之后复用已发布版本。可在用户与访问中撤销链接。
      </div>
      <div v-if="kind === 'renew'" class="notice warn">
        <Info />
        重发「{{ device?.name }}」的链接后，原链接立即失效。
      </div>
      <label class="field" v-if="kind === 'device'">
        选择已发布的订阅
        <select v-model="subId" @change="userId = ctx.ownerId || ''">
          <option v-for="s in published" :key="s.id" :value="s.id">
            {{ s.name }} · {{ formats[liveFormat(s)!]?.name }} · v{{ s.current }}
          </option>
        </select>
        <small v-if="liveFormat(sub) === 'provider'">此订阅只包含节点，需由现有配置引用。</small>
      </label>
      <label class="field" v-if="kind === 'device' && data.users.length">
        归属用户
        <select v-model="userId" :disabled="!!ctx.ownerId">
          <option value="">管理员自用</option>
          <option
            v-for="u in data.users.filter((u) => enabledUser(u) && u.subs.includes(subId))"
            :key="u.id"
            :value="u.id"
            :disabled="userDeviceCount(u.id) >= u.limit"
          >
            {{ u.name }} · {{ userDeviceCount(u.id) }}/{{ u.limit }} 台{{
              userDeviceCount(u.id) >= u.limit ? '（已达上限）' : ''
            }}
          </option>
        </select>
        <small>仅显示有该订阅权限的用户。设备到期时间不会超过账号有效期。</small>
      </label>
      <label class="field" v-if="kind !== 'renew'">
        设备名称
        <input required maxlength="50" v-model.trim="label" placeholder="如 书房电脑、家庭路由器" autofocus />
      </label>
      <label class="field">
        有效期
        <select v-model="ttl">
          <option value="never">长期有效</option>
          <option value="1">1 天</option>
          <option value="7">7 天</option>
          <option value="30">30 天</option>
          <option value="custom">自定义到期时间</option>
        </select>
      </label>
      <label v-if="ttl === 'custom'" class="field">
        到期时间（本地时间）
        <input type="datetime-local" required v-model="expires" />
      </label>
    </div>
    <div class="modal-foot">
      <button type="button" class="secondary" @click="closeDialog">取消</button>
      <button class="primary" :disabled="busy">
        <Link2 />
        {{ kind === 'renew' ? '确认重发' : kind === 'share' ? '分享并生成链接' : '生成链接' }}
      </button>
    </div>
  </form>
</template>

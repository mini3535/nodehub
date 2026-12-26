<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Eye, EyeOff, ChevronDown, Info, Check } from '@lucide/vue'
import {
  api,
  failure,
  data,
  byId,
  dialog,
  closeDialog,
  protocols,
  parseTags,
  busy,
  save,
  affected,
  type ProxyEntry,
} from './ui'
const props = defineProps<{ id: string; assign?: boolean }>()
const ctx = dialog.value!,
  copyMode = ctx.mode === 'copy',
  host = byId(data.value.servers, ctx.text)
const node = ref<ProxyEntry>({
  id: '',
  name: '',
  server: host?.host || '',
  port: 443,
  type: 'vless',
  options: {},
  disabled: false,
  groups: [],
  tags: [],
  serverId: host?.id || '',
  source: 'manual',
})
const opt = ref<Record<string, any>>({ tls: true, network: 'tcp', udp: true }),
  show = ref(false),
  ready = ref(!props.id),
  tags = ref(''),
  more = ref(false),
  alpn = ref(''),
  security = ref('tls'),
  wsPath = ref('/'),
  wsHost = ref(''),
  grpc = ref(''),
  pbk = ref(''),
  sid = ref('')
const kind = computed(() => node.value.type)
const vProtocol = computed(() => kind.value === 'vless' || kind.value === 'vmess')
const tlsOnly = computed(() => kind.value === 'trojan' || kind.value === 'anytls')
const hasTransport = computed(() => vProtocol.value || kind.value === 'trojan')
const withALPN = computed(
  () =>
    tlsOnly.value ||
    kind.value === 'tuic' ||
    kind.value === 'hysteria2' ||
    (vProtocol.value && security.value !== 'none'),
)
const vmessCiphers = ['auto', 'aes-128-gcm', 'chacha20-poly1305', 'none', 'zero']
const ciphers = [
  'aes-128-gcm',
  'aes-192-gcm',
  'aes-256-gcm',
  'chacha20-ietf-poly1305',
  'xchacha20-ietf-poly1305',
  '2022-blake3-aes-128-gcm',
  '2022-blake3-aes-256-gcm',
  '2022-blake3-chacha20-poly1305',
]
function resetType() {
  node.value.spiderX = ''
  opt.value = {
    udp: true,
    network: 'tcp',
    cipher: kind.value === 'vmess' ? 'auto' : 'aes-128-gcm',
    alterId: 0,
    tls: vProtocol.value,
  }
  alpn.value = kind.value === 'tuic' ? 'h3' : ''
  security.value = 'tls'
  wsPath.value = '/'
  wsHost.value = grpc.value = pbk.value = sid.value = ''
  more.value = false
}
onMounted(async () => {
  if (props.assign) {
    const entry = byId(data.value.nodes, props.id)
    if (entry) {
      node.value = { ...entry, groups: [...entry.groups] }
      ready.value = true
    }
    return
  }
  if (props.id) {
    try {
      const entry = await api<ProxyEntry>('node?id=' + encodeURIComponent(props.id))
      node.value = entry
      if (copyMode) {
        node.value.id = ''
        node.value.name += ' 副本'
      }
      tags.value = entry.tags.join(' ')
      opt.value = entry.options || {}
      const o = opt.value
      security.value = o['reality-opts'] ? 'reality' : o.tls ? 'tls' : 'none'
      if (!o.network && hasTransport.value) o.network = 'tcp'
      wsPath.value = o['ws-opts']?.path || ''
      wsHost.value = o['ws-opts']?.headers?.Host || ''
      grpc.value = o['grpc-opts']?.['grpc-service-name'] || ''
      pbk.value = o['reality-opts']?.['public-key'] || ''
      sid.value = o['reality-opts']?.['short-id'] || ''
      alpn.value = (o.alpn || []).join(', ')
      ready.value = true
    } catch (e) {
      failure(e)
    }
  }
})
async function submit() {
  if (props.assign) {
    await save('nodes/assign', { id: props.id, groups: node.value.groups }, '分组已保存')
    return
  }
  const n = { ...node.value },
    m: Record<string, unknown> = { udp: Boolean(opt.value.udp) }
  const keep = (...keys: string[]) =>
    keys.forEach((k) => {
      const v = opt.value[k]
      if (v !== undefined && v !== '' && v !== null) m[k] = v
    })
  if (n.type !== 'vless' || security.value !== 'reality') n.spiderX = ''
  switch (n.type) {
    case 'vless':
    case 'vmess':
    case 'trojan':
      keep('network')
      if (n.type === 'trojan') keep('password', 'sni', 'client-fingerprint', 'skip-cert-verify')
      else keep('uuid')
      if (n.type === 'vmess') keep('alterId', 'cipher')
      if (n.type === 'vless') keep('packet-encoding')
      if (vProtocol.value && security.value !== 'none') {
        m.tls = true
        keep('servername', 'client-fingerprint', 'skip-cert-verify')
        if (n.type === 'vless' && opt.value.network === 'tcp') keep('flow')
        if (n.type === 'vless' && security.value === 'reality')
          m['reality-opts'] = { 'public-key': pbk.value, 'short-id': sid.value }
      }
      if (opt.value.network === 'ws' && (wsPath.value || wsHost.value))
        m['ws-opts'] = {
          ...(wsPath.value ? { path: wsPath.value } : {}),
          ...(wsHost.value ? { headers: { Host: wsHost.value } } : {}),
        }
      if (opt.value.network === 'grpc' && grpc.value) m['grpc-opts'] = { 'grpc-service-name': grpc.value }
      break
    case 'anytls':
      keep('password', 'sni', 'client-fingerprint', 'skip-cert-verify')
      break
    case 'socks5':
      keep('username', 'password')
      if (opt.value.tls) keep('tls', 'skip-cert-verify')
      break
    case 'ss':
      keep('cipher', 'password')
      break
    case 'tuic':
      keep(
        'uuid',
        'password',
        'sni',
        'congestion-controller',
        'udp-relay-mode',
        'disable-sni',
        'reduce-rtt',
        'skip-cert-verify',
      )
      break
    case 'hysteria2':
      keep('password', 'sni', 'obfs', 'skip-cert-verify', 'up', 'down')
      if (opt.value.obfs) keep('obfs-password')
      break
  }
  if (alpn.value.trim() && withALPN.value) m.alpn = parseTags(alpn.value)
  n.options = m
  n.tags = parseTags(tags.value)
  await save('nodes/save', { node: n }, n.id ? '节点已更新' : '节点已创建')
}
</script>
<template>
  <form @submit.prevent="submit" autocomplete="off" v-if="ready">
    <div class="modal-body stack">
      <template v-if="!assign">
        <div class="form-grid">
          <label class="field">
            节点名称
            <input
              autofocus
              required
              maxlength="80"
              v-model.trim="node.name"
              placeholder="例如 东京 · 主线路"
            />
          </label>
          <label class="field">
            协议
            <select v-model="node.type" @change="resetType">
              <option v-for="(label, k) in protocols" :key="k" :value="k">
                {{ k === 'ss' ? 'Shadowsocks' : label }}
              </option>
            </select>
          </label>
          <label class="field">
            服务器地址
            <input required v-model.trim="node.server" placeholder="域名或 IP" spellcheck="false" />
          </label>
          <label class="field">
            端口
            <input required min="1" max="65535" type="number" v-model.number="node.port" />
          </label>
          <label v-if="kind === 'socks5'" class="field">
            用户名
            <input v-model="opt.username" placeholder="可选，配合密码填写" />
          </label>
          <label v-if="kind === 'ss' || kind === 'vmess'" class="field">
            加密方式
            <select v-model="opt.cipher">
              <option v-for="c in kind === 'ss' ? ciphers : vmessCiphers" :key="c">{{ c }}</option>
            </select>
          </label>
          <label v-if="kind === 'vmess'" class="field">
            Alter ID
            <input v-model.number="opt.alterId" type="number" required min="0" max="65535" step="1" />
          </label>
          <label v-if="vProtocol || kind === 'tuic'" class="field" :class="{ span2: vProtocol }">
            UUID
            <div class="input-wrap">
              <input
                v-model.trim="opt.uuid"
                required
                :type="show ? 'text' : 'password'"
                autocomplete="new-password"
                placeholder="节点 UUID"
              />
              <button type="button" aria-label="切换凭据可见性" class="icon" @click="show = !show">
                <EyeOff v-if="show" />
                <Eye v-else />
              </button>
            </div>
          </label>
          <label v-if="!vProtocol" :class="{ span2: tlsOnly }" class="field">
            密码
            <div class="input-wrap">
              <input
                v-model="opt.password"
                :required="kind !== 'socks5' || Boolean(opt.username)"
                :type="show ? 'text' : 'password'"
                autocomplete="new-password"
                :placeholder="kind === 'socks5' ? '无认证时留空' : '节点密码'"
              />
              <button class="icon" aria-label="切换密码可见性" type="button" @click="show = !show">
                <EyeOff v-if="show" />
                <Eye v-else />
              </button>
            </div>
          </label>
          <template v-if="hasTransport">
            <label class="field" :class="{ span2: kind === 'trojan' }">
              传输方式
              <select v-model="opt.network">
                <option value="tcp">TCP</option>
                <option value="ws">WebSocket</option>
                <option value="grpc">gRPC</option>
              </select>
            </label>
            <label class="field" v-if="vProtocol">
              传输安全
              <select v-model="security">
                <option value="tls">TLS</option>
                <option v-if="kind === 'vless'" value="reality">REALITY</option>
                <option value="none">无 TLS</option>
              </select>
            </label>
            <template v-if="vProtocol && security !== 'none'">
              <label class="field">
                SNI
                <input
                  v-model.trim="opt.servername"
                  :required="security === 'reality'"
                  placeholder="服务器名称"
                />
              </label>
              <label class="field">
                客户端指纹
                <input
                  v-model.trim="opt['client-fingerprint']"
                  :required="security === 'reality'"
                  placeholder="例如 chrome"
                />
              </label>
            </template>
            <template v-if="kind === 'vless' && security === 'reality'">
              <label class="field">
                公钥
                <input required v-model.trim="pbk" />
              </label>
              <label class="field">
                Short ID
                <input v-model.trim="sid" maxlength="16" />
              </label>
              <label class="field span2">
                SpiderX（spx）
                <input
                  v-model="node.spiderX"
                  placeholder="可选，以 / 开头，仅随分享链接和 Base64 导出"
                  :type="show ? 'text' : 'password'"
                  autocomplete="new-password"
                />
              </label>
            </template>
            <template v-if="opt.network === 'ws'">
              <label class="field">
                WebSocket 路径
                <input v-model.trim="wsPath" placeholder="/" />
              </label>
              <label class="field">
                Host
                <input v-model.trim="wsHost" placeholder="可选" />
              </label>
            </template>
            <label v-if="opt.network === 'grpc'" class="field span2">
              gRPC 服务名称
              <input v-model.trim="grpc" placeholder="serviceName" />
            </label>
          </template>
          <template v-if="tlsOnly || kind === 'tuic' || kind === 'hysteria2'">
            <label class="field">
              SNI
              <input v-model.trim="opt.sni" placeholder="服务器名称" />
            </label>
            <label class="field">
              ALPN
              <input v-model.trim="alpn" :placeholder="tlsOnly ? '如 h2, http/1.1' : 'h3'" />
            </label>
          </template>
        </div>
        <div class="actions wrap">
          <label class="check">
            <input type="checkbox" v-model="opt.udp" />
            UDP
          </label>
          <label v-if="kind === 'socks5'" class="check">
            <input type="checkbox" v-model="opt.tls" />
            TLS
          </label>
          <label class="check">
            <input type="checkbox" v-model="node.disabled" />
            停用此节点
          </label>
          <button
            type="button"
            v-if="kind !== 'ss'"
            class="flat push"
            :aria-expanded="more"
            @click="more = !more"
          >
            高级选项
            <ChevronDown />
          </button>
        </div>
        <div v-if="more" class="form-grid inset">
          <label v-if="tlsOnly" class="field span2">
            客户端指纹
            <input v-model.trim="opt['client-fingerprint']" placeholder="可选，例如 chrome" />
          </label>
          <template v-if="vProtocol">
            <label class="field" v-if="kind === 'vless' && security !== 'none' && opt.network === 'tcp'">
              Flow
              <select v-model="opt.flow">
                <option value="">无</option>
                <option>xtls-rprx-vision</option>
              </select>
            </label>
            <label class="field" v-if="security !== 'none'">
              ALPN
              <input v-model.trim="alpn" placeholder="如 h2, http/1.1" />
            </label>
            <label class="field" v-if="kind === 'vless'">
              Packet encoding
              <select v-model="opt['packet-encoding']">
                <option value="">默认</option>
                <option>xudp</option>
                <option>packetaddr</option>
              </select>
            </label>
          </template>
          <template v-if="kind === 'hysteria2'">
            <label class="field">
              混淆
              <select v-model="opt.obfs">
                <option value="">无</option>
                <option>salamander</option>
              </select>
            </label>
            <label v-if="opt.obfs" class="field">
              混淆密码
              <input type="password" required autocomplete="new-password" v-model="opt['obfs-password']" />
            </label>
            <label class="field">
              上行速率
              <input v-model.trim="opt.up" placeholder="可选，如 10 Mbps" />
            </label>
            <label class="field">
              下行速率
              <input v-model.trim="opt.down" placeholder="可选，如 50 Mbps" />
            </label>
          </template>
          <template v-if="kind === 'tuic'">
            <label class="field">
              拥塞控制
              <select v-model="opt['congestion-controller']">
                <option value="">默认</option>
                <option>bbr</option>
                <option>cubic</option>
                <option>new_reno</option>
              </select>
            </label>
            <label class="field">
              UDP 转发
              <select v-model="opt['udp-relay-mode']">
                <option value="">默认</option>
                <option>native</option>
                <option>quic</option>
              </select>
            </label>
            <label class="check">
              <input type="checkbox" v-model="opt['disable-sni']" />
              禁用 SNI
            </label>
            <label class="check">
              <input type="checkbox" v-model="opt['reduce-rtt']" />
              启用 0-RTT
            </label>
          </template>
          <label class="check span2" v-if="withALPN || (kind === 'socks5' && opt.tls)">
            <input type="checkbox" v-model="opt['skip-cert-verify']" />
            跳过证书验证（不推荐）
          </label>
          <small v-else-if="kind === 'socks5'">启用 TLS 后可以检查证书选项。</small>
        </div>
        <div class="form-grid">
          <label class="field">
            标签
            <input v-model="tags" placeholder="多个标签用空格分隔" />
          </label>
          <label class="field">
            关联服务器
            <select v-model="node.serverId">
              <option value="">不关联</option>
              <option v-for="s in data.servers" :key="s.id" :value="s.id">{{ s.name }}</option>
            </select>
          </label>
        </div>
      </template>
      <div v-else>
        <h3>{{ node.name }}</h3>
        <p class="muted">同一节点可以同时加入多个分组。</p>
      </div>
      <div class="field">
        节点组
        <div class="choices" v-if="data.groups.length">
          <label v-for="g in data.groups" :key="g.id" class="check">
            <input type="checkbox" v-model="node.groups" :value="g.id" />
            {{ g.name }}
          </label>
        </div>
        <small v-else>尚未创建节点组。请先在「节点组」中创建。</small>
      </div>
      <div v-if="node.id" class="notice">
        <Info />
        当前关联的订阅草稿包括 {{ affected([node.id]) }}。保存后需重新发布才会更新设备。
      </div>
    </div>
    <div class="modal-foot">
      <button type="button" class="secondary" @click="closeDialog">取消</button>
      <button :disabled="busy" class="primary">
        <Check />
        {{ assign ? '保存分组' : node.id ? '保存修改' : '创建节点' }}
      </button>
    </div>
  </form>
  <p v-else class="modal-body muted">正在读取节点…</p>
</template>

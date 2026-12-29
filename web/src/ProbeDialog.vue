<script setup lang="ts">
import { computed, ref } from 'vue'
import { Info, Download, Copy, FileKey, Radio } from '@lucide/vue'
import {
  data,
  session,
  byId,
  dialog,
  dialogError,
  closeDialog,
  busy,
  save,
  copy,
  confirmAction,
  dateText,
  type Point,
} from './ui'
import { monitor, percent, uptime } from './monitor'
const ctx = dialog.value!,
  rotate = ctx.mode === 'rotate'
const candidate = computed(() =>
  data.value.servers.filter((s) => !data.value.probes.some((p) => p.serverId === s.id)),
)
const id = ref(
  rotate || ctx.kind !== 'probe' || byId(candidate.value, ctx.id) ? ctx.id : candidate.value[0]?.id || '',
)
const server = computed(() => byId(data.value.servers, id.value))
const address = ref(location.origin),
  allowHTTP = ref(false),
  kind = ref<'docker' | 'json'>('docker')
const cleartext = computed(() => address.value.trim().toLowerCase().startsWith('http:'))
function issue() {
  let target: URL
  try {
    target = new URL(address.value)
    if (
      !['http:', 'https:'].includes(target.protocol) ||
      target.username ||
      target.password ||
      target.pathname !== '/' ||
      target.search ||
      target.hash ||
      target.port === '0' ||
      !/^[a-zA-Z0-9.\-\[\]:]+$/.test(target.hostname)
    )
      throw new Error()
  } catch {
    dialogError.value = '请填写正确的面板根地址，可带端口，请勿添加路径或参数'
    return
  }
  if (target.protocol === 'http:' && !allowHTTP.value) {
    dialogError.value = '请使用 HTTPS，或确认当前为可信网络'
    return
  }
  const run = () => save(rotate ? 'probes/rotate' : 'probes/issue', { id: id.value, mode: target.origin })
  if (rotate)
    confirmAction(
      '重置上报密钥',
      '旧配置会立即失效，采样历史将清空。请用新配置重新部署探针。',
      '重置密钥',
      run,
    )
  else run()
}
const json =
  JSON.stringify(
    { url: ctx.mode, token: ctx.text, ...(ctx.mode.startsWith('http:') ? { allowHttp: true } : {}) },
    null,
    2,
  ) + '\n'
const compose = `name: nodehub-probe
services:
  probe:
    image: ghcr.io/mini3535/nodehub:${session.value.version}
    command: ["-probe", "/probe.json"]
    configs:
      - source: credentials
        target: /probe.json
    healthcheck:
      disable: true
    restart: unless-stopped
    cap_drop: [ALL]
    security_opt: [no-new-privileges=true]
    logging:
      options:
        max-size: 2m
        max-file: "2"
configs:
  credentials:
    content: |
${json
  .trimEnd()
  .split('\n')
  .map((line) => '      ' + line)
  .join('\n')}
`
const docker = computed(() => kind.value === 'docker')
const content = computed(() => (docker.value ? compose : json))
function download() {
  const url = URL.createObjectURL(
    new Blob([content.value], { type: docker.value ? 'application/yaml' : 'application/json' }),
  )
  const a = document.createElement('a')
  a.href = url
  a.download = docker.value ? 'nodehub-probe.yaml' : 'probe.json'
  a.click()
  window.setTimeout(() => URL.revokeObjectURL(url), 5000)
}
const { points, error, loading } = monitor(id.value, ctx.kind === 'trend')
const focus = ref(-1)
const ix = computed(() =>
  focus.value < 0 ? points.value.length - 1 : Math.min(focus.value, points.value.length - 1),
)
const sample = computed(() => points.value[ix.value])
function x(i: number) {
  const arr = points.value
  if (arr.length < 2) return 300
  const start = arr[0].at,
    end = arr[arr.length - 1].at
  return 6 + (588 * (arr[i].at - start)) / (end - start)
}
const series = computed(() =>
  [
    { name: 'CPU', color: 'var(--primary)', value: (p: Point) => p.cpu },
    { name: '内存', color: 'var(--good)', value: (p: Point) => percent(p.memoryUsed, p.memoryTotal) },
    { name: '磁盘', color: 'var(--chart-purple)', value: (p: Point) => percent(p.diskUsed, p.diskTotal) },
  ].map((v) => ({
    ...v,
    path: points.value
      .map(
        (p, i) =>
          (!i || p.at - points.value[i - 1].at >= 90 ? 'M' : 'L') + x(i) + ' ' + (160 - 1.5 * v.value(p)),
      )
      .join(' '),
  })),
)
function inspect(e: PointerEvent) {
  const rect = (e.currentTarget as SVGElement).getBoundingClientRect()
  const cursor = ((e.clientX - rect.left) * 600) / rect.width
  let best = 0
  for (let i = 1; i < points.value.length; i++)
    if (Math.abs(x(i) - cursor) < Math.abs(x(best) - cursor)) best = i
  focus.value = best
}
</script>
<template>
  <template v-if="ctx.kind === 'trend'">
    <div class="modal-body stack">
      <div class="row wrap">
        <span class="symbol"><Radio /></span>
        <h3>{{ server?.name }}</h3>
        <small class="push">最近 {{ points.length }} 次采样</small>
      </div>
      <div v-if="error" role="alert" class="error">{{ error }}</div>
      <template v-else-if="sample">
        <div class="chart-legend row wrap">
          <span v-for="s in series" :key="s.name">
            <i :style="{ background: s.color }"></i>
            {{ s.name }}
            <strong>{{ s.value(sample) }}%</strong>
          </span>
        </div>
        <div class="probe-chart">
          <div class="scale">
            <small>100%</small>
            <small>50%</small>
            <small>0%</small>
          </div>
          <svg
            viewBox="0 0 600 170"
            preserveAspectRatio="none"
            @pointermove="inspect"
            @pointerdown="inspect"
            @pointerleave="focus = -1"
            aria-label="探针用量趋势图"
            role="img"
          >
            <path
              d="M0 10 H600 M0 85 H600 M0 160 H600"
              fill="none"
              stroke="var(--line)"
              stroke-dasharray="4 4"
            />
            <line :x1="x(ix)" :x2="x(ix)" y1="10" y2="160" stroke="var(--muted)" stroke-dasharray="3 4" />
            <template v-for="s in series" :key="s.name">
              <path
                :d="s.path"
                fill="none"
                :stroke="s.color"
                stroke-width="2.5"
                vector-effect="non-scaling-stroke"
              />
              <circle :cx="x(ix)" :cy="160 - 1.5 * s.value(sample)" r="4" :fill="s.color" />
            </template>
          </svg>
        </div>
        <input
          v-if="points.length > 1"
          type="range"
          min="0"
          :max="points.length - 1"
          :value="ix"
          aria-label="选择采样时间"
          :aria-valuetext="dateText(sample.at)"
          @input="focus = Number(($event.target as HTMLInputElement).value)"
        />
        <div class="row wrap">
          <small>{{ dateText(sample.at) }} · 已运行 {{ uptime(sample.uptime) }}</small>
          <button class="flat push" @click="focus = -1" :disabled="focus < 0">最新采样</button>
        </div>
        <small>
          {{
            points.length > 1
              ? '拖动滑块可查看每次采样。曲线断开表示两次上报相隔至少 90 秒。'
              : '等待下一次上报后显示曲线。'
          }}
        </small>
      </template>
      <p v-else class="muted">{{ loading ? '正在读取采样…' : '暂无历史数据' }}</p>
    </div>
    <div class="modal-foot"><button class="secondary" @click="closeDialog">关闭</button></div>
  </template>
  <form v-else-if="ctx.kind === 'probe'" @submit.prevent="issue">
    <div class="modal-body stack">
      <div class="notice">
        <Info />
        主机主动向面板发送资源用量，无需开放入站端口。每台主机使用独立密钥。
      </div>
      <label class="field">
        目标服务器
        <select v-model="id" :disabled="rotate">
          <option v-if="rotate" :value="id">{{ server?.name }}</option>
          <template v-else>
            <option v-for="s in candidate" :key="s.id" :value="s.id">{{ s.name }} · {{ s.host }}</option>
          </template>
        </select>
      </label>
      <label class="field">
        面板根地址
        <input
          type="url"
          v-model.trim="address"
          required
          maxlength="512"
          placeholder="https://panel.example.org"
          @input="allowHTTP = false"
        />
        <small>请使用目标主机可访问的完整面板网址，可带自选端口。回环地址仅供同机进程使用。</small>
      </label>
      <label v-if="cleartext" class="check notice warn">
        <input type="checkbox" v-model="allowHTTP" required />
        HTTP 会明文传输上报密钥和用量。我确认仅在可信网络内使用。
      </label>
      <small v-if="session.demo">演示服务只接受本机连接，重启后数据清空。</small>
    </div>
    <div class="modal-foot">
      <button type="button" class="secondary" @click="closeDialog">取消</button>
      <button class="primary" :disabled="busy || !id">
        <FileKey />
        生成探针配置
      </button>
    </div>
  </form>
  <template v-else>
    <div class="modal-body stack">
      <div class="notice warn">
        <Info />
        配置包含「{{ server?.name }}」的上报密钥，仅显示一次。请保存在受限目录，遗失后可以重置。
      </div>
      <div class="access-switch" role="group" aria-label="探针部署方式">
        <button :aria-pressed="docker" @click="kind = 'docker'">Docker Compose</button>
        <button :aria-pressed="!docker" @click="kind = 'json'">Linux 程序</button>
      </div>
      <p v-if="docker">
        在目标服务器的 Docker 面板中创建独立项目，粘贴以下 Compose 配置并部署。需要 Compose 2.23.1
        或更高版本。
      </p>
      <p v-else>将配置保存为 probe.json，放在 Linux 版 NodeHub 程序旁，以普通用户运行。</p>
      <textarea
        class="code"
        readonly
        spellcheck="false"
        :rows="docker ? 9 : 6"
        aria-label="探针配置"
        :value="content"
        @focus="($event.target as HTMLTextAreaElement).select()"
      ></textarea>
      <small>
        {{
          docker
            ? '也可上传 nodehub-probe.yaml，在服务器执行下方命令。'
            : '请限制配置文件权限，长期运行可交给服务管理器。'
        }}
      </small>
      <pre>{{ docker ? 'docker compose -f nodehub-probe.yaml up -d' : './nodehub -probe ./probe.json' }}</pre>
      <small v-if="docker">
        容器中的磁盘数据反映容器根文件系统。Docker 网络中的 127.0.0.1 指向探针容器自身。
      </small>
    </div>
    <div class="modal-foot wrap">
      <button class="flat" @click="closeDialog">完成</button>
      <button class="secondary" @click="copy(content)">
        <Copy />
        复制配置
      </button>
      <button class="primary" @click="download">
        <Download />
        下载配置
      </button>
    </div>
  </template>
</template>

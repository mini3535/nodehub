<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  Plus,
  Gauge,
  Server,
  ChartNoAxesCombined,
  RefreshCw,
  Unplug,
  Search,
  Radio,
  Info,
  Clock3,
  Check,
} from '@lucide/vue'
import { data, byId, openDialog, save, confirmAction, dateText, type Point } from './ui'
import { monitor, probeFocus, percent, uptime, byteSize } from './monitor'
const { latest, state, online, error, result } = monitor()
const highlight = ref(probeFocus.value)
probeFocus.value = ''
const status = ref(''),
  query = ref('')
const registered = (id: string) => data.value.probes.some((p) => p.serverId === id)
const remaining = computed(() => data.value.servers.filter((s) => !registered(s.id)))
const list = computed(() =>
  data.value.servers
    .filter(
      (s) =>
        (!highlight.value || s.id === highlight.value) &&
        (!status.value || state(s.id) === status.value) &&
        [s.name, s.host].join(' ').toLowerCase().includes(query.value.trim().toLowerCase()),
    )
    .map((s) => ({ ...s, sample: latest.value.get(s.id) })),
)
watch(data, () => {
  if (!byId(data.value.servers, highlight.value)) highlight.value = ''
})
function reset() {
  highlight.value = query.value = status.value = ''
}
function metrics(m: Point) {
  return [
    { name: 'CPU', value: m.cpu, desc: '采样期间平均使用率' },
    {
      name: '内存',
      value: percent(m.memoryUsed, m.memoryTotal),
      desc: byteSize(m.memoryUsed) + ' / ' + byteSize(m.memoryTotal),
    },
    {
      name: '磁盘',
      value: percent(m.diskUsed, m.diskTotal),
      desc: byteSize(m.diskUsed) + ' / ' + byteSize(m.diskTotal),
    },
  ]
}
function revoke(id: string) {
  confirmAction(
    '停用「' + byId(data.value.servers, id)?.name + '」的探针',
    '将撤销上报密钥并清除采样历史。记得在主机上停止探针进程。',
    '停用探针',
    () => save('probes/revoke', { id }, '已停用探针'),
  )
}
</script>
<template>
  <div class="page-head library-heading">
    <div>
      <h1>探针中心</h1>
      <p class="muted">查看 Linux 主机上报的资源用量与最近心跳</p>
    </div>
    <div class="actions wrap">
      <button :class="remaining.length ? 'secondary' : 'primary'" @click="openDialog('server', '登记服务器')">
        <Server />
        登记服务器
      </button>
      <button
        class="primary"
        v-if="remaining.length"
        @click="openDialog('probe', '接入探针', { id: highlight || remaining[0].id })"
      >
        <Plus />
        接入探针
      </button>
    </div>
  </div>
  <template v-if="data.servers.length">
    <div class="probe-summary panel">
      <div>
        <span class="symbol"><Radio /></span>
        <span>在线探针</span>
        <b>
          {{ error ? '—' : online }}
          <small>/ {{ data.probes.length }}</small>
        </b>
      </div>
      <div>
        <span class="symbol"><Clock3 /></span>
        <span>等待上报</span>
        <b>{{ error ? '—' : data.servers.filter((s) => state(s.id) === '等待上报').length }}</b>
      </div>
      <div>
        <span class="symbol"><Unplug /></span>
        <span>离线</span>
        <b>{{ error ? '—' : data.servers.filter((s) => state(s.id) === '离线').length }}</b>
      </div>
    </div>
    <div class="error" v-if="error" role="alert">{{ error }}</div>
    <div v-if="highlight" class="row wrap notice">
      <Check />
      {{ byId(data.servers, highlight)?.name }}
      <button class="flat push" @click="reset">查看全部主机</button>
    </div>
    <div class="manage-filter" v-else>
      <span v-if="result">更新于 {{ dateText(result.now, true) }} · 每 15 秒刷新</span>
      <span v-else>共 {{ data.servers.length }} 台主机</span>
      <div class="input-wrap">
        <Search />
        <input type="search" v-model="query" placeholder="搜索名称或主机地址" aria-label="搜索服务器" />
      </div>
      <select v-model="status" aria-label="探针状态">
        <option value="">全部状态</option>
        <option>在线</option>
        <option>等待上报</option>
        <option>离线</option>
        <option>未接入</option>
      </select>
    </div>
    <section class="monitor-grid">
      <article class="tile monitor" v-for="s in list" :key="s.id">
        <div class="row">
          <span class="symbol"><Server /></span>
          <div>
            <h2>{{ s.name }}</h2>
            <small>{{ s.host }}</small>
          </div>
          <span :class="['badge', 'push', state(s.id) === '在线' ? 'success' : 'neutral']">
            {{ state(s.id) }}
          </span>
        </div>
        <template v-if="s.sample">
          <div class="measure" v-for="v in metrics(s.sample)" :key="v.name">
            <div class="row">
              <strong>{{ v.name }}</strong>
              <small>{{ v.desc }}</small>
              <b class="push">{{ v.value }}%</b>
            </div>
            <div class="meter" :class="{ hot: v.value >= 90 }">
              <div :style="{ width: v.value + '%' }"></div>
            </div>
          </div>
          <small>上次心跳 {{ dateText(s.sample.at, true) }} · 当时已运行 {{ uptime(s.sample.uptime) }}</small>
        </template>
        <div class="monitor-idle" v-else-if="registered(s.id)">
          <Radio />
          <strong>{{ error ? '暂时无法读取心跳' : '等待第一次上报' }}</strong>
          <small>请检查探针是否已启动，以及主机能否连接面板。</small>
        </div>
        <div class="monitor-idle" v-else>
          <Gauge />
          <strong>尚未接入探针</strong>
          <small>在这台主机上启动探针，即可查看资源用量。</small>
        </div>
        <div class="actions">
          <template v-if="registered(s.id)">
            <button
              v-if="s.sample"
              class="secondary compact"
              @click="openDialog('trend', '资源趋势', { id: s.id })"
            >
              <ChartNoAxesCombined />
              资源趋势
            </button>
            <button class="flat" @click="openDialog('probe', '重置探针', { id: s.id, mode: 'rotate' })">
              <RefreshCw />
              重置密钥
            </button>
            <button class="flat red push" @click="revoke(s.id)">
              <Unplug />
              停用
            </button>
          </template>
          <button v-else class="secondary compact" @click="openDialog('probe', '接入探针', { id: s.id })">
            <Plus />
            接入此主机
          </button>
        </div>
      </article>
    </section>
    <section class="empty" v-if="!list.length">
      <Search />
      <h2>没有匹配的主机</h2>
      <button class="secondary" @click="reset">清除筛选</button>
    </section>
    <p class="hint-row">
      <Info />
      每 30 秒上报一次，90 秒未收到心跳时标为离线。保留每台主机最近 120 次采样。
    </p>
  </template>
  <section class="empty setup-empty" v-else>
    <Gauge />
    <h2>先登记一台 Linux 主机</h2>
    <p>登记后生成该主机专用的探针配置。启动探针即可看到 CPU、内存、磁盘和运行时间，无需开放新的入站端口。</p>
    <button class="secondary" @click="openDialog('server', '登记服务器')">
      <Plus />
      登记第一台主机
    </button>
  </section>
</template>

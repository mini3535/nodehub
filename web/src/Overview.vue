<script setup lang="ts">
import { computed, ref } from 'vue'
import {
  ChevronRight,
  Link2,
  Rss,
  Activity,
  Plus,
  Gauge,
  Network,
  Users,
  ArrowRightLeft,
  Layers,
  MonitorSmartphone,
  Server,
  FileDown,
} from '@lucide/vue'
import {
  data,
  protocols,
  browseProtocol,
  type Kind,
  go,
  openDialog,
  editSub,
  startConversion,
  dateText,
  isValid,
  chainReady,
  enabledUser,
  formats,
  liveFormat,
} from './ui'
import { monitor, accessFocus } from './monitor'
const { online, error: probeError, result } = monitor()
const showAll = ref(false)
const fresh = computed(() => !data.value.nodes.length && !data.value.subs.length)
function visitUsers() {
  accessFocus.value = 'users'
  go('devices')
}
const metrics = computed(() => {
  const { nodes, subs, devices, servers } = data.value
  const disabled = nodes.filter((n) => n.disabled).length
  const drafts = subs.filter((s) => s.current === 0).length
  const valid = devices.filter(isValid).length
  const invalid = devices.length - valid
  return [
    {
      name: '已启用节点',
      value: nodes.length - disabled,
      note: disabled ? disabled + ' 个已停用' : '',
      icon: Layers,
      route: 'nodes' as const,
    },
    {
      name: '已发布订阅',
      value: subs.length - drafts,
      note: drafts ? drafts + ' 份草稿' : '',
      icon: Rss,
      route: 'subscriptions' as const,
    },
    {
      name: '有效授权',
      value: valid,
      note: invalid ? invalid + ' 条已失效' : '',
      icon: MonitorSmartphone,
      route: 'devices' as const,
    },
    {
      name: '服务器',
      value: servers.length,
      note: '',
      icon: Server,
      route: 'servers' as const,
    },
  ]
})
const distribution = computed(() => {
  const counts = new Map<Kind, number>()
  for (const n of data.value.nodes) counts.set(n.type, (counts.get(n.type) ?? 0) + 1)
  return [...counts].sort((a, b) => b[1] - a[1])
})

const latest = computed(() => {
  const issued = new Map(data.value.releases.map((r) => [r.subId + '-' + r.version, r.time]))
  return [...data.value.subs]
    .sort((a, b) => (issued.get(b.id + '-' + b.current) || 0) - (issued.get(a.id + '-' + a.current) || 0))
    .slice(0, 4)
})
</script>
<template>
  <div v-if="fresh" class="getting-started">
    <h2>想怎么使用节点？</h2>
    <button @click="startConversion()">
      <FileDown />
      <div>
        <strong>下载配置文件</strong>
        <small>粘贴节点，选择软件，下载后直接导入。无需保存节点。</small>
      </div>
      <ChevronRight />
    </button>
    <button @click="startConversion([], '', 'link')">
      <ArrowRightLeft />
      <div>
        <strong>生成订阅链接</strong>
        <small>保存节点并发布订阅，方便手机和电脑接收更新。</small>
      </div>
      <ChevronRight />
    </button>
    <button @click="openDialog('node', '新增节点')">
      <Plus />
      <div>
        <strong>手动添加节点</strong>
        <small>有服务器地址和连接参数时，可以逐项填写。</small>
      </div>
      <ChevronRight />
    </button>
  </div>
  <div class="stats-strip" aria-label="资源概览">
    <button
      v-for="m in metrics"
      :key="m.name"
      @click="go(m.route)"
      :aria-label="[m.name + ' ' + m.value, m.note].filter(Boolean).join('，')"
    >
      <span>
        <component :is="m.icon" />
        {{ m.name }}
      </span>
      <b>{{ m.value }}</b>
      <small v-if="m.note">{{ m.note }}</small>
    </button>
  </div>
  <div class="dashboard">
    <section class="overview-section published" v-if="!fresh">
      <div class="block-title">
        <h2>发布概览</h2>
        <button class="flat" @click="go('subscriptions')">
          管理订阅
          <ChevronRight />
        </button>
      </div>
      <div class="release-row" v-for="s in latest" :key="s.id">
        <button
          class="release-name"
          @click="s.current ? openDialog('history', '发布记录', { id: s.id }) : editSub(s.id)"
        >
          <Rss />
          <div>
            <strong>{{ s.name }}</strong>
            <small>
              {{ s.current ? '已发布 v' + s.current : '尚未发布' }} ·
              {{ formats[liveFormat(s) || s.format].name }}
            </small>
          </div>
        </button>
        <button class="flat" v-if="s.current" @click="openDialog('device', '签发设备链接', { id: s.id })">
          <Link2 />
          分配设备
        </button>
        <button v-else class="flat" @click="editSub(s.id)">
          编辑草稿
          <ChevronRight />
        </button>
      </div>
      <div class="start-sub" v-if="!data.subs.length">
        <p class="muted">把节点保存成订阅，给每台设备分配独立链接。</p>
        <button class="secondary" @click="editSub()">
          <Plus />
          创建第一份订阅
        </button>
      </div>
    </section>
    <div class="overview-side">
      <section v-if="distribution.length" class="overview-section breakdown">
        <div class="block-title">
          <h2>节点协议</h2>
          <button class="flat" @click="openDialog('health', '节点体检')">
            <Activity />
            节点体检
          </button>
        </div>

        <div class="protocol-bar" aria-hidden="true">
          <span
            v-for="[type, count] in distribution"
            :class="type"
            :key="type"
            :style="{ flexGrow: count }"
          ></span>
        </div>
        <div class="breakdown-legend">
          <button
            v-for="[type, count] in distribution"
            :key="type"
            :class="type"
            @click="browseProtocol(type)"
            :aria-label="'查看 ' + protocols[type] + ' 节点'"
          >
            <i class="dot"></i>
            {{ protocols[type] }}
            <b>{{ count }}</b>
          </button>
        </div>
      </section>

      <section class="overview-section resources">
        <h2>资源状态</h2>
        <button @click="go('probes')">
          <Gauge />
          探针在线
          <strong>
            {{
              probeError
                ? '获取失败'
                : !data.probes.length
                  ? '未配置'
                  : !result
                    ? '加载中'
                    : online + ' / ' + data.probes.length
            }}
          </strong>
          <ChevronRight />
        </button>
        <button @click="go('chains')">
          <Network />
          可用链路
          <strong>
            {{
              data.chains.length
                ? data.chains.filter(chainReady).length + ' / ' + data.chains.length
                : '未配置'
            }}
          </strong>
          <ChevronRight />
        </button>
        <button @click="visitUsers">
          <Users />
          有效用户
          <strong>
            {{
              data.users.length ? data.users.filter(enabledUser).length + ' / ' + data.users.length : '未添加'
            }}
          </strong>
          <ChevronRight />
        </button>
      </section>
    </div>
    <section v-if="data.events.length" class="overview-section recent">
      <div class="block-title">
        <h2>最近操作</h2>
        <button v-if="data.events.length > 5" class="flat" @click="showAll = !showAll">
          {{ showAll ? '收起' : '全部记录' }}
        </button>
      </div>
      <div class="event" v-for="(evt, i) in data.events.slice(0, showAll ? 150 : 5)" :key="i">
        <span class="event-mark"></span>
        <b>{{ evt.action }}</b>
        <span>{{ evt.detail }}</span>
        <small>{{ dateText(evt.time, true) }}</small>
      </div>
    </section>
  </div>
</template>

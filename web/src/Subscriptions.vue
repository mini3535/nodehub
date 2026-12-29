<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  ArrowRightLeft,
  BookOpen,
  Check,
  ChevronDown,
  History,
  Link2,
  Rss,
  Search,
  Send,
  SquarePen,
  Trash2,
} from '@lucide/vue'
import {
  byId,
  confirmAction,
  current,
  data,
  dateText,
  draftCount,
  editSub,
  formats,
  isValid,
  openDialog,
  preview,
  save,
  startConversion,
  switchSub,
  type Sub,
} from './ui'
const selected = ref<string[]>([]),
  expanded = ref(''),
  query = ref(''),
  status = ref('')
const needle = computed(() => query.value.trim().toLowerCase())
const subs = computed(() =>
  data.value.subs.filter(
    (s) =>
      (!status.value || (status.value === 'live') === Boolean(s.current)) &&
      [s.name, scopeText(s), formats[s.format].name].join(' ').toLowerCase().includes(needle.value),
  ),
)
function scopeText(s: Sub) {
  if (s.scope === 'chains')
    return '链路 · ' + s.chains?.map((id) => byId(data.value.chains, id)?.name).join('、')
  return s.scope === 'all'
    ? '全部节点'
    : s.scope === 'groups'
      ? s.groups.map((id) => byId(data.value.groups, id)?.name).join('、')
      : '指定节点'
}

// Compute the active release and device totals once, including for filtered lists.
const entries = computed(() => {
  const versions = new Map(data.value.subs.map((s) => [s.id, s.current]))
  const live = new Map(
    data.value.releases.filter((r) => versions.get(r.subId) === r.version).map((r) => [r.subId, r]),
  )
  const counts = new Map<string, number>()
  for (const d of data.value.devices) if (isValid(d)) counts.set(d.subId, (counts.get(d.subId) || 0) + 1)
  return subs.value.map((s) => ({
    s,
    release: live.get(s.id),
    devices: counts.get(s.id) || 0,
    count: draftCount(s),
  }))
})
watch(subs, (visible) => {
  const ids = new Set(visible.map((s) => s.id))
  selected.value = selected.value.filter((id) => ids.has(id))
  if (!ids.has(expanded.value)) expanded.value = ''
})
function remove(s: Sub) {
  confirmAction(
    '删除「' + s.name + '」',
    '该订阅的全部发布历史和设备链接将失效。节点库中的节点会保留。',
    '确认删除',
    () => save('subs/delete', { id: s.id }, '已删除'),
  )
}
function resetFilters() {
  query.value = status.value = ''
}
</script>
<template>
  <div v-if="data.subs.length" class="stack sub-list">
    <div class="collection-filters">
      <div class="input-wrap">
        <Search />
        <input type="search" aria-label="搜索订阅" v-model="query" placeholder="搜索订阅、分组或格式" />
      </div>
      <select v-model="status" aria-label="发布状态">
        <option value="">全部状态</option>
        <option value="live">已发布</option>
        <option value="draft">未发布</option>
      </select>
    </div>
    <div class="selection" v-if="selected.length">
      <strong>已选 {{ selected.length }} 份订阅</strong>
      <div class="actions">
        <button class="flat" @click="selected = []">取消选择</button>
        <button class="primary compact" @click="preview(selected.slice())">
          <Send />
          发布选中 ({{ selected.length }})
        </button>
      </div>
    </div>
    <div class="empty" v-if="!subs.length">
      <Search />
      <h2>没有匹配的订阅</h2>
      <button class="secondary" @click="resetFilters">清除筛选</button>
    </div>

    <div v-else class="sub-rows">
      <article
        v-for="{ s, release, devices, count } in entries"
        :key="s.id"
        class="sub-card"
        :class="{ chosen: selected.includes(s.id) }"
      >
        <label class="sub-check">
          <input type="checkbox" :aria-label="'选择 ' + s.name" :value="s.id" v-model="selected" />
        </label>
        <div class="sub-body">
          <div class="sub-title">
            <h2 :title="s.name">{{ s.name }}</h2>
            <span class="sub-state" :class="{ live: s.current }">
              {{ s.current ? '已发布 v' + s.current : '未发布' }}
            </span>
          </div>
          <div class="sub-summary">
            <span>{{ formats[release?.format || s.format].name }}</span>
            <span>
              {{ release?.count ?? count }}
              {{ (release ? release.chains : s.scope === 'chains') ? '条链路' : '个节点' }}
            </span>
            <span>{{ devices }} 台设备</span>
          </div>
          <small
            v-if="
              release &&
              (release.count !== count ||
                release.format !== s.format ||
                !!release.chains !== (s.scope === 'chains'))
            "
            class="sub-diff"
          >
            草稿有变化，发布后设备才能更新
          </small>
        </div>
        <div class="sub-actions">
          <button
            class="flat on"
            v-if="s.current"
            @click="openDialog('device', '签发设备链接', { id: s.id })"
          >
            <Link2 />
            分配设备
          </button>
          <button class="flat" :class="{ on: !s.current }" @click="preview([s.id])">
            <Send />
            预览并发布
          </button>
          <button class="flat" @click="editSub(s.id)">
            <SquarePen />
            编辑
          </button>
          <button
            class="flat"
            :aria-expanded="expanded === s.id"
            :aria-controls="'sub-' + s.id"
            @click="expanded = expanded === s.id ? '' : s.id"
          >
            {{ expanded === s.id ? '收起' : '详情' }}
            <ChevronDown />
          </button>
        </div>
        <div v-show="expanded === s.id" :id="'sub-' + s.id" class="sub-detail">
          <dl>
            <div>
              <dt>草稿范围</dt>
              <dd>
                {{ scopeText(s) }}{{ s.excluded.length ? ' · 排除 ' + s.excluded.length : '' }} · {{ count }}
                {{ s.scope === 'chains' ? '条链路' : '个节点' }}
              </dd>
            </div>
            <div>
              <dt>草稿格式</dt>
              <dd>{{ formats[s.format].name }}</dd>
            </div>
            <div>
              <dt>分流策略</dt>
              <dd>{{ s.format === 'full' ? byId(data.policies, s.policyId)?.name : '由客户端管理' }}</dd>
            </div>
            <div>
              <dt>当前版本发布时间</dt>
              <dd>{{ release ? dateText(release.time) : '尚未发布' }}</dd>
            </div>
          </dl>
          <div class="actions wrap">
            <button class="flat" v-if="s.current" @click="openDialog('history', '发布记录', { id: s.id })">
              <History />
              历史版本
            </button>
            <button
              class="flat"
              v-if="s.format === 'provider' || release?.format === 'provider'"
              @click="openDialog('provider', '引用节点集合', { id: s.id })"
            >
              <BookOpen />
              使用说明
            </button>
            <button class="flat" @click="switchSub(s.id)" :disabled="s.id === current">
              <Check v-if="s.id === current" />
              {{ s.id === current ? '当前订阅' : '设为当前' }}
            </button>
            <button class="icon red push" title="删除订阅" aria-label="删除订阅" @click="remove(s)">
              <Trash2 />
            </button>
          </div>
        </div>
      </article>
    </div>
  </div>
  <div v-else class="empty">
    <Rss />
    <h2>为设备创建一份订阅</h2>
    <p>选择节点范围和输出格式，发布后即可签发独立链接。</p>
    <button class="secondary" @click="startConversion([], '', 'link')">
      <ArrowRightLeft />
      粘贴节点生成链接
    </button>
  </div>
</template>

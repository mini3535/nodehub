<script setup lang="ts">
import { computed, ref } from 'vue'
import {
  Network,
  Plus,
  ArrowRight,
  Send,
  FileCode2,
  Trash2,
  SquarePen,
  Search,
  Layers,
  ArrowUpRight,
  CircleHelp,
} from '@lucide/vue'
import {
  data,
  byId,
  go,
  openDialog,
  chainReady,
  protocols,
  confirmAction,
  save,
  newChainSub,
  preview,
  type Chain,
} from './ui'
const query = ref('')
const status = ref('')
const readyCount = computed(() => data.value.chains.filter((c) => chainReady(c)).length)
const usable = computed(() => data.value.nodes.filter((n) => !n.disabled).length >= 2)
const referenced = (id: string) => data.value.subs.filter((s) => s.chains?.includes(id))
const node = (id: string) => byId(data.value.nodes, id)
const list = computed(() =>
  data.value.chains.filter((c) => {
    const state = c.disabled ? 'disabled' : chainReady(c) ? 'ready' : 'blocked'
    return (
      (!status.value || status.value === state) &&
      [c.name, ...c.nodes.map((id) => node(id)?.name), ...referenced(c.id).map((s) => s.name)]
        .join(' ')
        .toLowerCase()
        .includes(query.value.trim().toLowerCase())
    )
  }),
)
function remove(c: Chain) {
  const sub = referenced(c.id)[0]
  if (sub) {
    confirmAction(
      '链路正在使用',
      '请先从订阅「' + sub.name + '」中移除此链路。',
      '编辑订阅',
      () => openDialog('subscription', '编辑订阅', { id: sub.id }),
      false,
    )
    return
  }
  confirmAction('删除「' + c.name + '」', '链路将被删除，节点库中的节点会保留。', '删除链路', () =>
    save('chains/delete', { id: c.id }, '链路已删除'),
  )
}
</script>
<template>
  <div class="page-head library-heading">
    <div>
      <h1>链式代理</h1>
      <p class="muted">按连接顺序排列节点，生成 Mihomo 或 sing-box 客户端配置</p>
    </div>
    <div class="actions wrap">
      <button class="secondary" @click="go('nodes')">
        <Layers />
        节点库
      </button>
      <button class="primary" @click="openDialog('chain', '新建链路')" :disabled="!usable">
        <Plus />
        新建链路
      </button>
    </div>
  </div>
  <template v-if="data.chains.length">
    <div class="manage-filter">
      <span>
        <strong>{{ readyCount }}</strong>
        / {{ data.chains.length }} 条可用
      </span>
      <div class="input-wrap">
        <Search />
        <input type="search" v-model="query" aria-label="搜索链路" placeholder="搜索链路、节点或订阅" />
      </div>
      <select v-model="status" aria-label="链路状态">
        <option value="">全部状态</option>
        <option value="ready">可用</option>
        <option value="blocked">节点不可用</option>
        <option value="disabled">已停用</option>
      </select>
    </div>
    <article class="panel route-card" v-for="c in list" :key="c.id">
      <div class="row wrap">
        <span class="symbol"><Network /></span>
        <h2>{{ c.name }}</h2>
        <span class="badge" :class="chainReady(c) ? 'success' : 'neutral'">
          {{ c.disabled ? '已停用' : chainReady(c) ? '可用' : '节点不可用' }}
        </span>
        <small class="push">{{ c.nodes.length }} 跳</small>
      </div>
      <div class="route-path">
        <template v-for="(id, i) in c.nodes" :key="id">
          <ArrowRight v-if="i" aria-hidden="true" />
          <div :class="{ unavailable: node(id)?.disabled }">
            <small>
              {{ i === 0 ? '入口' : i === c.nodes.length - 1 ? '出口' : '中转 ' + i }} ·
              {{ node(id) ? protocols[node(id)!.type] : '节点缺失' }}
            </small>
            <strong>{{ node(id)?.name }} {{ node(id)?.disabled ? '（已停用）' : '' }}</strong>
          </div>
        </template>
      </div>
      <div class="route-subs" v-if="referenced(c.id).length">
        <small>引用订阅</small>
        <button class="flat" v-for="s in referenced(c.id)" :key="s.id" @click="preview([s.id])">
          {{ s.name }}
          <ArrowUpRight />
        </button>
      </div>
      <div class="actions wrap manage-actions">
        <button
          v-if="chainReady(c)"
          class="primary compact"
          @click="openDialog('chainPreview', '预览与导出', { id: c.id })"
        >
          <FileCode2 />
          预览配置
        </button>
        <button v-if="chainReady(c)" class="secondary compact" @click="newChainSub(c.id)">
          <Plus />
          新建订阅
        </button>
        <button
          v-if="chainReady(c) && referenced(c.id).length === 1"
          class="flat"
          @click="preview([referenced(c.id)[0].id])"
        >
          <Send />
          预览并发布
        </button>
        <button class="flat" @click="openDialog('chain', '编辑链路', { id: c.id })">
          <SquarePen />
          编辑
        </button>
        <button class="icon red push" aria-label="删除链路" title="删除链路" @click="remove(c)">
          <Trash2 />
        </button>
      </div>
    </article>
    <section v-if="!list.length" class="empty">
      <Search />
      <h2>没有匹配的链路</h2>
      <button class="secondary" @click="status = query = ''">清除筛选</button>
    </section>
  </template>
  <section v-else class="empty setup-empty">
    <div class="route-example" aria-hidden="true">
      <span>入口</span>
      <ArrowRight />
      <span>中转</span>
      <ArrowRight />
      <span>出口</span>
    </div>
    <h2>{{ usable ? '创建第一条链路' : '先准备两个已启用的节点' }}</h2>
    <p>首个节点负责接入，最后一个节点作为出口。可以直接下载配置，也可以通过订阅分发给设备。</p>
    <button v-if="usable" class="primary" @click="openDialog('chain', '新建链路')">
      <Plus />
      选择节点
    </button>
    <button v-else class="secondary" @click="go('nodes')">
      <Layers />
      前往节点管理
    </button>
  </section>
  <p class="hint-row">
    <CircleHelp />
    只生成客户端配置。发布后请在客户端验证各跳连通性。
  </p>
</template>

<script setup lang="ts">
import PageHeader from './PageHeader.vue'
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import {
  Plus,
  Import,
  ArrowRightLeft,
  Search,
  ChevronLeft,
  ChevronRight,
  SlidersHorizontal,
  FolderOpen,
  LayoutGrid,
  List,
  Ellipsis,
  Copy,
  SquarePen,
  FolderTree,
  Share2,
  Trash2,
  Power,
  Activity,
  Layers,
  Rss,
  ArrowUp,
  ArrowDown,
  ArrowUpDown,
  X,
  FolderPlus,
  FolderMinus,
  Files,
  GripVertical,
  SquareCheckBig,
} from '@lucide/vue'
import Place from './Place.vue'
import {
  data,
  preference,
  remember,
  current,
  currentSub,
  switchSub,
  nextNodeFilter,
  byId,
  protocols,
  sources,
  within,
  endpoint,
  copy,
  editNode,
  startConversion,
  editSub,
  openDialog,
  confirmAction,
  confirmNodes,
  save,
  notify,
  type Kind,
  type ProxyEntry,
} from './ui'
const query = ref(''),
  source = ref(''),
  tag = ref(''),
  group = ref(''),
  scope = ref(''),
  kind = ref<Kind | ''>(nextNodeFilter.value),
  tab = ref('nodes'),
  server = ref(''),
  status = ref('')
nextNodeFilter.value = ''
const filters = ref(false),
  menu = ref(''),
  menuAbove = ref(false),
  menuHeight = ref(400),
  view = ref(preference('nh-view') === 'grid' ? 'grid' : 'list'),
  sort = ref('custom')
const selectMode = ref(false),
  checked = ref<string[]>([]),
  part = ref(1),
  perPage = ref(24),
  dragFrom = ref('')
const groups = computed(() => data.value.groups)
const tags = computed(() => Array.from(new Set(data.value.nodes.flatMap((n) => n.tags))))
const extra = computed(
  () =>
    [server.value, status.value, group.value, scope.value, source.value, tag.value].filter(Boolean).length,
)
const enabledCount = computed(() => data.value.nodes.filter((n) => !n.disabled).length)
const kinds = computed(() =>
  (Object.keys(protocols) as Kind[]).filter((k) => counts.value[k] || k === kind.value),
)
const pool = computed(() =>
  data.value.nodes.filter((n) => {
    if (scope.value === 'sub' && currentSub.value && !within(currentSub.value, n)) return false
    if (scope.value === 'out' && currentSub.value && !currentSub.value.excluded.includes(n.id)) return false
    return (
      (!server.value || n.serverId === server.value) &&
      (!source.value || source.value === n.source) &&
      (!tag.value || n.tags.includes(tag.value)) &&
      (!group.value || n.groups.includes(group.value)) &&
      (!status.value || (status.value === 'disabled') === n.disabled) &&
      (!query.value ||
        [n.name, n.type, endpoint(n), ...n.tags]
          .join(' ')
          .toLowerCase()
          .includes(query.value.trim().toLowerCase()))
    )
  }),
)
const counts = computed(() => {
  const m: Record<string, number> = {}
  for (const n of pool.value) m[n.type] = (m[n.type] || 0) + 1
  return m
})
const filtered = computed(() => {
  const rows = pool.value.filter((n) => !kind.value || n.type === kind.value)
  if (sort.value === 'name') rows.sort((a, b) => a.name.localeCompare(b.name, 'zh'))
  if (sort.value === 'type') rows.sort((a, b) => a.type.localeCompare(b.type))
  if (sort.value === 'reverse') rows.reverse()
  return rows
})
const pages = computed(() => Math.max(1, Math.ceil(filtered.value.length / perPage.value)))
const visible = computed(() =>
  filtered.value.slice((part.value - 1) * perPage.value, part.value * perPage.value),
)
const chosen = computed(() => new Set(checked.value))
const allSelected = computed(
  () => filtered.value.length > 0 && filtered.value.every((n) => chosen.value.has(n.id)),
)
const changed = computed(() => Boolean(kind.value || query.value || extra.value))
const ordered = computed(() => sort.value === 'custom' && !changed.value)
function toggleMenu(event: MouseEvent, id: string) {
  if (menu.value === id) {
    menu.value = ''
    return
  }
  const anchor = event.currentTarget as HTMLButtonElement
  const bounds = anchor.getBoundingClientRect()
  const header = document.querySelector('.topbar')?.getBoundingClientRect().bottom ?? 0
  const above = bounds.top - header - 16
  const dock = document.querySelector('.mobile-tabs')?.getBoundingClientRect().height || 0
  const below = window.innerHeight - dock - bounds.bottom - 16
  menuAbove.value = below < 350 && above > below
  menuHeight.value = Math.max(90, Math.floor(menuAbove.value ? above : below))
  menu.value = id
}
function closeMenu() {
  menu.value = ''
}
function outside(e: Event) {
  if (!(e.target as Element).closest('.node-menu')) menu.value = ''
}
function escape(e: KeyboardEvent) {
  if (e.key === 'Escape' && menu.value) {
    document
      .querySelector<HTMLButtonElement>('.node-menu .dots[aria-expanded=true]')
      ?.focus({ preventScroll: true })
    closeMenu()
  }
}
onMounted(() => {
  document.addEventListener('click', outside)
  document.addEventListener('keydown', escape)
  window.addEventListener('resize', closeMenu)
})
onUnmounted(() => {
  document.removeEventListener('click', outside)
  document.removeEventListener('keydown', escape)
  window.removeEventListener('resize', closeMenu)
})
watch([source, tag, group, scope, kind, tab, query, server, status, sort, perPage, current], () => {
  part.value = 1
  checked.value = []
  menu.value = ''
})
watch(data, () => {
  if (!byId(groups.value, group.value)) group.value = ''
  if (!byId(data.value.servers, server.value)) server.value = ''
  if (!tags.value.includes(tag.value)) tag.value = ''
  if (!currentSub.value || (scope.value === 'out' && currentSub.value.scope === 'chains')) scope.value = ''
  const matches = new Set(filtered.value.map((n) => n.id))
  checked.value = checked.value.filter((id) => matches.has(id))
  part.value = Math.min(part.value, pages.value)
})
function chooseScope(event: Event) {
  const value = (event.target as HTMLSelectElement).value
  if (!value) {
    scope.value = ''
    return
  }
  const [mode, id] = value.split(':')
  if (id) switchSub(id)
  scope.value = mode
}
const applied = computed(() =>
  [
    status.value && (status.value === 'disabled' ? '已停用' : '已启用'),
    group.value && byId(data.value.groups, group.value)?.name,
    tag.value,
    source.value && sources[source.value],
    scope.value && (scope.value === 'out' ? '已移出 ' : '') + currentSub.value?.name,
    server.value && byId(data.value.servers, server.value)?.name,
  ]
    .filter(Boolean)
    .join(' · '),
)
function reset() {
  sort.value = 'custom'
  query.value =
    source.value =
    tag.value =
    group.value =
    scope.value =
    kind.value =
    status.value =
    server.value =
      ''
}
function chooseAll() {
  checked.value = allSelected.value ? [] : filtered.value.map((n) => n.id)
}
function endSelect() {
  selectMode.value = false
  checked.value = []
}
function toggleSelect() {
  if (selectMode.value) endSelect()
  else {
    selectMode.value = true
    menu.value = ''
  }
}
function toggleNode(id: string) {
  if (!selectMode.value) return
  checked.value = chosen.value.has(id) ? checked.value.filter((v) => v !== id) : [...checked.value, id]
}
function changeView(v: string) {
  view.value = v
  remember('nh-view', v)
}
function advance(step: number) {
  part.value += step
  menu.value = ''
  document.getElementById('library-top')?.scrollIntoView({
    behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth',
    block: 'start',
  })
}
function showGroup(id: string) {
  reset()
  group.value = id
  filters.value = false
  tab.value = 'nodes'
}
function openBatch(mode: string) {
  openDialog('batch', mode === 'group' ? '加入节点组' : '添加标签', { ids: checked.value.slice(), mode })
}
function removeGroup(id: string) {
  confirmAction('删除节点组', '组内节点会保留。正在被订阅引用的节点组需先解除引用。', '删除分组', () =>
    save('groups/delete', { id }, '分组已删除'),
  )
}
function moveTo(id: string, target: string | number) {
  if (!id) return
  menu.value = ''
  dragFrom.value = ''
  if (!ordered.value) {
    notify('清除筛选并切换为自定义排序后即可调整顺序')
    return
  }
  const ids = data.value.nodes.map((n) => n.id),
    start = ids.indexOf(id),
    index = typeof target === 'number' ? start + target : ids.indexOf(target)
  if (start < 0 || index < 0 || start === index || index >= ids.length) return
  ids.splice(start, 1)
  ids.splice(index, 0, id)
  save('nodes/batch', { ids, mode: 'order' }, '节点顺序已更新')
}
function copyNode(n: ProxyEntry) {
  menu.value = ''
  openDialog('node', '复制节点', { id: n.id, mode: 'copy' })
}
function openActions(n: ProxyEntry, action: string) {
  menu.value = ''
  switch (action) {
    case 'edit':
      editNode(n.id)
      break
    case 'group':
      openDialog('assign', '调整节点分组', { id: n.id })
      break
    case 'share':
      openDialog('share', '分享单个节点', { id: n.id })
      break
    case 'delete':
      confirmNodes([n.id], 'delete')
      break
    case 'exclude':
      confirmNodes([n.id], 'exclude')
      break
    case 'power':
      confirmNodes([n.id], n.disabled ? 'enable' : 'disable')
      break
  }
}
function tagLabel(n: ProxyEntry) {
  return n.options?.reality
    ? 'REALITY'
    : n.options?.tls || n.type === 'trojan' || n.type === 'anytls'
      ? 'TLS'
      : n.type === 'tuic' || n.type === 'hysteria2'
        ? 'QUIC'
        : ''
}
function groupLabels(n: ProxyEntry) {
  return n.groups
    .map((id) => byId(groups.value, id)?.name)
    .filter(Boolean)
    .join('、')
}
function openGroups() {
  tab.value = 'groups'
  endSelect()
}
function convertSelection() {
  const active = new Set(data.value.nodes.filter((n) => !n.disabled).map((n) => n.id))
  if (!checked.value.some((id) => active.has(id))) {
    notify('请至少选择一个已启用的节点', true)
    return
  }
  startConversion(checked.value)
}
function subscribeNode(id: string) {
  menu.value = ''
  editSub('', [id])
}
function restoreNode(id: string) {
  menu.value = ''
  save('nodes/batch', { mode: 'include', ids: [id], id: current.value }, '已恢复订阅范围')
}
function beginDrag(id: string, event: DragEvent) {
  dragFrom.value = id
  event.dataTransfer?.setData('text/plain', id)
}
</script>
<template>
  <PageHeader class="node-head">
    <template #meta>
      <small v-if="data.nodes.length && tab === 'nodes'">
        已启用 {{ enabledCount }}
        <template v-if="data.nodes.length > enabledCount">
          · 已停用 {{ data.nodes.length - enabledCount }}
        </template>
      </small>
    </template>
    <template v-if="tab === 'nodes'">
      <button class="secondary" @click="openDialog('import', '批量导入')">
        <Import />
        批量导入
      </button>
      <button class="primary" @click="editNode()">
        <Plus />
        新增节点
      </button>
    </template>
    <button v-else class="primary" @click="openDialog('group', '新建节点组')">
      <FolderPlus />
      新建分组
    </button>
  </PageHeader>
  <section id="library-top" class="lib-controls">
    <div class="tabs-line">
      <div class="tabs">
        <button :aria-pressed="tab === 'nodes'" @click="tab = 'nodes'">
          <Layers />
          我的节点
          <span>{{ data.nodes.length }}</span>
        </button>
        <button :aria-pressed="tab === 'groups'" @click="openGroups()">
          <FolderOpen />
          节点组
          <span>{{ groups.length }}</span>
        </button>
      </div>
      <div v-if="tab === 'nodes' && data.nodes.length" class="filters">
        <div class="input-wrap">
          <Search />
          <input
            id="node-search"
            type="search"
            v-model="query"
            aria-label="搜索节点"
            placeholder="搜索名称、地址或标签"
          />
        </div>
        <button
          class="secondary filter-btn"
          :class="{ on: filters || extra || kind || sort !== 'custom' }"
          @click="filters = !filters"
          :aria-expanded="filters"
          aria-controls="node-filter-options"
        >
          <SlidersHorizontal />
          筛选
          <span v-if="extra || kind">{{ extra + (kind ? 1 : 0) }}</span>
        </button>
      </div>
      <div class="actions small-actions" v-if="tab === 'nodes' && data.nodes.length">
        <button class="flat" @click="openDialog('health', '节点体检')" title="节点体检" aria-label="节点体检">
          <Activity />
          <span>节点体检</span>
        </button>
        <button
          class="flat"
          :class="{ on: selectMode }"
          @click="toggleSelect"
          title="批量管理"
          :aria-label="selectMode ? '退出管理' : '批量管理'"
        >
          <SquareCheckBig />
          <span>{{ selectMode ? '退出管理' : '批量管理' }}</span>
        </button>
        <span class="divider"></span>
        <div class="view-switch">
          <button
            title="卡片视图"
            aria-label="卡片视图"
            :aria-pressed="view === 'grid'"
            @click="changeView('grid')"
          >
            <LayoutGrid />
          </button>
          <button
            title="列表视图"
            aria-label="列表视图"
            :aria-pressed="view === 'list'"
            @click="changeView('list')"
          >
            <List />
          </button>
        </div>
      </div>
    </div>
    <template v-if="tab === 'nodes' && data.nodes.length">
      <div v-show="filters" id="node-filter-options" class="filters advanced">
        <label class="sort">
          <ArrowUpDown />
          <select v-model="sort" aria-label="节点排序">
            <option value="custom">自定义排序</option>
            <option value="name">名称排序</option>
            <option value="type">协议排序</option>
            <option value="reverse">逆序排列</option>
          </select>
        </label>
        <select v-model="source" aria-label="节点来源">
          <option value="">全部来源</option>
          <option v-for="(label, value) in sources" :key="value" :value="value">{{ label }}</option>
        </select>
        <select v-model="tag" aria-label="标签筛选">
          <option value="">全部标签</option>
          <option v-for="label in tags" :key="label">{{ label }}</option>
        </select>
        <select v-model="group" aria-label="节点组筛选">
          <option value="">全部节点组</option>
          <option v-for="g in groups" :key="g.id" :value="g.id">{{ g.name }}</option>
        </select>
        <select :value="scope ? scope + ':' + current : ''" aria-label="订阅筛选" @change="chooseScope">
          <option value="">全部订阅范围</option>
          <optgroup label="仅看订阅内节点" v-if="data.subs.length">
            <option v-for="sub in data.subs" :key="sub.id" :value="'sub:' + sub.id">{{ sub.name }}</option>
          </optgroup>
          <optgroup label="已移出的节点" v-if="data.subs.some((s) => s.excluded.length)">
            <option
              v-for="sub in data.subs.filter((s) => s.excluded.length)"
              :key="sub.id"
              :value="'out:' + sub.id"
            >
              已移出 {{ sub.name }}
            </option>
          </optgroup>
        </select>
        <select v-model="server" aria-label="服务器筛选">
          <option value="">全部服务器</option>
          <option v-for="s in data.servers" :key="s.id" :value="s.id">{{ s.name }}</option>
        </select>
        <select v-model="status" aria-label="节点状态">
          <option value="">全部状态</option>
          <option value="enabled">已启用</option>
          <option value="disabled">已停用</option>
        </select>
      </div>
      <div class="chip-line" v-if="filters || kind || applied || sort !== 'custom'">
        <div class="chips">
          <button v-if="filters" :aria-pressed="!kind" @click="kind = ''">
            全部
            <small>{{ pool.length }}</small>
          </button>
          <button
            v-for="key in filters ? kinds : kinds.filter((k) => k === kind)"
            :key="key"
            :aria-pressed="kind === key"
            @click="kind = kind === key ? '' : key"
          >
            <i :class="['dot', key]"></i>
            {{ protocols[key] }}
            <small>{{ counts[key] || 0 }}</small>
          </button>
          <small v-if="applied">{{ applied }}</small>
          <small v-if="sort !== 'custom'">
            {{ sort === 'name' ? '名称排序' : sort === 'type' ? '协议排序' : '逆序排列' }}
          </small>
          <button v-if="changed || sort !== 'custom'" class="reset" @click="reset">
            <X />
            清除筛选
          </button>
        </div>
      </div>
    </template>
  </section>
  <template v-if="tab === 'nodes'">
    <div class="selection" v-if="selectMode">
      <label class="check">
        <input
          type="checkbox"
          :checked="allSelected"
          :indeterminate="checked.length > 0 && !allSelected"
          :disabled="!filtered.length"
          @change="chooseAll"
        />
        全选筛选结果 · 已选 {{ checked.length }} / {{ filtered.length }}
      </label>
      <div class="actions wrap" v-if="checked.length">
        <button class="primary compact" @click="convertSelection">
          <ArrowRightLeft />
          转换格式
        </button>
        <button class="flat" @click="openBatch('tags')">加标签</button>
        <button class="flat" @click="openBatch('group')">加入组</button>
        <button class="flat" @click="editSub('', checked.slice())">建订阅</button>
        <button
          class="flat"
          v-if="checked.length >= 2 && checked.length <= 6"
          @click="openDialog('chain', '新建链路', { ids: checked.slice() })"
        >
          建链路
        </button>
        <button
          v-if="currentSub && currentSub.scope !== 'chains' && scope === 'sub'"
          class="flat"
          @click="confirmNodes(checked.slice(), 'exclude', endSelect)"
        >
          移出订阅
        </button>
        <button
          v-if="currentSub && currentSub.scope !== 'chains' && scope === 'out'"
          class="flat"
          @click="
            save('nodes/batch', { ids: checked, id: current, mode: 'include' }, '已恢复订阅范围', endSelect)
          "
        >
          恢复订阅范围
        </button>
        <button class="flat" @click="confirmNodes(checked.slice(), 'enable', endSelect)">启用</button>
        <button class="flat" @click="confirmNodes(checked.slice(), 'disable', endSelect)">停用</button>
        <button class="flat red" @click="confirmNodes(checked.slice(), 'delete', endSelect)">删除</button>
      </div>
    </div>
    <div v-if="visible.length" :class="['node-layout', view, { selecting: selectMode }]">
      <div class="list-head" v-if="view === 'list'" aria-hidden="true">
        <span>节点名称 / 地址</span>
        <span>协议与标签</span>
        <span>节点组</span>
        <span>状态</span>
        <span>{{ selectMode ? '已选 ' + checked.length : '操作' }}</span>
      </div>
      <article
        v-for="(n, i) in visible"
        :key="n.id"
        class="node-card"
        :class="{
          offline: n.disabled,
          chosen: chosen.has(n.id),
          raised: menu === n.id,
          dragging: dragFrom === n.id,
        }"
        @click="toggleNode(n.id)"
        @dragover.prevent
        @drop.prevent="moveTo(dragFrom, n.id)"
      >
        <div class="node-top">
          <input
            type="checkbox"
            v-if="selectMode"
            :aria-label="'选择 ' + n.name"
            :checked="chosen.has(n.id)"
            @click.stop
            @change="toggleNode(n.id)"
          />
          <Place v-else :node="n" />
          <div class="node-title">
            <h2 :title="n.name">{{ n.name.replace(/^\p{Regional_Indicator}{2}\s*/u, '') || n.name }}</h2>
            <button
              class="address"
              :title="'复制 ' + endpoint(n)"
              @click.stop="selectMode ? toggleNode(n.id) : copy(endpoint(n), '地址已复制')"
            >
              {{ endpoint(n) }}
              <Copy />
            </button>
          </div>
        </div>
        <div class="node-menu" v-if="!selectMode" @click.stop>
          <button
            class="icon dots"
            :aria-label="n.name + ' 更多操作'"
            :aria-expanded="menu === n.id"
            @click="toggleMenu($event, n.id)"
          >
            <Ellipsis />
          </button>
          <div
            v-if="menu === n.id"
            class="menu"
            :class="{ above: menuAbove }"
            :style="{ maxHeight: menuHeight + 'px' }"
          >
            <div class="menu-label">{{ sources[n.source] }} · #{{ (part - 1) * perPage + i + 1 }}</div>
            <div class="node-facts" v-if="tagLabel(n) || n.options?.udp || n.tags.length">
              {{ [tagLabel(n), n.options?.udp ? 'UDP' : '', ...n.tags].filter(Boolean).join(' · ') }}
            </div>
            <button @click="copyNode(n)">
              <Files />
              复制为新节点
            </button>
            <button @click="openActions(n, 'power')">
              <Power />
              {{ n.disabled ? '启用节点' : '停用节点' }}
            </button>
            <template v-if="ordered">
              <button :disabled="n.id === data.nodes[0]?.id" @click="moveTo(n.id, -1)">
                <ArrowUp />
                上移一位
              </button>
              <button :disabled="n.id === data.nodes.at(-1)?.id" @click="moveTo(n.id, 1)">
                <ArrowDown />
                下移一位
              </button>
            </template>
            <button @click="subscribeNode(n.id)">
              <Rss />
              新建订阅
            </button>
            <button
              v-if="currentSub && currentSub.scope !== 'chains' && within(currentSub, n)"
              @click="openActions(n, 'exclude')"
            >
              <FolderMinus />
              <span>移出「{{ currentSub.name }}」</span>
            </button>
            <button v-else-if="currentSub?.excluded.includes(n.id)" @click="restoreNode(n.id)">
              <FolderPlus />
              <span>恢复到「{{ currentSub.name }}」</span>
            </button>
            <hr />
            <button class="red" @click="openActions(n, 'delete')">
              <Trash2 />
              删除节点
            </button>
          </div>
        </div>
        <div class="node-tags">
          <span :class="['protocol', n.type]">{{ protocols[n.type] }}</span>
          <span v-if="tagLabel(n)" class="subtag">{{ tagLabel(n) }}</span>
          <span class="subtag" v-if="n.options?.udp">UDP</span>
          <span v-if="n.tags.length" class="node-tag" :title="n.tags.join(' · ')">
            {{ n.tags[0] }}
            <template v-if="n.tags.length > 1">+{{ n.tags.length - 1 }}</template>
          </span>
        </div>
        <button
          class="node-group"
          aria-label="分组"
          :title="groupLabels(n) || '未分组'"
          @click.stop="selectMode ? toggleNode(n.id) : openActions(n, 'group')"
        >
          <FolderTree />
          <span>{{ groupLabels(n) || '未分组' }}</span>
        </button>
        <span class="node-state" :class="{ enabled: !n.disabled }">
          <i class="dot" />
          {{ n.disabled ? '已停用' : '已启用' }}
        </span>
        <div class="node-foot" v-if="!selectMode">
          <button @click.stop="openActions(n, 'edit')">
            <SquarePen />
            编辑
          </button>
          <button
            class="to-convert"
            :disabled="n.disabled"
            @click.stop="startConversion([n.id])"
            title="转换格式"
            aria-label="转换格式"
          >
            <ArrowRightLeft />
            转换
          </button>
          <button :disabled="n.disabled" @click.stop="openActions(n, 'share')">
            <Share2 />
            分享
          </button>
          <span
            v-if="ordered"
            draggable="true"
            class="drag-handle"
            title="拖动排序"
            @dragstart="beginDrag(n.id, $event)"
            @dragend="dragFrom = ''"
          >
            <GripVertical />
          </span>
        </div>
        <div v-else class="node-foot selected-info">{{ chosen.has(n.id) ? '已选中' : '点击选择' }}</div>
      </article>
    </div>
    <div v-else class="empty">
      <Layers />
      <h2>{{ data.nodes.length ? '没有匹配的节点' : '添加你的第一个节点' }}</h2>
      <p>
        {{
          data.nodes.length
            ? '试试其他名称、标签或筛选条件。'
            : '可以手动填写，也可以从链接或 YAML 文件导入。'
        }}
      </p>
      <button
        v-if="data.nodes.length && !(filters || kind || applied || sort !== 'custom')"
        class="secondary"
        @click="reset"
      >
        清除筛选
      </button>
      <button class="secondary" v-if="!data.nodes.length" @click="startConversion()">
        <ArrowRightLeft />
        只需转换格式
      </button>
    </div>
    <div v-if="visible.length" class="pagination">
      <span>
        显示 {{ (part - 1) * perPage + 1 }}–{{ Math.min(part * perPage, filtered.length) }}，共
        {{ filtered.length }} 个
      </span>
      <div class="actions">
        <select v-model.number="perPage" aria-label="每页条数">
          <option v-for="n in [12, 24, 48, 96]" :value="n" :key="n">{{ n }} 条 / 页</option>
        </select>
        <button class="icon" aria-label="上一页" :disabled="part === 1" @click="advance(-1)">
          <ChevronLeft />
        </button>
        <span>{{ part }} / {{ pages }}</span>
        <button class="icon" aria-label="下一页" :disabled="part === pages" @click="advance(1)">
          <ChevronRight />
        </button>
      </div>
    </div>
  </template>
  <template v-else>
    <div class="tile-grid" v-if="groups.length">
      <article class="tile" v-for="g in groups" :key="g.id">
        <div class="row">
          <span class="symbol"><FolderTree /></span>
          <h2>{{ g.name }}</h2>
        </div>
        <p>
          {{ data.nodes.filter((n) => n.groups.includes(g.id)).length }} 个节点 ·
          {{ data.subs.filter((s) => s.groups.includes(g.id)).length }} 份订阅直接引用
        </p>
        <div class="actions">
          <button class="secondary compact" @click="showGroup(g.id)">查看节点</button>
          <button class="flat" @click="openDialog('group', '编辑节点组', { id: g.id })">编辑</button>
          <button class="icon red push" @click="removeGroup(g.id)" aria-label="删除分组" title="删除分组">
            <Trash2 />
          </button>
        </div>
      </article>
    </div>
    <div v-else class="empty">
      <FolderOpen />
      <h2>还没有节点组</h2>
      <p>按设备或用途整理节点，订阅可直接选择分组。</p>
    </div>
  </template>
</template>

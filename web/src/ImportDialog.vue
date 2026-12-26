<script setup lang="ts">
import { ref, computed } from 'vue'
import { FileUp, ArrowRight, Check, Info, TriangleAlert } from '@lucide/vue'
import {
  busy,
  dialogError,
  closeDialog,
  data,
  save,
  readPreview,
  protocols,
  parseTags,
  failure,
  notify,
  startConversion,
  dialog,
  type ImportItem,
} from './ui'
const raw = ref(dialog.value?.text || ''),
  rename = ref(true),
  reading = ref(false),
  running = ref(false),
  rows = ref<ImportItem[]>([]),
  indices = ref<number[]>([]),
  tags = ref(''),
  groups = ref<string[]>([]),
  input = ref<HTMLInputElement>(),
  problemOnly = ref(false)
const ready = computed(() => rows.value.filter((row) => row.status === 'ready'))
const duplicates = computed(() => rows.value.filter((row) => row.status === 'duplicate').length)
const invalid = computed(() => rows.value.length - duplicates.value - ready.value.length)
function back() {
  rows.value = []
  indices.value = []
  dialogError.value = ''
  problemOnly.value = false
}
async function fileChanged(file?: File) {
  if (!file || running.value || reading.value) return
  if (file.size > 2 * 1024 * 1024) {
    dialogError.value = '单个文件限制 2 MiB'
    return
  }
  reading.value = true
  try {
    raw.value = await file.text()
    dialogError.value = ''
  } catch {
    dialogError.value = '无法读取文件'
  }
  reading.value = false
  if (input.value) input.value.value = ''
}
async function inspect() {
  running.value = true
  dialogError.value = ''
  try {
    rows.value = await readPreview<ImportItem[]>('import/preview', { text: raw.value, rename: rename.value })
    indices.value = ready.value.map((r) => r.index)
  } catch (e) {
    failure(e)
  } finally {
    running.value = false
  }
}
function apply() {
  save(
    'import/apply',
    {
      text: raw.value,
      rename: rename.value,
      indices: indices.value,
      groups: groups.value,
      tags: parseTags(tags.value),
    },
    '',
    (res) => notify('成功导入 ' + res.count + ' 个节点'),
  )
}
</script>
<template>
  <div class="modal-body stack">
    <template v-if="!rows.length">
      <div class="row wrap">
        <strong>链接、Base64、YAML 或 JSON</strong>
        <button class="secondary compact push" @click="input?.click()">
          <FileUp />
          选择文件
        </button>
        <input
          hidden
          ref="input"
          type="file"
          accept=".txt,.yml,.yaml,.conf,.json"
          @change="fileChanged(input?.files?.[0])"
        />
      </div>
      <textarea
        class="code import-area"
        aria-label="节点链接或 YAML"
        autofocus
        v-model="raw"
        :readonly="running || reading"
        placeholder="每行粘贴一个链接，也可拖入 Mihomo YAML 或 sing-box 客户端 JSON。"
        spellcheck="false"
        @dragover.prevent
        @drop.prevent="fileChanged($event.dataTransfer?.files?.[0])"
      ></textarea>
      <small>支持 {{ Object.values(protocols).join('、') }}。最多 2 MiB，最多 3,000 条。</small>
      <label class="field">
        同名节点
        <select v-model="rename">
          <option :value="true">自动重命名</option>
          <option :value="false">标为错误，手动修改</option>
        </select>
      </label>
      <div class="notice">
        <Info />
        <div>
          这里只导入节点。要合并远程订阅或直接转换格式，前往
          <button class="flat on" @click="startConversion([], raw)">订阅转换</button>
        </div>
      </div>
    </template>
    <template v-else>
      <div class="row wrap">
        <span class="badge success">可导入 {{ ready.length }}</span>
        <span class="badge neutral">重复 {{ duplicates }}</span>
        <span class="badge">错误 {{ invalid }}</span>
        <label class="check push">
          <input type="checkbox" v-model="problemOnly" />
          仅看问题
        </label>
      </div>
      <label class="check" v-if="ready.length && !problemOnly">
        <input
          type="checkbox"
          :checked="indices.length === ready.length"
          @change="indices = indices.length === ready.length ? [] : ready.map((v) => v.index)"
        />
        全选可导入的节点
      </label>
      <div class="pick-list">
        <div v-if="problemOnly && !duplicates && !invalid" class="muted padded">未发现重复或错误</div>
        <label
          class="import-row"
          v-for="(r, i) in rows.filter((r) => !problemOnly || r.status !== 'ready')"
          :key="i"
        >
          <input v-if="r.status === 'ready'" type="checkbox" v-model="indices" :value="r.index" />
          <TriangleAlert v-else />
          <small>第 {{ r.line }} 行</small>
          <span v-if="r.name">{{ r.name }}</span>
          <span v-if="r.type" :class="['protocol', r.type]">{{ protocols[r.type] }}</span>
          <small class="push" :class="{ red: r.status === 'error' }">{{ r.message }}</small>
        </label>
      </div>
      <template v-if="ready.length">
        <label class="field">
          统一添加标签
          <input v-model="tags" placeholder="选填，用空格分隔" />
        </label>
        <div class="field" v-if="data.groups.length">
          加入分组
          <div class="choices">
            <label class="check" v-for="g in data.groups" :key="g.id">
              <input type="checkbox" v-model="groups" :value="g.id" />
              {{ g.name }}
            </label>
          </div>
        </div>
      </template>
    </template>
  </div>
  <div class="modal-foot">
    <button class="secondary" @click="rows.length ? back() : closeDialog()">
      {{ rows.length ? '返回修改' : '取消' }}
    </button>
    <button
      v-if="!rows.length"
      class="primary"
      :disabled="!raw.trim() || running || reading"
      @click="inspect"
    >
      {{ running ? '检查中…' : '检查并预览' }}
      <ArrowRight />
    </button>
    <button v-else class="primary" :disabled="!indices.length || busy" @click="apply">
      <Check />
      确认导入 {{ indices.length }} 个
    </button>
  </div>
</template>

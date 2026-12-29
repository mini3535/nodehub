<script setup lang="ts">
import { nextTick, ref } from 'vue'
import { ChevronDown, LockKeyhole, Maximize2, X } from '@lucide/vue'
import ConfigCode from './ConfigCode.vue'

// This component has no access to the input, exported credentials or device URL.
defineProps<{ title: string; redacted: string }>()
const folded = defineModel<boolean>('folded', { default: false })
const dialog = ref<HTMLDialogElement>()
const container = ref<HTMLElement>()
const expanded = ref(false)
function position(el?: HTMLElement) {
  return el?.querySelector('pre')?.scrollTop ?? 0
}
async function expand() {
  const top = position(container.value)
  expanded.value = true
  await nextTick()
  dialog.value?.showModal()
  dialog.value?.querySelector('pre')?.scrollTo(0, top)
}
function collapse() {
  container.value?.querySelector('pre')?.scrollTo(0, position(dialog.value))
  expanded.value = false
}
</script>
<template>
  <div ref="container" class="code-preview" :class="{ collapsed: folded }">
    <div class="code-bar">
      <button
        class="code-toggle"
        :aria-expanded="!folded"
        :aria-label="folded ? '展开配置内容' : '折叠配置内容'"
        @click="folded = !folded"
      >
        <ChevronDown />
        <span>{{ title }}</span>
      </button>
      <span class="redacted push">
        <LockKeyhole />
        脱敏预览
      </span>
      <button class="icon enlarge" title="放大预览" aria-label="放大预览" @click="expand">
        <Maximize2 />
      </button>
    </div>
    <ConfigCode v-show="!folded" :text="redacted" />
  </div>
  <dialog ref="dialog" class="modal enlarged-code" aria-labelledby="enlarged-title" @close="collapse">
    <template v-if="expanded">
      <div class="modal-head">
        <h2 id="enlarged-title">脱敏预览</h2>
        <small>{{ title }}</small>
        <button class="icon push" aria-label="收起预览" autofocus @click="dialog?.close()"><X /></button>
      </div>
      <ConfigCode :text="redacted" />
    </template>
  </dialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { Eye, Link2, Copy, LoaderCircle, CircleCheck, TriangleAlert } from '@lucide/vue'
import { confirmAction, copy } from '../src/ui'
import { validDraft, type OnlineDraft } from '../src/online'
import { panelOrigin, sendDraft, type TransferState } from './send'

const props = defineProps<{
  prepare: () => Promise<OnlineDraft | undefined>
  preview: () => void
  disabled: boolean
  blocked: boolean
  report?: { count: number; warnings: string[] }
  skip: boolean
  client: string
}>()
const address = defineModel<string>({ required: true })
const input = ref<HTMLInputElement>()
const state = ref<TransferState | ''>('')
const problem = ref('')
const connecting = computed(() => ['connecting', 'login', 'sending'].includes(state.value))
let stop: (() => void) | undefined
let current = 0
function reset() {
  current++
  stop?.()
  stop = undefined
  state.value = ''
  problem.value = ''
}
watch([address, () => props.report, () => props.skip], reset, { flush: 'sync' })
window.addEventListener('pagehide', reset)
onBeforeUnmount(() => {
  window.removeEventListener('pagehide', reset)
  reset()
})
async function share() {
  const draft = await props.prepare()
  if (draft)
    await copy(
      draft.text,
      '已复制节点分享链接，包含完整凭据，仅供直接导入。',
      '复制失败，请切换到配置文件下载。',
    )
}
async function generate() {
  if (connecting.value || props.blocked) return
  reset()
  let origin: string
  try {
    origin = panelOrigin(address.value)
  } catch (e) {
    problem.value = (e as Error).message
    input.value?.focus()
    return
  }
  const draft = await props.prepare()
  if (!draft || !props.report) return
  if (!validDraft(draft)) {
    problem.value = '转换后的节点链接超出限制，请拆分后重试，或直接在面板中导入文件。'
    return
  }
  const request = current
  const info = [
    origin,
    '仅向此面板发送 ' + props.report.count + ' 个有效节点的完整凭据。请确认这是你自己的 NodeHub。',
    ...props.report.warnings,
    '在新页面登录管理员账号，核对后生成 ' + props.client + ' 订阅链接。',
  ]
  confirmAction(
    '确认接收面板',
    info.join('\n\n'),
    '打开面板并发送',
    () => {
      if (request !== current || props.blocked) return
      try {
        stop = sendDraft(origin, draft, (status, reason) => {
          state.value = status
          problem.value = reason || ''
        })
      } catch (e) {
        problem.value = (e as Error).message
      }
    },
    false,
  )
}
</script>
<template>
  <div class="online-destination">
    <label class="field">
      面板地址
      <input
        ref="input"
        v-model="address"
        inputmode="url"
        autocomplete="off"
        autocapitalize="off"
        autocorrect="off"
        spellcheck="false"
        maxlength="512"
        placeholder="https://panel.example.com:8443"
        :readonly="connecting"
        @keydown.enter.exact.prevent="generate"
      />
    </label>
    <div v-if="problem" class="error" role="alert">
      <TriangleAlert />
      <span>{{ problem }}</span>
    </div>
    <div v-else-if="state === 'accepted'" class="online-status success" role="status">
      <CircleCheck />
      已发送到面板。请在新页面核对并生成订阅链接。
    </div>
    <div v-else-if="connecting" class="online-status" role="status">
      <LoaderCircle class="spin" />
      {{
        state === 'login'
          ? '请在新页面登录管理员账号…'
          : state === 'sending'
            ? '正在发送已选节点…'
            : '正在连接面板…'
      }}
    </div>
    <p v-else class="target-note">使用自己的 NodeHub v0.1.14 或更高版本，确认后才发送节点。</p>
  </div>
  <div class="output-footer">
    <div class="convert-actions">
      <button class="flat preview-btn" :disabled="disabled" @click="preview">
        <Eye />
        预览配置
      </button>
      <button v-if="connecting" class="secondary" :disabled="state === 'sending'" @click="reset">
        取消连接
      </button>
      <button v-else class="primary export-primary" :disabled="blocked" @click="generate">
        <Link2 />
        {{ state === 'accepted' ? '重新发送到面板' : '生成订阅链接' }}
      </button>
    </div>
    <div class="online-alternatives">
      <span>只分享节点，无需面板</span>
      <button :disabled="blocked || connecting" @click="share" title="复制逐行分享链接，包含节点凭据">
        <Copy />
        复制节点链接
      </button>
    </div>
  </div>
</template>

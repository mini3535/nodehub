<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import { X, Check, TriangleAlert } from '@lucide/vue'
import { promptInfo, dialog, toast } from './ui'
const confirmBox = ref<HTMLDialogElement>()
watch(promptInfo, async (value) => {
  await nextTick()
  if (value) confirmBox.value?.showModal()
  else confirmBox.value?.close()
})
function accept() {
  const p = promptInfo.value
  promptInfo.value = null
  p?.run()
}
</script>
<template>
  <dialog
    ref="confirmBox"
    class="modal confirm-box"
    @cancel.prevent="promptInfo = null"
    aria-labelledby="confirm-title"
  >
    <template v-if="promptInfo">
      <div class="modal-head">
        <h2 id="confirm-title">{{ promptInfo.title }}</h2>
        <button class="icon" aria-label="关闭" @click="promptInfo = null"><X /></button>
      </div>
      <div class="modal-body">
        <p class="confirm-text">{{ promptInfo.body }}</p>
      </div>
      <div class="modal-foot">
        <button class="secondary" autofocus @click="promptInfo = null">取消</button>
        <button :class="promptInfo.danger ? 'danger' : 'primary'" @click="accept">
          {{ promptInfo.label }}
        </button>
      </div>
    </template>
  </dialog>
  <Teleport :to="dialog ? 'dialog.main-dialog' : 'body'" defer v-if="toast.text && !dialog">
    <div class="toast" :class="{ failed: toast.bad }" role="status">
      <TriangleAlert v-if="toast.bad" />
      <Check v-else />
      {{ toast.text }}
    </div>
  </Teleport>
</template>

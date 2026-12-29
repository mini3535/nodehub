<script setup lang="ts">
import { computed } from 'vue'

// The converter only passes redacted preview data. Never parse input as HTML.
const props = defineProps<{ text: string }>()
const lines = computed(() => {
  // Keep the full text selectable without creating thousands of elements on a large export.
  if (props.text.length > 120000) return null
  const rows = props.text.trimEnd().split('\n')
  if (rows.length > 900) return null
  return rows.map((row) => {
    const match = row.match(/^(\s*(?:- )?)("?[\w-]+"?:)(\s.*|$)/)
    if (!match) return { prefix: '', key: '', value: row }
    return { prefix: match[1], key: match[2], value: match[3] }
  })
})
</script>
<template>
  <pre
    tabindex="0"
    aria-label="脱敏配置"
    class="config-code"
  ><code v-if="lines"><span v-for="(line, i) in lines" :key="i" class="code-line"><span>{{ line.prefix }}<span class="code-key">{{ line.key }}</span>{{ line.value }}</span></span></code><code v-else>{{ text }}</code></pre>
</template>

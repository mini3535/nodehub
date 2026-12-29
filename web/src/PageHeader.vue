<script setup lang="ts">
import { page, titles } from './ui'
</script>
<template>
  <header class="topbar page-head">
    <div class="page-name">
      <h1>{{ titles[page] }}</h1>
      <slot name="meta" />
    </div>
    <div class="actions"><slot /></div>
  </header>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { Globe2 } from '@lucide/vue'
import type { ProxyEntry } from './ui'
const props = defineProps<{ node: ProxyEntry }>()
// Restrict assets to the built-in regions. Unknown labels keep a globe or ISO code.
const assets = import.meta.glob<string>(
  '../node_modules/flag-icons/flags/4x3/{hk,jp,sg,us,tw,kr,gb,de,fr,ca,au,nl,vn,in,cn,mo,ru,th,my,ph,br,it,es,id}.svg',
  { eager: true, query: '?url', import: 'default' },
)
const flags = Object.fromEntries(
  Object.entries(assets).map(([path, src]) => [path.split('/').pop()!.slice(0, 2), src]),
)
const regions: [RegExp, string][] = [
  [/香港|\bHK\b/i, 'hk'],
  [/日本|东京|大阪|\bJP\b/i, 'jp'],
  [/新加坡|狮城|\bSG\b/i, 'sg'],
  [/美国|西雅图|洛杉矶|\bUS\b/i, 'us'],
  [/台湾|台北|\bTW\b/i, 'tw'],
  [/韩国|首尔|\bKR\b/i, 'kr'],
  [/英国|伦敦|\b(UK|GB)\b/i, 'gb'],
  [/德国|法兰克福|\bDE\b/i, 'de'],
  [/法国|巴黎|\bFR\b/i, 'fr'],
  [/加拿大|多伦多|\bCA\b/i, 'ca'],
  [/澳大利亚|悉尼|\bAU\b/i, 'au'],
  [/荷兰|阿姆斯特丹|\bNL\b/i, 'nl'],
  [/越南|\bVN\b/i, 'vn'],
  [/印度(?!尼西亚)|\bIN\b/i, 'in'],
  [/澳门|\bMO\b/i, 'mo'],
  [/大陆|中国|\bCN\b/i, 'cn'],
  [/俄罗斯|\bRU\b/i, 'ru'],
  [/泰国|曼谷|\bTH\b/i, 'th'],
  [/马来西亚|\bMY\b/i, 'my'],
  [/菲律宾|\bPH\b/i, 'ph'],
  [/巴西|\bBR\b/i, 'br'],
  [/意大利|\bIT\b/i, 'it'],
  [/西班牙|\bES\b/i, 'es'],
  [/印尼|印度尼西亚|\bID\b/i, 'id'],
]
const mark = computed(() => {
  const regional = props.node.name.match(/\p{Regional_Indicator}{2}/u)?.[0]
  if (regional)
    return Array.from(regional, (c) => String.fromCharCode(c.codePointAt(0)! - 0x1f1e6 + 97)).join('')
  return regions.find(([re]) => re.test(props.node.name))?.[1]
})
</script>
<template>
  <span class="place" aria-hidden="true">
    <img v-if="mark && flags[mark]" :src="flags[mark]" alt="" />
    <b v-else-if="mark">{{ mark.toUpperCase() }}</b>
    <Globe2 v-else />
  </span>
</template>

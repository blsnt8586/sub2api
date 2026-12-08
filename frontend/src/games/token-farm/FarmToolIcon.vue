<template>
  <img :src="`/games/token-farm/tools/${tool}.webp`" :alt="tool" width="32" height="32" draggable="false" aria-hidden="true" />
</template>
<script setup lang="ts">
import type { FarmTool } from './engine'
defineProps<{ tool: FarmTool }>()
</script>
<style scoped>
img{display:block;width:32px;height:32px;flex:none;object-fit:contain}
</style>

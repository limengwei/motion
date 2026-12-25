<script setup lang="ts">
const orientation = defineModel<string>('orientation', { required: true })
const background = defineModel<string>('background', { required: true })
</script>

<template>
  <select v-model="orientation" aria-label="预览画幅">
    <option value="landscape">横屏 16:9</option>
    <option value="portrait">竖屏 9:16</option>
  </select>
  <select v-model="background" aria-label="预览底色">
    <option value="checker">棋盘格</option>
    <option value="dark">深色底</option>
    <option value="light">浅色底</option>
  </select>
</template>

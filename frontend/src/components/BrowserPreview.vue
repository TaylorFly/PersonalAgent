<script setup>
import { useBrowserPreview } from '../lib/browserPreview'

const props = defineProps({
  botId: { type: String, required: true },
  frame: { type: Object, required: true },
})
const { opened, image, failed } = useBrowserPreview(props)

opened.value = true
</script>

<template>
  <img v-if="image" :src="image" alt="助手当前浏览的网页" />
  <p v-else role="status">{{ failed ? '暂时无法获取预览，请稍后重新打开。' : '正在加载网页预览…' }}</p>
</template>

<style scoped>
img { display: block; width: 100%; }
p { padding: 48px 12px; text-align: center; color: var(--muted); font-size: 14px; }
</style>

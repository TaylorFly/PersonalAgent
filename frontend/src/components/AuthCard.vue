<!-- 登录 / 注册共用的外壳：居中一张卡，没有别的装饰 -->
<script setup>
import BrandMark from './BrandMark.vue'

defineProps({
  title: { type: String, required: true },
})
</script>

<template>
  <main id="main" class="page" tabindex="-1">
    <div class="card enter">
      <div class="brand">
        <BrandMark />
        <span>Agent</span>
      </div>

      <h1>{{ title }}</h1>
      <slot />
    </div>
  </main>
</template>

<style scoped>
.page {
  display: grid;
  place-items: center;
  min-height: 100%;
  padding: 24px;
}

.card {
  width: 100%;
  max-width: 340px;
}

.brand {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 40px;
  font-weight: 600;
  letter-spacing: -0.01em;
}

h1 {
  margin-bottom: 24px;
  font-size: 26px;
  font-weight: 600;
  letter-spacing: -0.02em;
}
</style>

<script setup>
import BrandMark from './BrandMark.vue'

defineProps({
  sessions: { type: Array, default: () => [] },
  activeId: { type: String, default: '' },
  name: { type: String, default: '' },
})
defineEmits(['select', 'new', 'remove', 'close', 'logout'])
</script>

<template>
  <aside id="sidebar" class="sidebar">
    <div class="top">
      <span class="brand"><BrandMark /> Agent</span>
      <button class="icon close" aria-label="收起侧栏" @click="$emit('close')">
        <svg viewBox="0 0 24 24"><path d="M6 6l12 12M18 6L6 18" /></svg>
      </button>
    </div>

    <button class="btn new" @click="$emit('new')">新对话</button>

    <nav class="list">
      <button
        v-for="s in sessions"
        :key="s.id"
        class="item"
        :class="{ 'item--on': s.id === activeId }"
        @click="$emit('select', s.id)"
      >
        <span class="item__title">{{ s.title }}</span>
        <span
          class="item__del"
          role="button"
          tabindex="0"
          aria-label="删除"
          @click.stop="$emit('remove', s.id)"
          @keydown.enter.stop="$emit('remove', s.id)"
        >
          <svg viewBox="0 0 24 24"><path d="M6 6l12 12M18 6L6 18" /></svg>
        </span>
      </button>
    </nav>

    <div class="foot">
      <span class="name">{{ name }}</span>
      <button class="icon" aria-label="退出登录" @click="$emit('logout')">
        <svg viewBox="0 0 24 24">
          <path d="M15 12H4m4-4-4 4 4 4M14 4h4a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-4" />
        </svg>
      </button>
    </div>
  </aside>
</template>

<style scoped>
.sidebar {
  display: flex;
  flex-direction: column;
  gap: 12px;
  width: 260px;
  height: 100%;
  padding: 12px;
  background: var(--panel);
  border-right: 1px solid var(--line);
}

.top {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.brand {
  display: flex;
  align-items: center;
  gap: 8px;
  font-weight: 600;
}

.new {
  color: var(--text);
  background: var(--panel-2);
  border-color: var(--line);
}

.list {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  display: grid;
  align-content: start;
  gap: 2px;
}

.item {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  padding: 9px 10px;
  border: 0;
  border-radius: 8px;
  background: none;
  text-align: left;
  cursor: pointer;
  transition: background 140ms var(--ease);
}
.item:hover {
  background: var(--panel-2);
}
.item--on {
  background: var(--panel-2);
}
.item__title {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
  font-size: 14px;
}
.item__del {
  opacity: 0;
  color: var(--dim);
}
.item:hover .item__del,
.item__del:focus-visible {
  opacity: 1;
}
.item__del svg,
.icon svg {
  width: 15px;
  height: 15px;
  fill: none;
  stroke: currentColor;
  stroke-width: 1.7;
  stroke-linecap: round;
}
.item__del:hover {
  color: var(--danger);
}

.foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding-top: 12px;
  border-top: 1px solid var(--line);
}
.name {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
  font-size: 13px;
  color: var(--muted);
}

.icon {
  display: grid;
  place-items: center;
  width: 36px;
  height: 36px;
  border: 0;
  border-radius: 8px;
  background: none;
  color: var(--muted);
  cursor: pointer;
}
.icon:hover {
  color: var(--text);
  background: var(--panel-2);
}

/* 手机：抽屉 */
.close {
  display: none;
}

@media (max-width: 1023px) {
  .sidebar {
    position: fixed;
    inset: 0 auto 0 0;
    z-index: 40;
    width: 270px;
    transform: translateX(-102%);
    transition: transform 220ms var(--ease);
  }
  .app--open .sidebar {
    transform: none;
  }
  .close {
    display: grid;
  }
  .icon {
    width: 44px;
    height: 44px;
  }
  .item__del {
    opacity: 1;
  }
}

</style>

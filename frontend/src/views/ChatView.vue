<script setup>
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import BrandMark from '../components/BrandMark.vue'
import ChatSidebar from '../components/ChatSidebar.vue'
import { auth } from '../api'
import {
  active,
  activeId,
  createSession,
  notice,
  pending,
  removeSession,
  reset,
  selectSession,
  send,
  sessions,
} from '../lib/chat'

const router = useRouter()
const name = ref(auth.name())
const open = ref(false) // 手机上的侧栏开关
const text = ref('')
const scroller = ref(null)
const area = ref(null)

const messages = computed(() => active.value?.messages ?? [])

const ideas = ['解释 agent.go 里的工具循环', '统计仓库里各种文件的行数', '跑 go test 并总结失败用例']

// 有新消息就滚到底
watch(
  [() => messages.value.length, pending],
  () => nextTick(() => scroller.value?.scrollTo({ top: scroller.value.scrollHeight })),
)

function submit(value = text.value) {
  if (!value.trim()) return
  send(value)
  text.value = ''
  nextTick(() => (area.value.style.height = 'auto'))
}

function onInput(event) {
  const el = event.target
  el.style.height = 'auto'
  el.style.height = `${Math.min(el.scrollHeight, 160)}px`
}

function onKeydown(event) {
  // 打中文时 isComposing 为真，不能当发送
  if (event.key === 'Enter' && !event.shiftKey && !event.isComposing) {
    event.preventDefault()
    submit()
  }
}

function newChat() {
  createSession()
  open.value = false
}

function pick(id) {
  selectSession(id)
  open.value = false
}

function logout() {
  auth.clear()
  reset()
  router.replace('/login')
}

const onEsc = (e) => e.key === 'Escape' && (open.value = false)
window.addEventListener('keydown', onEsc)
onBeforeUnmount(() => window.removeEventListener('keydown', onEsc))
</script>

<template>
  <div class="app" :class="{ 'app--open': open }">
    <ChatSidebar
      :sessions="sessions"
      :active-id="activeId"
      :name="name"
      @select="pick"
      @new="newChat"
      @remove="removeSession"
      @close="open = false"
      @logout="logout"
    />

    <button v-if="open" class="scrim" aria-label="收起侧栏" @click="open = false" />

    <main id="main" class="main" tabindex="-1">
      <header class="bar">
        <button class="menu" aria-label="打开侧栏" :aria-expanded="open" @click="open = true">
          <svg viewBox="0 0 24 24"><path d="M4 7h16M4 12h16M4 17h16" /></svg>
        </button>
        <h1>{{ active?.title || '新对话' }}</h1>
      </header>

      <div ref="scroller" class="scroll">
        <div class="inner">
          <p v-if="notice" class="notice">{{ notice }}</p>

          <section v-if="!messages.length" class="empty">
            <h2>今天想做什么？</h2>
            <ul class="ideas">
              <li v-for="idea in ideas" :key="idea">
                <button @click="submit(idea)">{{ idea }}</button>
              </li>
            </ul>
          </section>

          <ol v-else class="msgs" aria-live="polite">
            <li v-for="m in messages" :key="m.id" class="msg" :class="`msg--${m.role}`">
              <BrandMark v-if="m.role === 'assistant'" />
              <p>{{ m.content }}</p>
            </li>
            <li v-if="pending" class="msg msg--assistant dots" aria-label="正在处理">
              <span /><span /><span />
            </li>
          </ol>
        </div>
      </div>

      <div class="composer-wrap">
        <form class="composer" @submit.prevent="submit()">
          <textarea
            ref="area"
            v-model="text"
            rows="1"
            placeholder="说点什么…"
            aria-label="输入消息"
            :disabled="pending"
            @input="onInput"
            @keydown="onKeydown"
          />
          <button class="send" :disabled="!text.trim() || pending" aria-label="发送">
            <svg viewBox="0 0 24 24"><path d="M12 19V5m0 0-6 6m6-6 6 6" /></svg>
          </button>
        </form>
      </div>
    </main>
  </div>
</template>

<style scoped>
.app {
  display: flex;
  height: 100%;
}

.scrim {
  position: fixed;
  inset: 0;
  z-index: 30;
  border: 0;
  background: rgba(6, 7, 8, 0.7);
}

.main {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-width: 0;
}

.bar {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 16px;
  border-bottom: 1px solid var(--line);
}
.bar h1 {
  font-size: 15px;
  font-weight: 500;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.menu {
  display: none;
  width: 44px;
  height: 44px;
  place-items: center;
  border: 0;
  border-radius: 8px;
  background: none;
  color: var(--muted);
  cursor: pointer;
}
.menu svg,
.send svg {
  width: 18px;
  height: 18px;
  fill: none;
  stroke: currentColor;
  stroke-width: 1.7;
  stroke-linecap: round;
}

.scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 0 16px;
}

/* 内容宽度固定，消息和输入框左右边缘对齐 */
.inner {
  display: flex;
  flex-direction: column;
  min-height: 100%;
  max-width: 680px;
  margin: 0 auto;
  padding: 24px 0;
}

.notice {
  margin-bottom: 16px;
  padding: 8px 12px;
  border: 1px solid var(--line);
  border-radius: 8px;
  font-size: 13px;
  color: var(--muted);
}

.empty {
  margin: auto 0;
}
.empty h2 {
  font-size: 24px;
  font-weight: 600;
  letter-spacing: -0.02em;
}
.ideas {
  display: grid;
  gap: 8px;
  margin-top: 20px;
}
.ideas button {
  width: 100%;
  padding: 11px 14px;
  border: 1px solid var(--line);
  border-radius: var(--radius);
  background: none;
  color: var(--muted);
  text-align: left;
  cursor: pointer;
  transition: color 140ms var(--ease), border-color 140ms var(--ease);
}
.ideas button:hover {
  color: var(--text);
  border-color: var(--dim);
}

.msgs {
  display: grid;
  gap: 20px;
}
.msg {
  display: flex;
  gap: 10px;
  animation: rise 240ms var(--ease) both;
}
.msg p {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font-size: 15px;
  line-height: 1.7;
}
.msg--assistant > svg {
  margin-top: 3px;
  color: var(--muted);
}
.msg--user {
  justify-content: flex-end;
}
.msg--user p {
  max-width: 82%;
  padding: 9px 14px;
  border-radius: 14px;
  background: var(--panel-2);
}

.dots span {
  width: 5px;
  height: 5px;
  margin-top: 11px;
  border-radius: 50%;
  background: var(--muted);
  animation: blink 1s infinite;
}
.dots span:nth-child(2) {
  animation-delay: 0.15s;
}
.dots span:nth-child(3) {
  animation-delay: 0.3s;
}

.composer-wrap {
  padding: 12px 16px 16px;
}
.composer {
  display: flex;
  align-items: flex-end;
  gap: 8px;
  width: 100%;
  max-width: 680px;
  margin: 0 auto;
}
.composer textarea {
  flex: 1;
  min-height: 44px;
  max-height: 160px;
  padding: 11px 14px;
  border: 1px solid var(--line);
  border-radius: var(--radius);
  background: var(--panel);
  resize: none;
  line-height: 1.5;
}
.composer textarea:focus {
  outline: none;
  border-color: var(--dim);
}

.send {
  display: grid;
  place-items: center;
  width: 44px;
  height: 44px;
  flex: none;
  border: 0;
  border-radius: 50%;
  background: var(--text);
  color: var(--bg);
  cursor: pointer;
  transition: transform 140ms var(--ease), opacity 140ms var(--ease);
}
.send:hover:not(:disabled) {
  transform: translateY(-1px);
}
.send:disabled {
  background: var(--panel-2);
  color: var(--dim);
  cursor: not-allowed;
}

@media (max-width: 1023px) {
  .menu {
    display: grid;
  }
  .scrim {
    display: block;
  }
}

@media (min-width: 1024px) {
  .scrim {
    display: none;
  }
}
</style>

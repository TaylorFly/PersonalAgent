<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import BrandMark from '../components/BrandMark.vue'
import BrowserControl from '../components/BrowserControl.vue'
import BrowserPreview from '../components/BrowserPreview.vue'
import ChatSidebar from '../components/ChatSidebar.vue'
import { auth } from '../api'
import { renderMarkdown } from '../lib/markdown'
import {
  active,
  activeId,
  createSession,
  loadSessions,
  notice,
  pending,
  removeSession,
  reset,
  selectSession,
  send,
  sessions,
  stop,
} from '../lib/chat'

const router = useRouter()
const name = ref(auth.name())
const open = ref(false) // 手机上的侧栏开关
const browserMode = ref('')
watch(activeId, () => { browserMode.value = '' })
watch(() => active.value?.frame, frame => {
  if (!frame && browserMode.value === 'preview') browserMode.value = ''
})

const text = ref('')
const scroller = ref(null)
const area = ref(null)
const naming = ref(null) // “新对话”先在这里问名字
const botName = ref('')
const namingError = ref('')
const creating = ref(false)

const messages = computed(() => active.value?.messages ?? [])

// 2026-11-12 20:55
const when = (ts) => {
  const d = new Date(typeof ts === 'number' && !Number.isNaN(ts) ? ts : Date.now())
  const pad = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}

// 只有最后一条 agent 回复显示时间，前面的一律不显示
const lastAssistantId = computed(() => {
  const list = messages.value
  for (let i = list.length - 1; i >= 0; i--) {
    if (list[i].role === 'assistant') return list[i].id
  }
  return ''
})

onMounted(loadSessions)

const ideas = ['解释 agent.go 里的工具循环', '统计仓库里各种文件的行数', '跑 go test 并总结失败用例']

// 有新消息就滚到底
watch(
  [() => messages.value.length, pending],
  () => nextTick(() => scroller.value?.scrollTo({ top: scroller.value.scrollHeight })),
)

function submit(value = text.value) {
  if (!value.trim()) return
  if (pending.value) return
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
  botName.value = ''
  namingError.value = ''
  naming.value.showModal()
}

async function confirmNew() {
  const name = botName.value.trim()
  if (!name || creating.value) return
  creating.value = true
  try {
    await createSession(name)
    naming.value.close()
    open.value = false
  } catch (err) {
    namingError.value = `建失败：${err.message}`
  } finally {
    creating.value = false
  }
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

function onEsc(e) {
  if (e.key !== 'Escape' || naming.value?.open) return
  if (open.value) open.value = false
  else if (browserMode.value === 'preview' || e.target.closest?.('#browser-panel')) browserMode.value = ''
}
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
        <template v-if="!browserMode">
          <button v-if="active?.frame" class="browser-action" @click="browserMode = 'preview'">查看浏览器</button>
          <button class="browser-action primary" @click="browserMode = 'control'">
            <svg viewBox="0 0 24 24" aria-hidden="true">
              <rect x="3" y="4" width="18" height="16" rx="3" />
              <path d="M14 4v16" />
            </svg>
            接管浏览器
          </button>
        </template>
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
              <div class="body">
                <span v-if="m.role === 'user' && m.source === 'cron'" class="tag">定时任务</span>
                <!-- markdown 已经过 DOMPurify，见 lib/markdown.js -->
                <div v-if="m.role === 'assistant'" class="md" v-html="renderMarkdown(m.content)" />
                <p v-else>{{ m.content }}</p>
                <time
                  v-if="m.role === 'user' || m.id === lastAssistantId"
                  class="at"
                  :datetime="new Date(m.at || Date.now()).toISOString()"
                >{{ when(m.at) }}</time>
              </div>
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
          <button v-if="pending" type="button" class="send" aria-label="停止" @click="stop">
            <svg viewBox="0 0 24 24"><rect x="7" y="7" width="10" height="10" rx="2" /></svg>
          </button>
          <button v-else class="send" :disabled="!text.trim()" aria-label="发送">
            <svg viewBox="0 0 24 24"><path d="M12 19V5m0 0-6 6m6-6 6 6" /></svg>
          </button>
        </form>
      </div>
    </main>

    <aside v-if="browserMode" id="browser-panel" :class="{ watching: browserMode === 'agent' }" aria-label="浏览器">
      <header class="browser-bar">
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <circle cx="12" cy="12" r="9" />
          <ellipse cx="12" cy="12" rx="4" ry="9" />
          <path d="M3 12h18" />
        </svg>
        <strong>浏览器</strong>
        <span>{{ browserMode === 'preview' ? '只读预览' : browserMode === 'agent' ? 'Agent 操作' : '手动接管' }}</span>
        <button v-if="browserMode === 'preview'" class="browser-action primary" @click="browserMode = 'control'">接管浏览器</button>
        <button class="browser-action close-browser" aria-label="关闭浏览器侧栏" title="关闭侧栏" @click="browserMode = ''">
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="m6 6 12 12M18 6 6 18" /></svg>
        </button>
      </header>
      <BrowserControl v-if="browserMode !== 'preview'" v-model:mode="browserMode" :bot-id="activeId" />
      <BrowserPreview
        v-else-if="active?.frame"
        :key="[activeId, active.frame.job, active.frame.epoch].join('/')"
        :bot-id="activeId"
        :frame="active.frame"
      />
    </aside>

    <dialog ref="naming" class="dialog" aria-labelledby="naming-title">
      <form @submit.prevent="confirmNew">
        <h2 id="naming-title">给这个 Bot 起个名字</h2>
        <div class="field">
          <label for="bot-name">名称</label>
          <input
            id="bot-name"
            v-model="botName"
            class="input"
            maxlength="64"
            autocomplete="off"
            placeholder="例如：Go 助手"
            autofocus
          />
        </div>
        <p v-if="namingError" class="error" role="alert">{{ namingError }}</p>
        <div class="act">
          <button type="button" class="btn btn--line" @click="naming.close()">取消</button>
          <button class="btn" :disabled="creating || !botName.trim()">
            {{ creating ? '创建中…' : '创建' }}
          </button>
        </div>
      </form>
    </dialog>
  </div>
</template>

<style scoped>
.app {
  display: flex;
  height: 100%;
}

#browser-panel {
  flex: none;
  width: min(48vw, 1080px);
  overflow-y: auto;
  background: var(--panel);
  border-left: 1px solid var(--line);
}
.browser-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 52px;
  padding: 0 12px 0 16px;
  border-bottom: 1px solid var(--line);
  font-size: 14px;
}
.browser-bar span {
  margin-right: auto;
  font-size: 12px;
  color: var(--muted);
}
.browser-action {
  display: inline-flex;
  flex: none;
  align-items: center;
  gap: 6px;
  border: none;
  border-radius: 8px;
  padding: 5px 10px;
  background: transparent;
  color: var(--muted);
  font-size: 13px;
  cursor: pointer;
}
.browser-action:hover { background: var(--panel-2); color: var(--text); }
.browser-action.primary { background: var(--text); color: var(--bg); font-weight: 600; }
.browser-action.primary:hover { opacity: .88; }
.close-browser { padding: 7px; }
.browser-action svg, .browser-bar svg {
  width: 17px;
  height: 17px;
  fill: none;
  stroke: currentColor;
  stroke-width: 1.7;
  stroke-linecap: round;
}
@media (min-width: 1024px) {
  #browser-panel { max-width: calc(100vw - 620px); }
}
@media (max-width: 759px) {
  #browser-panel {
    position: fixed;
    inset: 0 0 0 auto;
    z-index: 20;
    width: min(100%, 560px);
    box-shadow: -12px 0 36px #0005;
  }
  .app:has(#browser-panel.watching) { flex-direction: column-reverse; }
  .app:has(#browser-panel.watching) .main { min-height: 0; }
  #browser-panel.watching { position: static; width: 100%; max-height: 52dvh; box-shadow: none; border-bottom: 1px solid var(--line); }
  .main .bar { padding-inline: 8px; gap: 4px; }
}

.scrim {
  position: fixed;
  inset: 0;
  z-index: 30;
  border: 0;
  background: rgba(6, 7, 8, 0.7);
}

/* 原生 dialog：Esc、焦点陷阱、遮罩都不用自己写 */
.dialog {
  width: min(390px, calc(100vw - 32px));
  padding: 20px;
  border: 1px solid var(--line);
  border-radius: var(--radius);
  background: var(--panel);
  color: var(--text);
}
.dialog::backdrop {
  background: rgba(6, 7, 8, 0.7);
}
.dialog form {
  display: grid;
  gap: 16px;
}
.dialog h2 {
  font-size: 17px;
  font-weight: 600;
}
.act {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}
.btn--line {
  border-color: var(--line);
  background: none;
  color: var(--muted);
  font-weight: 500;
}

.main {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-width: 0;
}

.bar {
  min-height: 52px;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 16px;
  border-bottom: 1px solid var(--line);
}
.bar h1 {
  flex: 1;
  min-width: 0;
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
.msg .body {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}
.msg--user .body {
  align-items: flex-end;
}
.tag {
  align-self: flex-start;
  padding: 1px 6px;
  border-radius: 4px;
  background: var(--line);
  color: var(--muted);
  font-size: 11px;
}
.msg .at {
  font-size: 11px;
  line-height: 1;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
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
.msg--tool {
  padding: 8px 12px;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--panel);
}
.msg--tool p {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12.5px;
  line-height: 1.6;
  color: var(--dim);
  max-height: 180px;
  overflow: auto;
}

.msg--user p {
  max-width: 82%;
  padding: 9px 14px;
  border-radius: 14px;
  background: var(--panel-2);
}

.md {
  font-size: 15px;
  line-height: 1.7;
  overflow-wrap: anywhere;
}
.md :deep(p) {
  margin: 0 0 10px;
}
.md :deep(p:last-child),
.md :deep(> *:last-child) {
  margin-bottom: 0;
}
.md :deep(ul),
.md :deep(ol) {
  margin: 0 0 10px;
  padding-left: 22px;
}
.md :deep(li) {
  margin: 2px 0;
}
.md :deep(li > p) {
  margin: 0;
}
.md :deep(code) {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 13px;
  padding: 1px 5px;
  border-radius: 4px;
  background: var(--panel-2);
}
.md :deep(pre) {
  margin: 0 0 10px;
  padding: 12px 14px;
  overflow: auto;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--panel);
}
.md :deep(pre code) {
  padding: 0;
  background: none;
  font-size: 12.5px;
  line-height: 1.6;
}
.md :deep(blockquote) {
  margin: 0 0 10px;
  padding-left: 12px;
  border-left: 2px solid var(--line);
  color: var(--dim);
}
.md :deep(table) {
  margin: 0 0 10px;
  border-collapse: collapse;
  font-size: 14px;
}
.md :deep(th),
.md :deep(td) {
  padding: 4px 9px;
  border: 1px solid var(--line);
  text-align: left;
}
.md :deep(th) {
  background: var(--panel);
  font-weight: 600;
}
.md :deep(a) {
  color: var(--text);
  text-underline-offset: 2px;
}
.md :deep(h1),
.md :deep(h2),
.md :deep(h3),
.md :deep(h4) {
  margin: 16px 0 8px;
  font-size: 15px;
  font-weight: 600;
}
.md :deep(hr) {
  margin: 14px 0;
  border: none;
  border-top: 1px solid var(--line);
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

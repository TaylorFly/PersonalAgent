<script setup>
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { browserInput } from '../lib/browserInput'
import { auth } from '../api'

const props = defineProps({ botId: String })
const address = ref('')
const mode = defineModel('mode', { type: String, required: true })
const screen = ref(null)
const origin = ref('')
const image = ref('')
const status = ref('')
let socket, refresh
let input
const warning = ref('')
const connected = ref(false)

function send(kind, data = {}) {
  if (mode.value === 'agent' && kind !== 'frame' && kind !== 'takeover') return
  clearTimeout(refresh)
  if (connected.value && socket?.readyState === WebSocket.OPEN) {
    input.send({ kind, origin: origin.value, ...data })
    if (kind === 'takeover') mode.value = 'control'
  }
}

function navigate() {
  const url = address.value.trim()
  if (url) send('navigate', { text: /^https?:\/\//i.test(url) ? url : 'https://' + url })
}

function connect() {
  if (!window.isSecureContext) {
    status.value = '请通过 HTTPS 或本机地址接管浏览器'
    return
  }
  status.value = '正在启动浏览器…'
  input = browserInput(event => socket.send(JSON.stringify(event)))
  const protocol = location.protocol === 'https:' ? 'wss:' : 'ws:'
  socket = new WebSocket(protocol + '//' + location.host + '/api/browser/control')
  socket.onopen = () => socket.send(JSON.stringify({ botId: props.botId || '0', token: auth.token() }))
  socket.onmessage = ({ data }) => {
    const frame = JSON.parse(data)
    if (frame.error) {
      status.value = frame.error
      disconnect()
      return
    }
    if (frame.done) {
      mode.value = props.botId ? 'agent' : ''
      if (!mode.value) return
      input.received(origin.value, true)
      send('frame')
      return
    }
    connected.value = true
    status.value = ''
    warning.value = frame.warning || ''
    origin.value = frame.origin || ''
    image.value = frame.image ? 'data:image/jpeg;base64,' + frame.image : ''
    clearTimeout(refresh)
    if (input.received(origin.value) && (image.value || mode.value === 'agent')) refresh = setTimeout(() => send('frame'), 750)
  }
  socket.onclose = () => {
    disconnect()
    status.value = '连接已断开或超时，请关闭后重新接管'
  }
}

let lastMove = 0
function pointer(event, kind) {
  if (!event.isPrimary || event.button > 0) return
  if (kind === 'down') {
    screen.value.setPointerCapture(event.pointerId)
    screen.value.focus()
  } else if (!screen.value.hasPointerCapture(event.pointerId)) return
  if (kind === 'move') {
    if (event.timeStamp - lastMove < 100) return
    lastMove = event.timeStamp
  }
  const rect = screen.value.getBoundingClientRect()
  send(kind, {
    x: Math.floor((event.clientX - rect.left) * 1080 / rect.width),
    y: Math.floor((event.clientY - rect.top) * 720 / rect.height),
  })
}

function key(event) {
  if (event.ctrlKey || event.metaKey || event.isComposing) return
  event.preventDefault()
  if (event.key.length === 1) send('text', { text: event.key })
  else if (['Enter', 'Tab', 'Backspace', 'Delete', 'ArrowLeft', 'ArrowRight', 'ArrowDown', 'ArrowUp'].includes(event.key)) {
    send('key', { text: event.key })
  }
}

function disconnect() {
  clearTimeout(refresh)
  connected.value = false
  if (socket) {
    socket.onopen = socket.onmessage = socket.onclose = null
    socket.close()
    socket = null
  }
}

onMounted(connect)
onBeforeUnmount(disconnect)
</script>

<template>
  <form v-if="mode === 'control'" @submit.prevent="navigate">
    <button v-if="image && connected" type="button" class="reload" aria-label="刷新网页" title="刷新网页" @click="send('reload')">
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M20 11a8 8 0 1 0-2 6M20 5v6h-6" /></svg>
    </button>
    <input v-model="address" aria-label="网址" placeholder="输入网址，例如 x.com" autocomplete="off" :disabled="!connected" />
    <button :disabled="!connected || !address.trim()">打开</button>
  </form>
  <div v-if="connected && image">
    <p class="origin">{{ origin }}</p>
    <img
      ref="screen" :src="image" :inert="mode === 'agent'" tabindex="0" alt="Agent 浏览器交互画面" draggable="false"
      @pointerdown="pointer($event, 'down')" @pointermove="pointer($event, 'move')"
      @pointerup="pointer($event, 'up')" @pointercancel="pointer($event, 'up')"
      @keydown="key" @wheel.prevent="send('scroll', { y: Math.round($event.deltaY) })"
      @paste.prevent="send('text', { text: $event.clipboardData.getData('text') })"
    />
  </div>
  <div v-else class="empty" role="status">
    <svg viewBox="0 0 24 24" aria-hidden="true">
      <rect x="2" y="4" width="20" height="16" rx="3" />
      <path d="M2 9h20M6 6.5h.1M9 6.5h.1" />
    </svg>
    <p>{{ status || warning || (mode === 'agent' ? '等待 Agent 打开网页' : '输入网址开始浏览') }}</p>
  </div>
  <footer v-if="connected && mode === 'agent'">
    <p>已交还当前页。发消息让 Agent 继续操作，关闭侧栏会结束共享。</p>
    <button class="finish" @click="send('takeover')">重新接管</button>
  </footer>
  <footer v-else-if="connected">
    <p>各 Bot 共用网站登录态，其他标签页也可能保存更改。关闭侧栏不会撤销登录。</p>
    <button class="finish" @click="send('finish')">{{ botId ? '完成并交还' : '保存并关闭' }}</button>
  </footer>
</template>

<style scoped>
form, footer { display: flex; align-items: center; gap: 8px; padding: 12px; }
form { border-bottom: 1px solid var(--line); }
input, button {
  min-height: 34px;
  border: 1px solid var(--line);
  border-radius: 8px;
  font-size: 13px;
}
input { flex: 1; min-width: 0; padding: 5px 12px; background: var(--bg); }
button { flex: none; padding: 0 12px; background: var(--panel-2); cursor: pointer; }
button:hover:not(:disabled) { border-color: var(--muted); }
button:disabled { opacity: .5; cursor: default; }
.reload { display: grid; place-items: center; padding: 0 6px; background: transparent; border: none; color: var(--muted); }
.reload:hover { color: var(--text); }
svg { width: 18px; height: 18px; fill: none; stroke: currentColor; stroke-width: 1.7; stroke-linecap: round; }
.origin { padding: 6px 14px; font-size: 13px; overflow-wrap: anywhere; }
img { touch-action: none; user-select: none; display: block; width: 100%; cursor: default; }
img:focus-visible { outline: 2px solid var(--muted); outline-offset: -2px; }
.empty {
  display: grid;
  place-content: center;
  justify-items: center;
  gap: 12px;
  min-height: 36dvh;
  padding: 24px;
  background: var(--bg);
  color: var(--muted);
  font-size: 14px;
}
.empty svg { width: 36px; height: 36px; stroke-width: 1.2; color: var(--dim); }
footer { border-top: 1px solid var(--line); justify-content: space-between; color: var(--muted); font-size: 12px; }
.finish { background: var(--text); color: var(--bg); font-weight: 600; }
</style>

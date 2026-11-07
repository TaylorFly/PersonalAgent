// 会话状态：存 localStorage，刷新不丢。
// 后端对话接口接上后，只需把 send() 里那句 api.sendMessage 换成真实请求。
import { computed, ref, watch } from 'vue'
import { api } from '../api'
import router from '../router'

const KEY = 'agent.chat'
const load = () => {
  try {
    return JSON.parse(localStorage.getItem(KEY) || '[]')
  } catch {
    return []
  }
}

export const sessions = ref(load())
export const activeId = ref(sessions.value[0]?.id || '')
export const pending = ref(false)
export const notice = ref('')

export const active = computed(
  () => sessions.value.find((s) => s.id === activeId.value) || null,
)

watch(sessions, () => localStorage.setItem(KEY, JSON.stringify(sessions.value)), { deep: true })

const newId = () => crypto.randomUUID()

export function createSession() {
  sessions.value.unshift({ id: newId(), title: '新对话', at: Date.now(), messages: [] })
  activeId.value = sessions.value[0].id
}

export function selectSession(id) {
  activeId.value = id
}

export function removeSession(id) {
  sessions.value = sessions.value.filter((s) => s.id !== id)
  if (activeId.value === id) activeId.value = sessions.value[0]?.id || ''
}

export function reset() {
  sessions.value = []
  activeId.value = ''
}

function addMessage(session, role, content) {
  session.messages.push({ id: newId(), role, content })
  session.at = Date.now()
}

export async function send(text) {
  const content = text.trim()
  if (!content || pending.value) return

  if (!active.value) createSession()
  const session = active.value // 一定要从数组里取，直接 push 到新对象不会触发响应式
  addMessage(session, 'user', content)
  if (session.messages.length === 1) session.title = content.slice(0, 20)

  pending.value = true
  try {
    const data = await api.sendMessage(session.id, content)
    addMessage(session, 'assistant', data.content)
    notice.value = ''
  } catch (err) {
    if (err.status === 401) {
      router.replace('/login')
    } else if (err.status === 404 || err.status === 0) {
      notice.value = '对话接口还没接上，下面只是本地回显。'
      addMessage(session, 'assistant', `（本地预览）收到「${content}」`)
    } else {
      addMessage(session, 'assistant', `出错了：${err.message}`)
    }
  } finally {
    pending.value = false
  }
}

// 会话 = 后端的一条 bot（列表来自 /api/bot/list_bots），消息本身还只存 localStorage。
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

function fail(err, prefix) {
  if (err.status === 401) {
    router.replace('/login')
    return
  }
  notice.value = `${prefix}：${err.message}`
}

// 登录后拉一次 bot 列表；本地已有同 id 的会话保留其消息和标题
export async function loadSessions() {
  let bots
  try {
    bots = await api.bots.list()
  } catch (err) {
    fail(err, '加载列表失败')
    return
  }
  const known = new Set(bots.map((b) => String(b.id)))
  const prev = new Map(sessions.value.map((s) => [s.id, s]))
  sessions.value = [
    ...bots.map(
      (b) =>
        prev.get(String(b.id)) || {
          id: String(b.id),
          title: b.name || '新对话',
          at: Date.now(),
          messages: [],
        },
    ),
    // 早期只有本地 id（UUID）的会话后端没有，原样留着，别丢历史
    ...sessions.value.filter((s) => !known.has(s.id)),
  ]
  if (!sessions.value.some((s) => s.id === activeId.value)) {
    activeId.value = sessions.value[0]?.id || ''
  }
}

export async function createSession(title = '新对话') {
  let res
  try {
    res = await api.bots.create(title)
  } catch (err) {
    if (err.status === 401) {
      router.replace('/login')
      return null
    }
    throw err // 调用方展示错误：弹窗里看不到聊天区的 notice
  }
  sessions.value.unshift({ id: String(res.id), title, at: Date.now(), messages: [] })
  activeId.value = sessions.value[0].id
  return res.id
}

export function selectSession(id) {
  activeId.value = id
}

export async function removeSession(id) {
  // shortcut: 只有数字 id 才是后端的 bot；早期 UUID 会话后端没有，只删本地
  if (/^\d+$/.test(id)) {
    try {
      await api.bots.remove(id)
    } catch (err) {
      // 后端已经没有这条了，本地也删掉，否则留个删不掉的条目
      if (err.status !== 404) return fail(err, '删除失败')
      notice.value = '这条 Bot 已经不在了，已从列表移除'
    }
  }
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

  if (!active.value) {
    try {
      await createSession()
    } catch (err) {
      return fail(err, '新建失败')
    }
  }
  const session = active.value // 一定要从数组里取，直接 push 到新对象不会触发响应式
  if (!session) return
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

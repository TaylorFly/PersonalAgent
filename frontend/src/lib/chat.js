// 会话 = 后端的一条 bot（列表来自 /api/bot/list_bots），消息本身还只存 localStorage。
import { computed, ref, watch } from 'vue'
import { api } from '../api'
import router from '../router'

const KEY = 'agent.chat'
let inflight = null // 当前这条流，logout / 重新发送时掐断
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
  inflight?.abort()
  sessions.value = []
  activeId.value = ''
}

// 工具输出可能是整份文件，气泡里只显示开头
const short = (s = '', n = 400) => (s.length > n ? s.slice(0, n) + '…' : s)

function addMessage(session, role, content) {
  session.messages.push({ id: newId(), role, content })
  session.at = Date.now()
  // 返回数组里的元素（响应式代理），直接改原始对象不会触发重新渲染
  return session.messages[session.messages.length - 1]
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

  inflight?.abort()
  inflight = new AbortController()
  pending.value = true
  let reply = null // 收到第一个事件才建气泡，跑工具期间只显示转圈
  const fill = (c) => {
    if (!reply) reply = addMessage(session, 'assistant', c)
    else reply.content = c
  }

  try {
    await api.streamAgent(
      session.id,
      content,
      (ev) => {
        const p = ev.payload
        if (ev.type === 'output') fill(p || '（空回复）')
        else if (ev.type === 'error') fill(`出错了：${p}`)
        else if (ev.type === 'tool_call')
          addMessage(session, 'tool', `→ ${p.tool_name} ${short(p.tool_arguments)}`)
        else if (ev.type === 'tool_resp')
          addMessage(session, 'tool', `← ${p.tool_name} ${short(p.tool_resp)}`)
      },
      inflight.signal,
    )
    notice.value = ''
    if (!reply) fill('（没有返回内容）')
  } catch (err) {
    if (err.name === 'AbortError') return
    if (err.status === 401) router.replace('/login')
    else fill(`出错了：${err.message}`)
  } finally {
    pending.value = false
  }
}

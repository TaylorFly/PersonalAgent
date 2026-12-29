// 会话 = 后端的一条 bot，消息全部来自后端：
//   1) 打开会话时 GET /bot/history
//   2) 一条常驻的 SSE（/bot/stream），用户消息、定时任务的结果都从这里推过来
// 本地不缓存任何东西（只有登录 token 在 localStorage），方便调试后端。
// 发消息只是 POST /bot/send 入队，agent 在服务端队列里跑。
import { computed, ref } from 'vue'
import { api } from '../api'
import router from '../router'

export const sessions = ref([])
export const activeId = ref('')
export const notice = ref('')

export const active = computed(
  () => sessions.value.find((s) => s.id === activeId.value) || null,
)

export const pending = computed(() => !!active.value?.pending)

// 浏览器的调用和常规结果不进入消息区。保留工具报错和最终答复。
function hiddenBrowserStep({ type, browser, payload = '' }) {
  if (!browser) return false
  if (type === 'tool_call') return true
  return type === 'tool_result' && (!payload.startsWith('ERROR:') || payload.startsWith('ERROR: USER_REQUIRED'))
}

const newId = () => crypto.randomUUID()

const streams = new Map() // sessionId -> AbortController

function fail(err, prefix) {
  if (err.status === 401) {
    router.replace('/login')
    return
  }
  notice.value = `${prefix}：${err.message}`
}

// 登录后拉一次 bot 列表；一条 bot 就是一个会话
export async function loadSessions() {
  let bots
  try {
    bots = await api.bots.list()
  } catch (err) {
    fail(err, '加载列表失败')
    return
  }
  sessions.value = (bots || []).map((b) => ({
    id: String(b.id),
    title: b.name || '新对话',
    messages: [],
    lastEventId: 0,
  }))
  if (!sessions.value.some((s) => s.id === activeId.value)) {
    activeId.value = sessions.value[0]?.id || ''
  }
  await loadHistory(activeId.value)
  openStream(active.value)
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
  sessions.value.unshift({
    id: String(res.id),
    title,
    messages: [],
    lastEventId: 0,
  })
  activeId.value = sessions.value[0].id
  openStream(active.value)
  return res.id
}

export async function selectSession(id) {
  activeId.value = id
  await loadHistory(id)
  openStream(active.value)
}

// 还原聊天记录，隐藏的工具事件也要计入 SSE 重连游标。
export async function loadHistory(id) {
  const session = sessions.value.find((s) => String(s.id) === String(id))
  if (!session) return

  let vos
  try {
    vos = await api.bots.history(id)
  } catch (err) {
    return fail(err, '加载历史失败')
  }
  const mark = { tool_call: '→ ', tool_result: '← ' }
  const history = vos || []
  session.lastEventId = history.reduce((max, vo) => Math.max(max, Number(vo.id) || 0), 0)
  session.messages = history.filter((vo) => !hiddenBrowserStep(vo)).map((vo) => ({
    id: newId(),
    eventId: Number(vo.id) || 0,
    role: vo.type === 'user' ? 'user' : vo.type in mark ? 'tool' : 'assistant',
    content: (mark[vo.type] || '') + (vo.payload || '（空）'),
    source: vo.source,
    at: Date.parse(vo.at) || Date.now(),
  }))
}

export async function removeSession(id) {
  closeStream(id)
  try {
    await api.bots.remove(id)
  } catch (err) {
    if (err.status !== 404) return fail(err, '删除失败')
    notice.value = '这条 Bot 已经不在了，已从列表移除'
  }
  sessions.value = sessions.value.filter((s) => s.id !== id)
  if (activeId.value === id) activeId.value = sessions.value[0]?.id || ''
}

export function reset() {
  for (const id of [...streams.keys()]) closeStream(id)
  sessions.value = []
  activeId.value = ''
}

function addMessage(session, role, content, at = Date.now(), source, eventId = 0, optimistic = false) {
  session.messages.push({ id: newId(), eventId, optimistic, role, content, at, source })
  // 返回数组里的元素（响应式代理），直接改原始对象不会触发重新渲染
  return session.messages[session.messages.length - 1]
}

// 一条常驻的事件流。切会话、登出才断；断了重连时带上 after_id，由服务端补齐缺口并去重。
async function openStream(session) {
  if (!session || streams.has(session.id)) return

  const ctrl = new AbortController()
  streams.set(session.id, ctrl)

  try {
    while (!ctrl.signal.aborted) {
      try {
        await api.stream(session.id, (ev) => applyEvent(session, ev), ctrl.signal, {
          afterId: session.lastEventId || 0,
        })
      } catch (err) {
        if (err.name === 'AbortError' || ctrl.signal.aborted) return
        if (err.status === 401) {
          router.replace('/login')
          return
        }
        notice.value = '连接断开，正在重连…'
      }
      session.frame = null
      if (ctrl.signal.aborted) return

      // 后端重启、网关超时都会让流结束，等一会儿再带 lastEventId 重连，服务端自动补齐缺口
      await new Promise((r) => setTimeout(r, 2000))
    }
  } finally {
    streams.delete(session.id)
  }
}

function closeStream(id) {
  const ctrl = streams.get(id)
  if (!ctrl) return
  ctrl.abort()
  streams.delete(id)
}

// 服务端推来的一条事件 -> 界面上的一个气泡。
// 带单调递增 id：客户端也做一次兜底去重，并对本地乐观插入的 user 消息做 id 绑定避免重复渲染。
function applyEvent(session, ev) {
  notice.value = '' // 有事件说明连接是通的，清掉"正在重连"
  const evId = Number(ev.id) || 0
  if (evId > 0) {
    if (evId <= (session.lastEventId || 0)) return
    session.lastEventId = evId
    if (session.messages.some((m) => m.eventId === evId)) return
  }

  const at = Date.parse(ev.at) || Date.now()
  const p = ev.payload || ''

  switch (ev.type) {
    case 'browser_preview': {
      if (!/^\d+\/\d+\/\d+$/.test(p)) return
      const [job, epoch, seq] = p.split('/')
      const previous = session.frame
      if (previous && (BigInt(job) < BigInt(previous.job) ||
        (job === previous.job && (+epoch < +previous.epoch ||
          (epoch === previous.epoch && +seq <= +previous.seq))))) return
      session.pending = true
      session.frame = { job, epoch, seq }
      break
    }
    case 'answer':
      session.frame = null
      addMessage(session, 'assistant', p || '（空回复）', at, ev.source, evId)
      session.pending = false
      break
    case 'error':
      session.frame = null
      addMessage(session, 'assistant', `出错了：${p}`, at, ev.source, evId)
      session.pending = false
      break
    case 'tool_call':
      session.pending = true
      if (p === 'browser_close: {}') session.frame = null
      if (hiddenBrowserStep(ev)) break
      addMessage(session, 'tool', `→ ${p}`, at, ev.source, evId)
      break
    case 'tool_result':
      if (hiddenBrowserStep(ev)) break
      addMessage(session, 'tool', `← ${p}`, at, ev.source, evId)
      break
    case 'user': {
      if (ev.source !== 'cron') {
        const pendingUser = session.messages.find(
          (m) => m.role === 'user' && m.optimistic && !m.eventId,
        )
        if (pendingUser) {
          pendingUser.eventId = evId
          pendingUser.optimistic = false
          pendingUser.at = at
          break
        }
      }
      session.pending = true
      addMessage(session, 'user', p, at, ev.source, evId)
      break
    }
  }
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

  const optimisticMsg = addMessage(session, 'user', content, Date.now(), 'user', 0, true)
  if (session.messages.length === 1) session.title = content.slice(0, 20)
  session.pending = true
  openStream(session) // 第一次发言时保证流是连着的

  try {
    const res = await api.sendMessage(session.id, content)
    if (res?.id && !optimisticMsg.eventId) {
      optimisticMsg.eventId = Number(res.id) || 0
    }
    optimisticMsg.optimistic = false
    notice.value = ''
  } catch (err) {
    optimisticMsg.optimistic = false
    session.pending = false
    if (err.status === 401) router.replace('/login')
    else fail(err, '发送失败')
  }
}

// 停下正在跑的那条（排队中的不动）
export async function stop() {
  if (!active.value) return
  try {
    await api.bots.stop(active.value.id)
  } catch (err) {
    fail(err, '停止失败')
  }
}

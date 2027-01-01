// 后端（gin，:8080）接口的最小封装。开发时由 vite 把 /api 代理过去。

const TOKEN_KEY = 'agent.token'
const NAME_KEY = 'agent.name'

export class ApiError extends Error {
  constructor(status, message) {
    super(message)
    this.status = status
  }
}

export const auth = {
  token: () => localStorage.getItem(TOKEN_KEY) || '',
  name: () => localStorage.getItem(NAME_KEY) || '',
  save(token, name) {
    localStorage.setItem(TOKEN_KEY, token)
    localStorage.setItem(NAME_KEY, name)
  },
  clear() {
    localStorage.removeItem(TOKEN_KEY)
    localStorage.removeItem(NAME_KEY)
  },
}

// 后端返回英文错误，这里只翻译常见的几种
const KNOWN = [
  [/wrong password/i, '密码不正确'],
  [/user not found/i, '账号不存在'],
  [/constraint/i, '账号已存在'],
  [/param error/i, '请检查填写内容'],
  [/无法找到\s*bot/i, 'Bot 不存在或已被删除'],
  [/还没跑完/, '上一条还在跑，等它答完再发'],
]

// 非 2xx 统一成 ApiError，顺便翻译常见错误
async function toApiError(res) {
  const data = await res.json().catch(() => null)
  if (res.status === 401) auth.clear()
  const raw = data?.error || ''
  const known = KNOWN.find(([re]) => re.test(raw))
  if (known) return new ApiError(res.status, known[1])
  if (res.status === 401) return new ApiError(401, '登录已过期，请重新登录')
  return new ApiError(res.status, raw || `请求失败（${res.status}）`)
}

async function request(path, { method = 'GET', body, withAuth = true } = {}) {
  const headers = {}
  if (body) headers['Content-Type'] = 'application/json'
  if (withAuth && auth.token()) headers.Authorization = `Bearer ${auth.token()}`

  let res
  try {
    res = await fetch(`/api${path}`, {
      method,
      headers,
      body: body ? JSON.stringify(body) : undefined,
    })
  } catch {
    throw new ApiError(0, '连不上后端，确认 gin 已启动')
  }

  if (!res.ok) throw await toApiError(res)
  return res.json().catch(() => null)
}

// 发消息 = 入队，立刻返回。agent 在服务端队列里跑，结果走 /stream。
async function sendMessage(botId, prompt) {
  return request(`/bot/${botId}/send`, {
    method: 'POST',
    body: { user_prompt: prompt }, // bot_id 已在路径里，body 只带内容
  })
}

// 订阅一个 bot 的事件流。只订阅、不触发 agent，所以可以一直连着：
// 定时任务、别的标签页发的消息，都会从这里推过来。
// 传入 afterId 时，服务端先订阅再查库补齐并按 ID 去重，
// 保证先 Send 再 Stream 或断线重连都不会丢消息。
async function stream(botId, onEvent, signal, { afterId, onOpen } = {}) {
  const params = new URLSearchParams()
  if (afterId !== undefined && afterId !== null) {
    params.set('after_id', String(afterId))
  }
  const query = params.toString()
  const url = `/api/bot/${botId}/stream${query ? `?${query}` : ''}`
  const headers = { Authorization: `Bearer ${auth.token()}` }

  let res
  try {
    res = await fetch(url, {
      headers,
      signal,
    })
  } catch (err) {
    if (err.name === 'AbortError') throw err
    throw new ApiError(0, '连不上后端，确认 gin 已启动')
  }
  if (!res.ok) throw await toApiError(res)

  onOpen?.()
  const reader = res.body.getReader()
  const decoder = new TextDecoder()
  let buf = ''
  for (;;) {
    const { value, done } = await reader.read()
    if (done) return
    buf += decoder.decode(value, { stream: true })
    // 每个事件以空行结尾；后端每轮都 flush，所以这里能逐条拿到
    let cut
    while ((cut = buf.indexOf('\n\n')) !== -1) {
      const block = buf.slice(0, cut)
      buf = buf.slice(cut + 2)
      // 事件名固定是 resp，真正的类型在 JSON 里（id/type/payload）
      let data = ''
      let eventId = ''
      for (const rawLine of block.split('\n')) {
        const line = rawLine.replace(/\r$/, '')
        if (line.startsWith('id:')) eventId = line.slice(3).trim()
        else if (line.startsWith('data:')) data += (data ? '\n' : '') + line.slice(5)
      }
      if (data.trim()) {
        const ev = JSON.parse(data)
        if (!ev.id && eventId) {
          const parsedId = Number(eventId)
          if (Number.isFinite(parsedId) && parsedId > 0) ev.id = parsedId
        }
        onEvent(ev)
      }
    }
  }
}

export const api = {
  login: (account, password) =>
    request('/user/login', { method: 'POST', withAuth: false, body: { account, password } }),

  register: (account, password) =>
    request('/user/register', {
      method: 'POST',
      withAuth: false,
      body: { account, password, check_password: password },
    }),

  async preview(botId, job, epoch, signal) {
    const response = await fetch(`/api/bot/${botId}/preview/${job}/${epoch}`, {
      signal, cache: 'no-store', headers: { Authorization: `Bearer ${auth.token()}` },
    })
    if (!response.ok || response.headers.get('Content-Type') !== 'image/jpeg') return null
    return response.blob()
  },
  sendMessage,
  stream,
  // 一条 bot 就是一个会话。针对单个 bot 的接口路径里带 bot_id，
  // 后端 middleware 统一校验归属（404 = 不存在或不是你的）
  bots: {
    list: () => request('/bot/list_bots'),
    create: (name) => request('/bot/create', { method: 'POST', body: { bot_name: name } }),
    remove: (id) => request(`/bot/${id}/remove`, { method: 'DELETE' }),
    // 聊天记录（服务端已截断 payload），用于刷新后还原对话
    history: (id) => request(`/bot/${id}/history`),
    stop: (id) => request(`/bot/${id}/stop`, { method: 'POST' }),
  },
  tasks: {
    list: (botId) => request(botId ? `/tasks?bot_id=${encodeURIComponent(botId)}` : '/tasks'),
    create: (body) => request('/tasks', { method: 'POST', body }),
    update: (id, body) => request(`/tasks/${id}`, { method: 'PUT', body }),
    remove: (id) => request(`/tasks/${id}`, { method: 'DELETE' }),
  },
  memories: {
    list: () => request('/memories'),
    create: (kind, content) => request('/memories', { method: 'POST', body: { kind, content } }),
    update: (id, content) => request(`/memories/${id}`, { method: 'PUT', body: { content } }),
    remove: (id) => request(`/memories/${id}`, { method: 'DELETE' }),
    updateSoul: (content) => request('/soul', { method: 'PUT', body: { content } }),
  },
}

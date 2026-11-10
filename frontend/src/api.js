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

// 一次请求 = 跑一轮 agent + 流式回收事件（SSE）。
// 不用 EventSource：它带不了 Authorization 头，而且自动重连会再触发一轮 agent。
async function streamAgent(botId, prompt, onEvent, signal) {
  const url = `/api/bot/stream?bot_id=${encodeURIComponent(botId)}&user_prompt=${encodeURIComponent(prompt)}`
  let res
  try {
    res = await fetch(url, {
      headers: { Authorization: `Bearer ${auth.token()}` },
      signal,
    })
  } catch (err) {
    if (err.name === 'AbortError') throw err
    throw new ApiError(0, '连不上后端，确认 gin 已启动')
  }
  if (!res.ok) throw await toApiError(res)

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
      // 事件名固定是 resp，真正的类型在 JSON 里（type/payload）
      let data = ''
      for (const line of block.split('\n')) {
        if (line.startsWith('data:')) data += (data ? '\n' : '') + line.slice(5)
      }
      if (data.trim()) onEvent(JSON.parse(data))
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

  streamAgent,
  // 一条 bot 就是一个会话；后端删除接口是 GET /bot/remove（沿用现有路由）
  bots: {
    list: () => request('/bot/list_bots'),
    create: (name) => request('/bot/create', { method: 'POST', body: { bot_name: name } }),
    remove: (id) => request(`/bot/remove?bot_id=${encodeURIComponent(id)}`),
    // 聊天记录（服务端已截断 payload），用于刷新后还原对话
    history: (id) => request(`/bot/history?bot_id=${encodeURIComponent(id)}`),
  },
}

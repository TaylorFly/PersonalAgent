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
  return request('/bot/send', {
    method: 'POST',
    body: { bot_id: Number(botId), user_prompt: prompt },
  })
}

// 订阅一个 bot 的事件流。只订阅、不触发 agent，所以可以一直连着：
// 定时任务、别的标签页发的消息，都会从这里推过来。
// 断线期间的事件不补发：重连后由调用方重新拉 /history。
async function stream(botId, onEvent, signal) {
  const url = `/api/bot/stream?bot_id=${encodeURIComponent(botId)}`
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
  if (!res.ok) {
    if (res.status === 401) auth.clear()
    throw await toApiError(res)
  }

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

  sendMessage,
  stream,
  // 一条 bot 就是一个会话；后端删除接口是 GET /bot/remove（沿用现有路由）
  bots: {
    list: () => request('/bot/list_bots'),
    create: (name) => request('/bot/create', { method: 'POST', body: { bot_name: name } }),
    // 删除会话走 DELETE；后端会校验 bot 是否属于当前用户
    remove: (id) => request(`/bot/remove?bot_id=${encodeURIComponent(id)}`, { method: 'DELETE' }),
    // 聊天记录（服务端已截断 payload），用于刷新后还原对话
    history: (id) => request(`/bot/history?bot_id=${encodeURIComponent(id)}`),
    stop: (id) => request(`/bot/stop?bot_id=${encodeURIComponent(id)}`, { method: 'POST' }),
  },
}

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

  const data = await res.json().catch(() => null)

  if (!res.ok) {
    if (res.status === 401) auth.clear()
    const raw = data?.error || ''
    const known = KNOWN.find(([re]) => re.test(raw))
    if (known) throw new ApiError(res.status, known[1])
    if (res.status === 401) throw new ApiError(401, '登录已过期，请重新登录')
    throw new ApiError(res.status, raw || `请求失败（${res.status}）`)
  }
  return data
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

  // 后端还没实现这两个接口，见 README
  sendMessage: (sessionId, content) =>
    request(`/user/chat/sessions/${sessionId}/messages`, { method: 'POST', body: { content } }),

  // 一条 bot 就是一个会话；后端删除接口是 GET /bot/remove（沿用现有路由）
  bots: {
    list: () => request('/bot/list_bots'),
    create: (name) => request('/bot/create', { method: 'POST', body: { bot_name: name } }),
    remove: (id) => request(`/bot/remove?bot_id=${encodeURIComponent(id)}`),
  },
}

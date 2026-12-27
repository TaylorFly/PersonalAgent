import { manual } from './manual.mjs'
import { controls, perform } from './controls.mjs'
import { contextOptions, checkpoint, pageError } from './runtime.mjs'
import http from 'node:http'
import { chromium } from 'playwright-core'

const browser = await chromium.launch({
  headless: false,
  chromiumSandbox: true,
  ignoreDefaultArgs: ['--disable-dev-shm-usage'],
  timeout: 12000,
})
console.error('Chromium ready', browser.version())
let stopping = false
browser.on('disconnected', () => {
  if (!stopping) {
    console.error('browser disconnected')
    process.exit(1)
  }
})
async function shutdown() {
  if (stopping) return
  stopping = true
  setTimeout(() => process.exit(1), 2500).unref()
  await browser.close().catch(() => {})
  process.exit(0)
}
process.once('SIGTERM', shutdown)
let deadline = Date.now() + 20000
const hardStop = Date.now() + 26 * 60000
setInterval(() => {
  if (Date.now() >= Math.min(deadline, hardStop)) shutdown()
}, 500)

let current, busy = false

async function start(id, until, state) {
  deadline = until
  const context = await browser.newContext(contextOptions(process.env, state))
  const s = { id, context, refs: new Map(), lastShot: 0, version: 0 }
  await newPage(s)
  current = s
  return { profileVersion: 1 }
}

async function newPage(s) {
  const page = await s.context.newPage()
  page.setDefaultTimeout(4000)
  page.setDefaultNavigationTimeout(20000)
  Object.assign(s, { page, crashed: false, status: 0, failure: null, lastShot: 0 })
  s.refs.clear()
  page.on('popup', popup => popup.close().catch(() => {}))
  page.on('crash', () => {
    if (page === s.page) {
      s.crashed = true
      console.error('browser renderer crashed')
    }
  })
  page.on('response', response => {
    const request = response.request()
    if (page !== s.page || !request.isNavigationRequest() || response.frame() !== page.mainFrame()) return
    s.status = response.status()
    const headers = response.headers()
    s.failure = s.status >= 400 && headers['content-length'] === '0'
      ? httpFailure(s.status, headers)
      : null
  })
  page.on('framenavigated', frame => {
    if (page === s.page && frame === page.mainFrame()) s.refs.clear()
  })
}

function httpFailure(status, headers) {
  const names = ['server', 'via', 'content-type', 'content-length', 'cf-ray', 'x-twtr-error', 'x-request-id', 'x-transaction-id', 'x-cache', 'retry-after']
  const details = names
    .filter(name => headers[name])
    .map(name => name + '=' + String(headers[name]).replace(/[\r\n]/g, '').slice(0, 120))
  return 'HTTP_' + status + (details.length ? ' (' + details.join(', ') + ')' : '')
}

function clean(raw) {
  const u = new URL(raw)
  return u.origin + u.pathname
}

async function snapshot(s, readOnly = false) {
  const { page } = s
  if (s.failure) return { error: s.failure }
  if (!/^https?:/.test(page.url())) return { error: 'NO_PAGE' }
  const view = await page.evaluate(readOnly => {
    const visible = r => r.bottom > 0 && r.top < innerHeight && r.right > 0 && r.left < innerWidth
    const walker = document.createTreeWalker(document.body || document.documentElement, NodeFilter.SHOW_TEXT)
    const range = document.createRange()
    let text = ''
    const end = performance.now() + 250
    while (walker.nextNode() && text.length < 3000 && performance.now() < end) {
      const node = walker.currentNode
      if (!node.textContent.trim() || !node.parentElement.checkVisibility({ visibilityProperty: true })) continue
      if (readOnly && (node.parentElement.isContentEditable || node.parentElement.closest('input,textarea,select'))) continue
      range.selectNodeContents(node)
      if (visible(range.getBoundingClientRect())) text += node.textContent.trim().slice(0, 3000) + ' '
    }
    return { title: document.title.slice(0, 160), text, end: scrollY + innerHeight >= document.documentElement.scrollHeight - 1 }
  }, readOnly)
  if (readOnly) return { text: [clean(page.url()), view.title, view.text].join('\n') }
  const elements = await controls(s)
  let image
  if (Date.now() - s.lastShot >= 1000) {
    s.lastShot = Date.now()
    const shot = await page.screenshot({ type: 'jpeg', quality: 55, timeout: 1500 }).catch(() => null)
    if (shot && shot.length <= 200 * 1024) image = shot.toString('base64')
  }
  const text = [clean(page.url()), s.status >= 400 ? `HTTP_${s.status} ${view.title}` : view.title, view.end ? '页尾' : '可向下滚动',
    elements, view.text.slice(0, 2200)].join('\n')
  return { text, image, ...await checkpoint(s) }
}

async function action(msg) {
  const { op, value, id, until, state } = msg
  if (op === 'start' && !current && id && until > Date.now()) return start(id, until, state)
  const s = current
  if (!s || s.id !== id || Date.now() >= deadline) throw Error()
  if (op === 'close') {
    current = undefined
    await s.context.close()
    deadline = Date.now() + Math.min(60000, Math.max(0, Number(value))) + 5000
    return {}
  }
  try {
    if (s.crashed || s.page.isClosed()) {
      if (op !== 'open') return { error: pageError(s, {}) }
      await s.page.close().catch(() => {})
      await newPage(s)
    }
    if (op === 'read') return await snapshot(s, true)
    if (op === 'manual') {
      const result = await manual(s, msg.input)
      return s.crashed || s.page.isClosed() ? { error: pageError(s, {}) } : result
    }
    if (op === 'complete') {
      for (const el of s.refs.values()) await el.dispose()
      s.refs.clear()
      const result = await checkpoint(s, 8000)
      if (result.warning) return { error: result.warning }
      return result
    }
    if (op === 'open' || op === 'follow') s.failure = null
    const error = await perform(s, msg)
    if (error) return { error }
    return await snapshot(s)
  } catch (err) {
    return { error: pageError(s, err) }
  }
}

http.createServer(async (req, res) => {
  try {
    const parts = []
    let size = 0
    for await (const part of req) {
      size += part.length
      if (size > 2 * 1024 * 1024 + 8192) throw Error()
      parts.push(part)
    }
    const msg = JSON.parse(Buffer.concat(parts).toString('utf8'))
    if (Date.now() >= deadline) throw Error()
    if (msg.op === 'renew' && current?.id === msg.id && msg.until > Date.now()) {
      deadline = Math.max(deadline, msg.until)
      return res.end('{}')
    }
    if (busy) throw Error()
    busy = true
    try {
      res.end(JSON.stringify(await action(msg)))
    } finally {
      busy = false
    }
  } catch {
    res.writeHead(409).end('{}')
  }
}).listen('/control/browser.sock')

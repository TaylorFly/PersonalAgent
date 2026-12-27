// Hold element handles, not page-supplied selectors. A replaced DOM node invalidates its ref.
export async function controls(s) {
  for (const el of s.refs.values()) await el.dispose()
  s.refs.clear()
  const version = ++s.version
  const nodes = await s.page.evaluateHandle(() => {
    const selector = 'a[href],button,input,textarea,select,[role=button],[role=tab]'
    // Some sites implement controls as clickable text with no button role.
    const visible = []
    for (const el of document.querySelectorAll(selector + ',div,span')) {
      if (!el.matches(selector)) {
        if (el.childElementCount || !el.textContent.trim() || el.textContent.length > 32) continue
        if (el.closest(selector) || getComputedStyle(el).cursor !== 'pointer') continue
      }
      const r = el.getBoundingClientRect()
      if (!r.width || !r.height || r.right <= 0 || r.bottom <= 0 || r.top >= innerHeight || r.left >= innerWidth) continue
      const x = (Math.max(0, r.left) + Math.min(innerWidth, r.right)) / 2
      const y = (Math.max(0, r.top) + Math.min(innerHeight, r.bottom)) / 2
      if (el.contains(document.elementFromPoint(x, y))) visible.push(el)
      if (visible.length === 40) break
    }
    return visible
  })
  const entries = await nodes.getProperties()
  await nodes.dispose()
  const lines = []
  for (const handle of entries.values()) {
    const el = handle.asElement()
    const ref = 'v' + version + ':e' + (s.refs.size + 1)
    s.refs.set(ref, el)
    const label = await el.evaluate(node => {
      const type = node.type || node.getAttribute('role') || node.localName
      const name = node.getAttribute('aria-label') || node.labels?.[0]?.innerText ||
        node.placeholder || node.title || node.name || (node.options ? '' : node.innerText)
      const choices = node.options ? Array.from(node.options, o => o.label).join('|') : ''
      return [type, name, choices].filter(Boolean).join(' ').slice(0, 120)
    })
    lines.push('[' + ref + '] ' + label)
  }
  return lines.join('\n').slice(0, 1500)
}

async function interact(s, op, ref, value) {
  const el = s.refs.get(ref)
  if (!el) return 'STALE_REF'
  const info = await el.evaluate(node => {
    const fields = [node.type, node.autocomplete, node.name, node.id, node.placeholder, node.labels?.[0]?.innerText]
    const secret = /password|passwd|one-time-code|otp|cc-|密码|验证码/i.test(fields.join(' '))
    const submit = node.form && (node.formMethod || node.form.method) !== 'get'
    const risky = /删除|付款|购买|下单|提交|delete|purchase|pay now|place order/i.test(node.innerText)
    return { secret, submit, risky, type: node.type, tag: node.localName, href: node.href }
  })
  if (info.secret || info.risky || (info.submit && (info.type === 'submit' || value === 'Enter'))) {
    return 'USER_REQUIRED'
  }
  switch (op) {
    case 'follow':
      if (info.tag !== 'a' || !/^https?:/.test(info.href)) return 'URL_DENIED'
      await s.page.goto(info.href, { waitUntil: 'domcontentloaded' })
      break
    case 'click':
      await el.click()
      break
    case 'fill':
      if (!['text','search','email','tel','url','number','textarea'].includes(info.type)) return 'USER_REQUIRED'
      await el.fill(value)
      break
    case 'select':
      await el.selectOption({ label: value })
      break
    case 'press':
      if (!['Enter','Tab','Escape','ArrowDown','ArrowUp'].includes(value)) return 'INVALID_KEY'
      await el.press(value)
      break
    default:
      return 'INVALID_ACTION'
  }
}

export async function perform(s, { op, ref, value = '' }) {
  const { page } = s
  switch (op) {
    case 'open':
      if (!/^https?:\/\//i.test(value)) return 'URL_DENIED'
      await page.goto(value, { waitUntil: 'domcontentloaded' })
      break
    case 'scroll':
      await page.evaluate(dy => window.scrollBy({ top: dy, behavior: 'instant' }), value === 'up' ? -610 : 610)
      break
    case 'back':
      if (!await page.goBack({ waitUntil: 'domcontentloaded' })) return 'NO_HISTORY'
      break
    case 'wait':
      await page.getByText(value).first().waitFor({ timeout: 5000 })
      break
    case 'snapshot':
      break
    default: {
      const error = await interact(s, op, ref, value)
      if (error) return error
    }
  }
}

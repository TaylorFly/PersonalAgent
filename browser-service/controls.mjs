// Hold element handles, not page-supplied selectors. A replaced DOM node invalidates its ref.
export async function controls(s) {
  for (const el of s.refs.values()) await el.dispose()
  s.refs.clear()
  const version = ++s.version
  const nodes = await s.page.evaluateHandle(() => {
    const selector = 'a[href],button,input,textarea,select,[role=button],[role=tab],[role=textbox],' +
      '[contenteditable]:not([contenteditable=false]),canvas,[onclick],[tabindex]'
    // Some sites implement controls as clickable text with no button role.
    const visible = []
    for (const el of document.querySelectorAll(selector + ',div,span')) {
      if (!el.matches(selector)) {
        const cursor = getComputedStyle(el).cursor
        if (cursor !== 'text' && (cursor !== 'pointer' || el.closest(selector))) continue
        if (getComputedStyle(el.parentElement).cursor === cursor) continue
      }
      const r = el.getBoundingClientRect()
      if (!r.width || !r.height || r.right <= 0 || r.bottom <= 0 || r.top >= innerHeight || r.left >= innerWidth) continue
      const x = (Math.max(0, r.left) + Math.min(innerWidth, r.right)) / 2
      const y = (Math.max(0, r.top) + Math.min(innerHeight, r.bottom)) / 2
      if (el.contains(document.elementFromPoint(x, y))) visible.push(el)
    }
    return visible
  })
  // Read labels in one round trip, even on pages with many controls.
  const labels = await nodes.evaluate(elements => elements.map(node => {
    const editor = !node.matches('input,textarea') && getComputedStyle(node).cursor === 'text'
    const type = node.isContentEditable ? 'contenteditable' : editor ? 'textbox' :
      node.getAttribute('role') || (node.localName === 'input' ? node.type : node.localName)
    const name = node.getAttribute('aria-label') || node.labels?.[0]?.innerText ||
      node.placeholder || node.title || node.name || (node.options || node.isContentEditable || editor ? '' : node.innerText)
    const choices = node.options ? Array.from(node.options, o => o.label).join('|') : ''
    return [type, name, choices].filter(Boolean).join(' ')
  }))
  const entries = await nodes.getProperties()
  const text = labels.map((label, index) => {
    const ref = 'v' + version + ':e' + (index + 1)
    s.refs.set(ref, entries.get(String(index)).asElement())
    return '[' + ref + '] ' + label
  }).join('\n')

  // 图和文字共用同一组节点，避免再次查询时 DOM 顺序已经变化。
  const overlay = await nodes.evaluateHandle(elements => {
    const canvas = document.createElement('canvas')
    canvas.width = innerWidth
    canvas.height = innerHeight
    canvas.style.cssText = 'all:initial!important;position:fixed!important;inset:0!important;z-index:2147483647!important;pointer-events:none!important'
    const ctx = canvas.getContext('2d')
    ctx.font = 'bold 14px sans-serif'
    ctx.textBaseline = 'middle'
    const rects = elements.map(el => el.getBoundingClientRect())
    const occupied = [...rects]
    const height = 18
    ctx.strokeStyle = '#e11d48'
    for (const r of rects) ctx.strokeRect(r.left, r.top, r.width, r.height)
    rects.forEach((r, index) => {
      const label = String(index + 1)
      const width = Math.ceil(ctx.measureText(label).width) + 6
      const left = Math.max(0, Math.min(r.left, innerWidth - width))
      const top = Math.max(0, Math.min(r.top, innerHeight - height))
      // 优先放在框外，在密集工具栏上直接覆盖左上角会挡住图标。
      const positions = [[left, r.top - height], [left, r.bottom], [r.left - width, top], [r.right, top]]
      const [x, y] = positions.find(([x, y]) =>
        x >= 0 && y >= 0 && x + width <= innerWidth && y + height <= innerHeight &&
        !occupied.some(b => x < b.right && x + width > b.left && y < b.bottom && y + height > b.top)
      ) ?? [left, top]
      occupied.push(new DOMRect(x, y, width, height))
      ctx.fillStyle = '#9f1239'
      ctx.fillRect(x, y, width, height)
      ctx.fillStyle = 'white'
      ctx.fillText(label, x + 3, y + height / 2)
    })
    document.documentElement.append(canvas)
    return canvas
  })
  await nodes.dispose()
  try {
    const shot = await s.page.screenshot({
      type: 'jpeg',
      mask: [s.page.locator('input[type=password],[autocomplete=one-time-code],[autocomplete^="cc-"]')],
    })
    return { text, markedImage: shot.toString('base64') }
  } catch {
    return { text: text + '\n标注截图生成失败，本次仅返回文字。' }
  } finally {
    await overlay.evaluate(canvas => canvas.remove())
    await overlay.dispose()
  }
}

// 自定义编辑器可能把焦点交给另一个节点，实际接收文本的控件也需要检查。
function controlInfo(node = document.activeElement) {
  const fields = [node.type, node.autocomplete, node.name, node.id, node.placeholder, node.labels?.[0]?.innerText]
  const secret = /password|passwd|one-time-code|otp|cc-|密码|验证码/i.test(fields.join(' '))
  const submit = node.form && (node.formMethod || node.form.method) !== 'get'
  const risky = /删除|付款|购买|下单|提交|delete|purchase|pay now|place order/i.test(node.innerText)
  const writable = !node.readOnly && node.getAttribute('aria-readonly') !== 'true' &&
    (node.matches(':read-write,[role=textbox]') || !!node.editContext)
  const text = writable || getComputedStyle(node).cursor === 'text'
  const structured = node instanceof HTMLInputElement && node.selectionStart === null
  return { secret, submit, risky, writable, text, structured, type: node.type, tag: node.localName, href: node.href }
}

async function interact(s, op, ref, value) {
  const el = s.refs.get(ref)
  if (!el) return 'STALE_REF'
  const info = await el.evaluate(controlInfo)
  if (info.secret || (info.risky && !(op === 'fill' && info.text)) || (info.submit && (info.type === 'submit' || value === 'Enter'))) {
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
    case 'fill': {
      // 日期等原生控件不支持文本选区，交给 Playwright 按控件语义赋值。
      if (info.structured || !info.text) {
        try {
          await el.fill(value)
        } catch (err) {
          if (/not an <input>|cannot be filled/.test(err.message)) return 'NOT_EDITABLE'
          throw err
        }
        break
      }
      await el.click()
      const input = await s.page.evaluate(controlInfo)
      if (input.secret) return 'USER_REQUIRED'
      if (!input.writable) return 'NOT_EDITABLE'
      await s.page.keyboard.press('Control+a')
      if (!value) {
        await s.page.keyboard.press('Backspace')
        break
      }
      const handled = await s.page.evaluate(text => {
        const clipboardData = new DataTransfer()
        clipboardData.setData('text/plain', text)
        // 显式声明没有文件，避免编辑器再从系统剪贴板读取资源。
        clipboardData.setData('text/uri-list', '# plain text only')
        return !document.activeElement.dispatchEvent(new ClipboardEvent('paste', {
          clipboardData, bubbles: true, cancelable: true, composed: true,
        }))
      }, value)
      // 合成的 paste 没有浏览器默认插入行为。编辑器接管事件时则不能重复插入。
      if (!handled) await s.page.keyboard.insertText(value)
      await s.page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))))
      break
    }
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

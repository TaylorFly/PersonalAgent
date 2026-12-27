// Only the authenticated operator receives these frames. Never produce a model snapshot here.
export async function manual(s, input) {
  const { page } = s
  const { origin, text, x, y } = input
  const site = () => new URL(page.url()).origin
  if (input.kind === 'navigate') {
    if (!/^https?:\/\//i.test(text)) return { warning: '请输入 HTTP 或 HTTPS 网址' }
    s.failure = null
    try {
      await page.goto(text, { waitUntil: 'domcontentloaded', timeout: 15000 })
    } catch {
      return { warning: '网页加载失败，请检查网址或重试' }
    }
  }
  if (s.failure) return { warning: '网页无可显示的内容，请尝试其他网址' }
  if (!/^https?:/.test(site())) return { origin: '' }
  // A queued event can arrive after a redirect. Drop it and show the new page.
  const kind = input.kind !== 'navigate' && origin === site() ? input.kind : 'frame'
  try {
    switch (kind) {
      case 'frame': break
      case 'down':
        await page.mouse.move(x, y)
        await page.mouse.down()
        break
      case 'move': await page.mouse.move(x, y); break
      case 'up':
        await page.mouse.move(x, y)
        await page.mouse.up()
        break
      case 'scroll': await page.mouse.wheel(0, y); break
      case 'text': await page.keyboard.insertText(text); break
      case 'key': await page.keyboard.press(text); break
      case 'reload': await page.reload({ waitUntil: 'domcontentloaded', timeout: 9000 }); break
      default: return { error: 'INVALID_ACTION' }
    }
  } catch {
    // Never retry an input. Its delivery to the site may have succeeded.
    return { error: s.failure || 'INPUT_INTERRUPTED' }
  }
  if (s.failure) return { error: s.failure }
  const before = site()
  try {
    const image = await page.screenshot({ type: 'jpeg', quality: 60, timeout: 3000 })
    if (before !== site()) return { error: 'FRAME_INTERRUPTED' }
    return { origin: before, image: image.toString('base64') }
  } catch {
    return { error: 'FRAME_INTERRUPTED' }
  }
}

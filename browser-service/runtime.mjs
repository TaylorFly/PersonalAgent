export function contextOptions(env, state) {
  return {
    viewport: { width: 1080, height: 720 },
    acceptDownloads: false, storageState: state,
    locale: env.BROWSER_LOCALE || undefined,
    timezoneId: env.BROWSER_TIMEZONE || undefined,
  }
}

// Playwright's storageState has no timeout. Avoid overlapping exports and
// never commit an incomplete snapshot or one captured before a manual login.
export async function checkpoint(s, timeout = 4000) {
  if (s.exporting) return { warning: 'STATE_BUSY' }
  let timer
  const work = s.context.storageState({ indexedDB: true }).then(state => {
    if (Buffer.byteLength(JSON.stringify(state)) > 2 * 1024 * 1024) return { warning: 'STATE_TOO_LARGE' }
    return { state }
  }).catch(() => ({ warning: 'STATE_UNAVAILABLE' })).finally(() => { s.exporting = null })
  s.exporting = work
  try {
    return await Promise.race([work, new Promise(resolve => {
      timer = setTimeout(() => resolve({ warning: 'STATE_TIMEOUT' }), timeout)
    })])
  } finally {
    clearTimeout(timer)
  }
}

export function pageError(s, err) {
  if (s.crashed) return 'PAGE_CRASHED'
  if (s.page.isClosed()) return 'PAGE_CLOSED'
  if (s.failure) return s.failure
  const network = err.message?.match(/net::(ERR_[A-Z0-9_]+)/)
  return network?.[1] || (err.name === 'TimeoutError' ? 'TIMEOUT' : 'PAGE_CHANGED')
}

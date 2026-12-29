import { useEffect, useRef, useState } from 'react'
import { browserPreview } from '../lib/browserPreview'
import { browserInput } from '../lib/browserInput'
import { auth } from '../api'
import { Button } from './ui/button-clean'
import { Icon } from './Brand'

function BrowserPreview({ botId, frame }) {
  const [image, setImage] = useState(null)
  const [preview] = useState(() => browserPreview(botId, setImage))
  useEffect(() => preview.close, [preview])
  useEffect(() => { preview.load(frame) }, [preview, frame])
  return image ? <img src={image} alt="助手当前浏览的网页" /> :
    <p role="status">{image === null ? '正在加载网页预览…' : '暂时无法获取预览，请稍后重新打开。'}</p>
}

function BrowserControl({ botId, mode, setMode }) {
  const [address, setAddress] = useState('')
  const [frame, setFrame] = useState(null)
  const [status, setStatus] = useState('正在启动浏览器…')
  const send = useRef(null)
  const lastMove = useRef(0)
  const screen = useRef(null)
  const watching = mode === 'agent'

  useEffect(() => {
    if (!window.isSecureContext) {
      setStatus('请通过 HTTPS 或本机地址接管浏览器')
      return
    }
    const protocol = location.protocol === 'https:' ? 'wss:' : 'ws:'
    const socket = new WebSocket(protocol + '//' + location.host + '/api/browser/control')
    const input = browserInput(event => socket.send(JSON.stringify(event)))
    let origin = '', refresh, agent = false
    send.current = (kind, data = {}) => {
      if (agent && kind !== 'frame' && kind !== 'takeover') return
      clearTimeout(refresh)
      if (socket.readyState !== WebSocket.OPEN) return
      input.send({ kind, origin, ...data })
      if (kind === 'takeover') {
        agent = false
        setMode('control')
      }
    }
    function disconnect() {
      clearTimeout(refresh)
      socket.onopen = socket.onmessage = socket.onclose = null
      socket.close()
    }
    socket.onopen = () => socket.send(JSON.stringify({ botId: botId || '0', token: auth.token() }))
    socket.onmessage = ({ data }) => {
      const next = JSON.parse(data)
      if (next.error) {
        setStatus(next.error)
        setFrame(null)
        disconnect()
        return
      }
      if (next.done) {
        if (!botId) return setMode('')
        agent = true
        setMode('agent')
        input.received(origin, true)
        send.current('frame')
        return
      }
      setFrame(next)
      setStatus(next.warning || '')
      origin = next.origin || ''
      clearTimeout(refresh)
      if (input.received(origin) && (next.image || agent)) refresh = setTimeout(() => send.current('frame'), 750)
    }
    socket.onclose = () => {
      disconnect()
      setFrame(null)
      setStatus('连接已断开或超时，请关闭后重新接管')
    }
    return disconnect
  }, [botId, setMode])

  const hasImage = !!frame?.image
  useEffect(() => {
    const el = screen.current
    if (!el || watching) return
    function scroll(event) {
      event.preventDefault()
      send.current('scroll', { y: Math.round(event.deltaY) })
    }
    el.addEventListener('wheel', scroll, { passive: false })
    return () => el.removeEventListener('wheel', scroll)
  }, [hasImage, watching])

  function pointer(event, kind) {
    if (!event.isPrimary || event.button > 0) return
    const el = event.currentTarget
    if (kind === 'down') {
      el.setPointerCapture(event.pointerId)
      el.focus()
    } else if (!el.hasPointerCapture(event.pointerId)) return
    if (kind === 'move') {
      if (event.timeStamp - lastMove.current < 100) return
      lastMove.current = event.timeStamp
    }
    const rect = el.getBoundingClientRect()
    send.current(kind, {
      x: Math.floor((event.clientX - rect.left) * 1080 / rect.width),
      y: Math.floor((event.clientY - rect.top) * 720 / rect.height),
    })
  }

  function key(event) {
    if (event.ctrlKey || event.metaKey || event.nativeEvent.isComposing) return
    const text = event.key
    if (text.length === 1) send.current('text', { text })
    else if (['Enter', 'Tab', 'Backspace', 'Delete', 'ArrowLeft', 'ArrowRight', 'ArrowDown', 'ArrowUp'].includes(text)) {
      send.current('key', { text })
    } else return
    event.preventDefault()
  }

  function navigate(event) {
    event.preventDefault()
    const url = address.trim()
    if (url) send.current('navigate', { text: /^https?:\/\//i.test(url) ? url : 'https://' + url })
  }

  return <>
    {!watching && <form onSubmit={navigate}>
      {hasImage && <Button variant="ghost" aria-label="刷新网页" icon={<Icon name="reload" />} onClick={() => send.current('reload')} />}
      <input aria-label="网址" autoComplete="off" placeholder="输入网址，例如 x.com" value={address} onChange={e => setAddress(e.target.value)} disabled={!frame} />
      <Button type="submit" disabled={!frame || !address.trim()}>打开</Button>
    </form>}
    {hasImage ? <>
      <p>{frame.origin}</p>
      <img ref={screen} src={'data:image/jpeg;base64,' + frame.image} inert={watching} tabIndex={0} alt="Agent 浏览器交互画面" draggable={false}
        onPointerDown={e => pointer(e, 'down')} onPointerMove={e => pointer(e, 'move')}
        onPointerUp={e => pointer(e, 'up')} onPointerCancel={e => pointer(e, 'up')}
        onKeyDown={key} onPaste={e => { e.preventDefault(); send.current('text', { text: e.clipboardData.getData('text') }) }} />
    </> : <p role="status">{status || (watching ? '等待 Agent 打开网页' : '输入网址开始浏览')}</p>}
    {frame && <footer>
      <span>{watching ? '已交还当前页。发消息让 Agent 继续操作，关闭侧栏会结束共享。' : '各 Bot 共用网站登录态，其他标签页也可能保存更改。关闭侧栏不会撤销登录。'}</span>
      <Button onClick={() => send.current(watching ? 'takeover' : 'finish')}>{watching ? '重新接管' : botId ? '完成并交还' : '保存并关闭'}</Button>
    </footer>}
  </>
}

export default function BrowserPanel({ botId, frame, mode, setMode }) {
  return <aside id="browser-panel" className={mode} aria-label="浏览器">
    <header>
      <Icon name="browser" />
      <strong>{mode === 'preview' ? '只读预览' : mode === 'agent' ? 'Agent 操作' : '手动接管'}</strong>
      {mode === 'preview' && <Button onClick={() => setMode('control')}>接管浏览器</Button>}
      <Button variant="ghost" aria-label="关闭浏览器侧栏" icon={<Icon name="close" />} onClick={() => setMode('')} />
    </header>
    {mode === 'preview' ? <BrowserPreview key={frame.job + '/' + frame.epoch} botId={botId} frame={frame} />
      : <BrowserControl botId={botId} mode={mode} setMode={setMode} />}
  </aside>
}

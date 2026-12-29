import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { auth } from '../api'
import { useChat } from '../lib/chat'
import { renderMarkdown } from '../lib/markdown'
import { Brand, Icon } from '../components/Brand'
import BrowserPanel from '../components/BrowserPanel'
import { Button } from '../components/ui/button-clean'
import { TextField } from '../components/ui/text-field-clean'
import { MessageActions } from '../components/ui/message-actions-clean'
import { ThinkingLoader } from '../components/ui/thinking-loader-clean'
import { ToolCallCard } from '../components/ui/tool-call-card-clean'

const ideas = ['解释 agent.go 里的工具循环', '统计仓库里各种文件的行数', '跑 go test 并总结失败用例']
const date = new Intl.DateTimeFormat('zh-CN', { dateStyle: 'short', timeStyle: 'short' })

function Messages({ messages, pending }) {
  const lastAnswer = messages.findLast(m => m.type === 'answer')
  const running = pending && messages.at(-1)?.type === 'tool_call' && messages.at(-1).result === undefined
  return <div className="messages" aria-live="polite">
    {messages.map((m, index) => {
      const time = <time dateTime={new Date(m.at).toISOString()}>{date.format(m.at)}</time>
      if (m.type === 'user') return <article key={index} className="user">
        {m.source === 'cron' && <small>定时任务</small>}
        <p>{m.content}</p>{m.failed && <span role="alert">未发送 · </span>}{time}
      </article>
      if (m.type === 'tool_call' || m.type === 'tool_result') {
        const error = m.result?.startsWith('ERROR:')
        if (m.result === undefined && !(running && index === messages.length - 1)) {
          return <details key={index}><summary>{m.name} · 暂无结果</summary><pre>{m.args}</pre></details>
        }
        return <ToolCallCard key={index} name={m.name} args={m.args} startedAt={m.at} duration={m.duration}
          status={error ? 'error' : m.result === undefined ? 'running' : 'success'}
          error={error ? m.result : undefined} result={error ? undefined : m.result} />
      }
      if (m.type === 'error') return <div key={index} role="alert">{m.content}</div>
      return <article key={index} data-ui-message="" className="answer">
        <img width="28" height="28" src="/favicon.svg" alt="Agent" />
        <div>
          <div className="md" dangerouslySetInnerHTML={{ __html: renderMarkdown(m.content || '（空回复）') }} />
          <div className="meta">{m === lastAnswer && time}<MessageActions text={m.content} actions={['copy']} label="消息操作" /></div>
        </div>
      </article>
    })}
    {pending && !running && <ThinkingLoader variant="plain" phases={['正在处理']} />}
  </div>
}

export default function ChatView() {
  const { sessions, active, loading, creating, notice, select, create, remove, send, stop } = useChat()
  const [mode, setMode] = useState('')
  const [open, setOpen] = useState(false)
  const [nameError, setNameError] = useState('')
  const [text, setText] = useState('')
  const dialog = useRef(null)
  const scroll = useRef(null)
  const messages = active?.messages || []
  const pending = active?.pending
  const disabled = loading || creating || pending

  useEffect(() => {
    function esc(e) {
      if (e.key !== 'Escape' || dialog.current.open) return
      if (open) setOpen(false)
      else if (mode === 'preview' || e.target.closest?.('#browser-panel')) setMode('')
    }
    window.addEventListener('keydown', esc)
    return () => window.removeEventListener('keydown', esc)
  }, [open, mode])

  useLayoutEffect(() => {
    scroll.current.scrollTop = scroll.current.scrollHeight
  }, [active, messages.length, pending])

  useEffect(() => {
    if (mode === 'preview' && !active?.frame) setMode('')
  }, [active?.frame, mode])

  async function confirmNew(e) {
    e.preventDefault()
    const name = new FormData(e.currentTarget).get('name').trim()
    if (!name) return setNameError('请输入名称')
    try {
      await create(name)
      setMode('')
      setOpen(false)
      setText('')
      dialog.current.close()
    } catch (err) {
      setNameError(err.message)
    }
  }

  function submit(value) {
    if (disabled || !value.trim()) return
    if (!active) setMode('')
    send(value.trim())
    setText('')
  }

  return <div className="workspace">
    <aside className={'sidebar' + (open ? ' open' : '')}>
      <Brand />
      <Button size="lg" icon={<Icon name="plus" />} disabled={loading || creating} onClick={() => {
        setNameError('')
        dialog.current.querySelector('form').reset()
        dialog.current.showModal()
      }}>新对话</Button>
      <small>我的对话</small>
      <nav aria-label="会话列表">
        {sessions.map(chat => <div key={chat.id} className={active === chat ? 'selected' : ''}>
          <button className="pick" title={chat.title} aria-current={active === chat} onClick={() => {
            if (active !== chat) {
              select(chat)
              setMode('')
              setText('')
            }
            setOpen(false)
          }}><Icon name="chat" /><span>{chat.title}</span></button>
          <Button variant="ghost" size="sm" aria-label={'删除 ' + chat.title} icon={<Icon name="delete" />} onClick={() => {
            if (!confirm('确定删除「' + chat.title + '」及其聊天记录？')) return
            if (active === chat) setMode('')
            remove(chat)
          }} />
        </div>)}
      </nav>
      <footer><Icon name="user" /><span>{auth.name()}</span>
        <Button variant="ghost" aria-label="退出登录" title="退出登录" icon={<Icon name="logout" />}
          onClick={() => { auth.clear(); location.replace('/login') }} />
      </footer>
    </aside>
    {open && <button className="scrim" aria-label="收起侧栏" onClick={() => setOpen(false)} />}
    <main id="main">
      <header>
        <button className="menu" aria-label="打开侧栏" aria-expanded={open} onClick={() => setOpen(true)}><Icon name="menu" /></button>
        <h1>{active?.title || '新对话'}</h1>
        {!mode && active?.frame && <Button variant="ghost" onClick={() => setMode('preview')}>查看浏览器</Button>}
        {!mode && <Button variant="secondary" disabled={loading} icon={<Icon name="browser" />} onClick={() => setMode('control')}>接管浏览器</Button>}
      </header>
      <div className="scroll" ref={scroll}>
        {loading ? <p role="status">正在加载对话…</p> : messages.length ?
          <Messages key={active.id} messages={messages} pending={pending} /> :
          <section className="welcome">
            <img src="/favicon.svg" alt="" width="46" height="46" />
            <h2>今天想做什么？</h2>
            {ideas.map(idea => <button key={idea} disabled={disabled} onClick={() => submit(idea)}>{idea}<Icon name="arrow" /></button>)}
          </section>}
      </div>
      <div className="dock">
        {(notice || active?.disconnected) && <p role="alert">{notice || '连接断开，正在重连…'}</p>}
        <form className="composer" onSubmit={e => { e.preventDefault(); submit(text) }}>
          <textarea aria-label="输入消息" rows={1} placeholder="给 Agent 发送消息…" value={text} disabled={!!disabled}
            onChange={e => setText(e.target.value)}
            onKeyDown={e => {
              if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
                e.preventDefault()
                submit(text)
              }
            }} />
          {pending ? <Button key="stop" size="lg" aria-label="停止" onClick={stop} icon={<span className="stop" />} />
            : <Button key="send" size="lg" type="submit" disabled={disabled || !text.trim()} aria-label="发送" icon={<Icon name="up" />} />}
        </form>
      </div>
    </main>
    {mode && (mode !== 'preview' || active?.frame) && <BrowserPanel key={active?.id} botId={active?.id} mode={mode} setMode={setMode} frame={active?.frame} />}
    <dialog ref={dialog} aria-labelledby="dialog-title">
      <form onSubmit={confirmNew}>
        <h2 id="dialog-title">新建对话</h2>
        <TextField name="name" required maxLength={64} label="Bot 名称" autoComplete="off" placeholder="例如：Go 助手" error={nameError} />
        <div>
          <Button variant="secondary" disabled={creating} onClick={() => dialog.current.close()}>取消</Button>
          <Button type="submit" loading={creating}>创建</Button>
        </div>
      </form>
    </dialog>
  </div>
}

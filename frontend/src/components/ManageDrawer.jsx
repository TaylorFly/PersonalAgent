import { useCallback, useEffect, useState } from 'react'
import { api } from '../api'
import { Button } from './ui/button-clean'
import { Icon } from './Brand'

const dateFmt = new Intl.DateTimeFormat('zh-CN', { dateStyle: 'short', timeStyle: 'short' })

function toSchedulePayload(mode, value) {
  const v = value.trim()
  if (!v) return {}
  if (mode === 'at') {
    const parsed = new Date(v)
    if (Number.isNaN(parsed.getTime())) throw new Error('请选择有效的日期时间')
    return { at: parsed.toISOString() }
  }
  return { [mode]: v }
}

function taskStatus(task) {
  if (task.enabled) return { label: '启用', tone: 'active' }
  if (!task.cron && Date.parse(task.next_run_at) <= Date.now()) return { label: '已结束', tone: 'muted' }
  return { label: '已暂停', tone: 'muted' }
}

function TasksTab({ sessions, activeId, refreshKey, onError }) {
  const [tasks, setTasks] = useState([])
  const [loading, setLoading] = useState(true)
  const [scope, setScope] = useState('all')
  const [adding, setAdding] = useState(false)
  const [busyId, setBusyId] = useState(0)

  const [botId, setBotId] = useState(activeId || sessions[0]?.id || '')
  const [prompt, setPrompt] = useState('')
  const [schedMode, setSchedMode] = useState('delay')
  const [schedVal, setSchedVal] = useState('30m')

  const [editId, setEditId] = useState(0)
  const [editPrompt, setEditPrompt] = useState('')
  const [editMode, setEditMode] = useState('keep')
  const [editVal, setEditVal] = useState('')

  useEffect(() => {
    if (activeId) setBotId(activeId)
    else if (!botId && sessions[0]?.id) setBotId(sessions[0].id)
  }, [activeId, sessions, botId])

  useEffect(() => {
    if (!activeId && scope === 'current') setScope('all')
  }, [activeId, scope])

  const load = useCallback(async () => {
    setLoading(true)
    onError('')
    try {
      const list = await api.tasks.list(scope === 'current' && activeId ? activeId : '')
      setTasks(list || [])
    } catch (e) {
      if (e.status === 401) return location.replace('/login')
      onError(e.message)
    } finally {
      setLoading(false)
    }
  }, [scope, activeId, onError])

  useEffect(() => { load() }, [load, refreshKey])

  const botTitles = new Map(sessions.map(s => [String(s.id), s.title]))

  async function handleCreate(e) {
    e.preventDefault()
    onError('')
    const targetBot = Number(botId)
    if (!targetBot) return onError('请先新建一个对话，再创建定时提醒')
    try {
      const sched = toSchedulePayload(schedMode, schedVal)
      setBusyId(-1)
      await api.tasks.create({ bot_id: targetBot, prompt: prompt.trim(), ...sched })
      setPrompt('')
      setAdding(false)
      await load()
    } catch (err) {
      if (err.status === 401) return location.replace('/login')
      onError(err.message)
    } finally {
      setBusyId(0)
    }
  }

  async function toggleEnabled(task) {
    onError('')
    setBusyId(task.id)
    try {
      await api.tasks.update(task.id, { enabled: !task.enabled })
      await load()
    } catch (err) {
      if (err.status === 401) return location.replace('/login')
      onError(err.message)
    } finally {
      setBusyId(0)
    }
  }

  function startEdit(task) {
    setEditId(task.id)
    setEditPrompt(task.prompt)
    setEditMode(task.cron ? 'cron' : 'keep')
    setEditVal(task.cron || '')
    onError('')
  }

  async function saveEdit(e, task) {
    e.preventDefault()
    onError('')
    setBusyId(task.id)
    try {
      const body = { prompt: editPrompt.trim() }
      if (editMode !== 'keep' && editVal.trim()) {
        Object.assign(body, toSchedulePayload(editMode, editVal))
      }
      await api.tasks.update(task.id, body)
      setEditId(0)
      await load()
    } catch (err) {
      if (err.status === 401) return location.replace('/login')
      onError(err.message)
    } finally {
      setBusyId(0)
    }
  }

  async function removeTask(task) {
    if (!confirm(`确定删除提醒 #${task.id}？`)) return
    onError('')
    setBusyId(task.id)
    try {
      await api.tasks.remove(task.id)
      await load()
    } catch (err) {
      if (err.status === 401) return location.replace('/login')
      onError(err.message)
    } finally {
      setBusyId(0)
    }
  }

  return <>
    <div className="drawer-bar">
      <div className="drawer-pills">
        <button type="button" className={scope === 'all' ? 'active' : ''} onClick={() => setScope('all')}>全部对话</button>
        {activeId && <button type="button" className={scope === 'current' ? 'active' : ''} onClick={() => setScope('current')}>当前对话</button>}
      </div>
      <Button size="sm" variant={adding ? 'ghost' : 'primary'} icon={adding ? null : <Icon name="plus" />} onClick={() => setAdding(!adding)}>
        {adding ? '收起' : '新建提醒'}
      </Button>
    </div>

    {adding && <form className="drawer-form" onSubmit={handleCreate}>
      <label>
        <span>触发对话</span>
        <select value={botId} onChange={e => setBotId(e.target.value)} disabled={!sessions.length}>
          {sessions.length ? sessions.map(s => <option key={s.id} value={s.id}>{s.title}</option>)
            : <option value="">请先创建对话</option>}
        </select>
      </label>
      <label>
        <span>提醒内容</span>
        <textarea rows={2} required placeholder="到点要执行或提醒的内容，例如：每天早上汇总今日日程" value={prompt} onChange={e => setPrompt(e.target.value)} />
      </label>
      <div className="drawer-row">
        <select aria-label="时间类型" value={schedMode} onChange={e => {
          const next = e.target.value
          setSchedMode(next)
          setSchedVal(next === 'delay' ? '30m' : next === 'cron' ? '0 9 * * *' : '')
        }}>
          <option value="delay">延迟</option>
          <option value="at">定点</option>
          <option value="cron">周期 (Cron)</option>
        </select>
        <input
          type={schedMode === 'at' ? 'datetime-local' : 'text'}
          required
          aria-label="触发时间"
          placeholder={schedMode === 'delay' ? '例如 30m / 2h' : '例如 0 9 * * *'}
          value={schedVal}
          onChange={e => setSchedVal(e.target.value)}
        />
      </div>
      <div className="drawer-actions">
        <Button size="sm" variant="ghost" onClick={() => setAdding(false)}>取消</Button>
        <Button size="sm" type="submit" loading={busyId === -1} disabled={!sessions.length || !prompt.trim() || !schedVal.trim()}>创建</Button>
      </div>
    </form>}

    {loading ? <p role="status">正在加载定时任务…</p> : !tasks.length ? (
      <p role="status">暂无定时任务。可以直接在对话里说「30 分钟后提醒我…」或点上方新建。</p>
    ) : <div className="drawer-list">
      {tasks.map(task => {
        const status = taskStatus(task)
        const editing = editId === task.id
        const busy = busyId === task.id
        return <article key={task.id} className="drawer-card">
          <div className="drawer-tags">
            <span className={'tag ' + status.tone}>{status.label}</span>
            <span className="tag">{task.cron ? `周期 ${task.cron}` : '一次性'}</span>
            <span className="tag">{botTitles.get(String(task.bot_id)) || `对话 #${task.bot_id}`}</span>
          </div>
          {editing ? <form className="drawer-inline-form" onSubmit={e => saveEdit(e, task)}>
            <textarea rows={2} required value={editPrompt} onChange={e => setEditPrompt(e.target.value)} />
            <div className="drawer-row">
              <select aria-label="修改时间类型" value={editMode} onChange={e => { setEditMode(e.target.value); setEditVal(e.target.value === 'cron' ? (task.cron || '0 9 * * *') : '') }}>
                <option value="keep">不改时间</option>
                <option value="delay">改延迟</option>
                <option value="at">改定点</option>
                <option value="cron">改周期</option>
              </select>
              {editMode !== 'keep' && <input
                type={editMode === 'at' ? 'datetime-local' : 'text'}
                required
                placeholder={editMode === 'delay' ? '30m / 2h' : '0 9 * * *'}
                value={editVal}
                onChange={e => setEditVal(e.target.value)}
              />}
            </div>
            <div className="drawer-actions">
              <Button size="sm" variant="ghost" onClick={() => setEditId(0)}>取消</Button>
              <Button size="sm" type="submit" loading={busy} disabled={!editPrompt.trim()}>保存</Button>
            </div>
          </form> : <>
            <p className="drawer-text">{task.prompt}</p>
            <div className="drawer-card-foot">
              <time>下次：{dateFmt.format(Date.parse(task.next_run_at))}</time>
              <div className="drawer-actions">
                <Button size="sm" variant="ghost" disabled={busy} onClick={() => toggleEnabled(task)}>
                  {task.enabled ? '暂停' : '启用'}
                </Button>
                <Button size="sm" variant="ghost" aria-label="编辑提醒" icon={<Icon name="edit" />} disabled={busy} onClick={() => startEdit(task)} />
                <Button size="sm" variant="ghost" aria-label="删除提醒" icon={<Icon name="delete" />} disabled={busy} onClick={() => removeTask(task)} />
              </div>
            </div>
          </>}
        </article>
      })}
    </div>}
  </>
}

function MemoriesTab({ refreshKey, onError }) {
  const [data, setData] = useState({ soul: '', default_soul: '', is_custom_soul: false, items: [] })
  const [loading, setLoading] = useState(true)
  const [filter, setFilter] = useState('all')
  const [busyKey, setBusyKey] = useState('')

  const [editingSoul, setEditingSoul] = useState(false)
  const [soulDraft, setSoulDraft] = useState('')

  const [newKind, setNewKind] = useState('user')
  const [newContent, setNewContent] = useState('')

  const [editId, setEditId] = useState(0)
  const [editContent, setEditContent] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    onError('')
    try {
      const res = await api.memories.list()
      setData(res || { soul: '', default_soul: '', is_custom_soul: false, items: [] })
    } catch (e) {
      if (e.status === 401) return location.replace('/login')
      onError(e.message)
    } finally {
      setLoading(false)
    }
  }, [onError])

  useEffect(() => { load() }, [load, refreshKey])

  async function saveSoul(content) {
    onError('')
    setBusyKey('soul')
    try {
      const res = await api.memories.updateSoul(content)
      setData(d => ({ ...d, soul: res.soul, is_custom_soul: res.is_custom_soul }))
      setEditingSoul(false)
    } catch (e) {
      if (e.status === 401) return location.replace('/login')
      onError(e.message)
    } finally {
      setBusyKey('')
    }
  }

  async function addItem(e) {
    e.preventDefault()
    if (!newContent.trim()) return
    onError('')
    setBusyKey('add')
    try {
      await api.memories.create(newKind, newContent.trim())
      setNewContent('')
      await load()
    } catch (err) {
      if (err.status === 401) return location.replace('/login')
      onError(err.message)
    } finally {
      setBusyKey('')
    }
  }

  async function saveItem(e, id) {
    e.preventDefault()
    if (!editContent.trim()) return
    onError('')
    setBusyKey('item-' + id)
    try {
      await api.memories.update(id, editContent.trim())
      setEditId(0)
      await load()
    } catch (err) {
      if (err.status === 401) return location.replace('/login')
      onError(err.message)
    } finally {
      setBusyKey('')
    }
  }

  async function removeItem(id) {
    if (!confirm(`确定删除记忆 #${id}？`)) return
    onError('')
    setBusyKey('item-' + id)
    try {
      await api.memories.remove(id)
      await load()
    } catch (err) {
      if (err.status === 401) return location.replace('/login')
      onError(err.message)
    } finally {
      setBusyKey('')
    }
  }

  const items = data.items || []
  const userCount = items.filter(i => i.kind === 'user').length
  const memCount = items.filter(i => i.kind === 'memory').length
  const visible = filter === 'all' ? items : items.filter(i => i.kind === filter)

  return <>
    <section className="drawer-card soul-card">
      <div className="drawer-card-foot">
        <div className="drawer-tags">
          <strong>助手人格 (SOUL)</strong>
          <span className={'tag ' + (data.is_custom_soul ? 'active' : 'muted')}>{data.is_custom_soul ? '自定义' : '默认'}</span>
        </div>
        {!editingSoul && <Button size="sm" variant="ghost" icon={<Icon name="edit" />} onClick={() => { setSoulDraft(data.soul); setEditingSoul(true) }}>编辑</Button>}
      </div>
      {editingSoul ? <form className="drawer-inline-form" onSubmit={e => { e.preventDefault(); saveSoul(soulDraft) }}>
        <textarea rows={5} value={soulDraft} onChange={e => setSoulDraft(e.target.value)} placeholder="定义助手的语气、风格与原则…" />
        <div className="drawer-actions">
          {data.is_custom_soul && <Button size="sm" variant="ghost" disabled={busyKey === 'soul'} onClick={() => saveSoul('')}>恢复默认</Button>}
          <Button size="sm" variant="ghost" onClick={() => setEditingSoul(false)}>取消</Button>
          <Button size="sm" type="submit" loading={busyKey === 'soul'} disabled={!soulDraft.trim()}>保存</Button>
        </div>
      </form> : <p className="drawer-text clamp">{data.soul}</p>}
    </section>

    <form className="drawer-form" onSubmit={addItem}>
      <div className="drawer-row">
        <select aria-label="记忆分类" value={newKind} onChange={e => setNewKind(e.target.value)}>
          <option value="user">用户画像</option>
          <option value="memory">助手笔记</option>
        </select>
        <input placeholder="手动新增一条长期记忆…" value={newContent} onChange={e => setNewContent(e.target.value)} />
        <Button size="sm" type="submit" loading={busyKey === 'add'} disabled={!newContent.trim()}>添加</Button>
      </div>
    </form>

    <div className="drawer-bar">
      <div className="drawer-pills">
        <button type="button" className={filter === 'all' ? 'active' : ''} onClick={() => setFilter('all')}>全部 ({items.length})</button>
        <button type="button" className={filter === 'user' ? 'active' : ''} onClick={() => setFilter('user')}>用户画像 ({userCount})</button>
        <button type="button" className={filter === 'memory' ? 'active' : ''} onClick={() => setFilter('memory')}>助手笔记 ({memCount})</button>
      </div>
    </div>

    {loading ? <p role="status">正在加载长期记忆…</p> : !visible.length ? (
      <p role="status">暂无记忆条目。聊天时助手会自动提炼，也可以手动添加或直接说「记住…」。</p>
    ) : <div className="drawer-list">
      {visible.map(item => {
        const editing = editId === item.id
        const busy = busyKey === 'item-' + item.id
        return <article key={item.id} className="drawer-card">
          <div className="drawer-tags">
            <span className="tag">#{item.id}</span>
            <span className="tag">{item.kind === 'user' ? '用户画像' : '助手笔记'}</span>
          </div>
          {editing ? <form className="drawer-inline-form" onSubmit={e => saveItem(e, item.id)}>
            <textarea rows={2} required value={editContent} onChange={e => setEditContent(e.target.value)} />
            <div className="drawer-actions">
              <Button size="sm" variant="ghost" onClick={() => setEditId(0)}>取消</Button>
              <Button size="sm" type="submit" loading={busy} disabled={!editContent.trim()}>保存</Button>
            </div>
          </form> : <>
            <p className="drawer-text">{item.content}</p>
            <div className="drawer-card-foot">
              <time>{item.updated_at ? dateFmt.format(Date.parse(item.updated_at)) : ''}</time>
              <div className="drawer-actions">
                <Button size="sm" variant="ghost" aria-label="编辑记忆" icon={<Icon name="edit" />} disabled={busy} onClick={() => { setEditId(item.id); setEditContent(item.content); onError('') }} />
                <Button size="sm" variant="ghost" aria-label="删除记忆" icon={<Icon name="delete" />} disabled={busy} onClick={() => removeItem(item.id)} />
              </div>
            </div>
          </>}
        </article>
      })}
    </div>}
  </>
}

export default function ManageDrawer({ tab, setTab, onClose, sessions, activeId }) {
  const [error, setError] = useState('')
  const [refreshKey, setRefreshKey] = useState(0)

  function switchTab(next) {
    setError('')
    setTab(next)
  }

  return <>
    <button type="button" className="drawer-scrim" aria-label="关闭管理抽屉" onClick={onClose} />
    <aside id="manage-drawer" role="dialog" aria-label="定时任务与长期记忆">
      <header>
        <div className="drawer-tabs" role="tablist">
          <button type="button" role="tab" aria-selected={tab === 'tasks'} className={tab === 'tasks' ? 'active' : ''} onClick={() => switchTab('tasks')}>
            <Icon name="clock" /><span>定时任务</span>
          </button>
          <button type="button" role="tab" aria-selected={tab === 'memories'} className={tab === 'memories' ? 'active' : ''} onClick={() => switchTab('memories')}>
            <Icon name="memory" /><span>长期记忆</span>
          </button>
        </div>
        <Button variant="ghost" size="sm" aria-label="刷新" icon={<Icon name="reload" />} onClick={() => setRefreshKey(k => k + 1)} />
        <Button variant="ghost" size="sm" aria-label="关闭" icon={<Icon name="close" />} onClick={onClose} />
      </header>
      <div className="drawer-body">
        {error && <p role="alert">{error}</p>}
        {tab === 'tasks'
          ? <TasksTab sessions={sessions} activeId={activeId} refreshKey={refreshKey} onError={setError} />
          : <MemoriesTab refreshKey={refreshKey} onError={setError} />}
      </div>
    </aside>
  </>
}

import { useState } from 'react'
import { Brand, Icon } from '../components/Brand'
import { TextField } from '../components/ui/text-field-clean'
import { Button } from '../components/ui/button-clean'
import { api, auth } from '../api'

export default function AuthView({ register }) {
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function submit(event) {
    event.preventDefault()
    if (busy) return
    const form = new FormData(event.currentTarget)
    const account = form.get('account').trim()
    const password = form.get('password')
    if (!account || !password) return setError('请填写账号和密码')
    if (register) {
      if (!/^[A-Za-z0-9_]{3,32}$/.test(account)) return setError('账号需为 3–32 位字母、数字或下划线')
      if (password.length < 8) return setError('密码至少 8 位')
      if (password !== form.get('confirm')) return setError('两次密码不一致')
    }
    setBusy(true)
    setError('')
    try {
      if (register) await api.register(account, password)
      const { token } = await api.login(account, password)
      auth.save(token, account)
      const next = new URLSearchParams(location.search).get('next') || ''
      location.replace(/^\/chat(?:[?#]|$)/.test(next) ? next : '/chat')
    } catch (err) {
      setError(err.message)
      setBusy(false)
    }
  }

  return <main className="auth" id="main">
    <section>
      <Brand />
      <form onSubmit={submit}>
        <h1>{register ? '创建账号' : '欢迎回来'}</h1>
        <p>{register ? '注册后即可进入你的私有工作台' : '登录你的 Agent 私有工作台'}</p>
        <TextField name="account" label="账号" size="lg" autoComplete="username" required
          placeholder={register ? '3–32 位字母、数字或下划线' : '请输入账号'} prefix={<Icon name="user" />} />
        <TextField name="password" label="密码" type="password" size="lg" required
          autoComplete={register ? 'new-password' : 'current-password'}
          placeholder={register ? '至少 8 位' : '请输入密码'} prefix={<Icon name="lock" />} />
        {register && <TextField name="confirm" label="确认密码" type="password" size="lg" required
          autoComplete="new-password" placeholder="再次输入密码" prefix={<Icon name="lock" />} />}
        {error && <div role="alert">{error}</div>}
        <Button type="submit" size="lg" loading={busy} iconRight={<Icon name="arrow" />}>{register ? '注册并登录' : '登录'}</Button>
        <div className="switch">{register ? '已有账号？' : '还没有账号？'} <a href={(register ? '/login' : '/register') + location.search}>{register ? '返回登录' : '立即注册'}</a></div>
      </form>
    </section>
    <div className="landscape" />
  </main>
}

import { createRoot } from 'react-dom/client'
import { lazy, Suspense } from 'react'
import { auth } from './api'
import AuthView from './views/AuthView'
import './styles/base.css'

const ChatView = lazy(() => import('./views/ChatView'))
const signedIn = !!auth.token()
const register = location.pathname === '/register'
if (signedIn && location.pathname !== '/chat') history.replaceState(null, '', '/chat')
if (!signedIn && !register && location.pathname !== '/login') {
  const next = location.pathname === '/chat' ? location.pathname + location.search + location.hash : '/chat'
  history.replaceState(null, '', '/login?next=' + encodeURIComponent(next))
}
createRoot(document.getElementById('app')).render(signedIn
  ? <Suspense fallback={<p role="status">正在打开工作台…</p>}><ChatView /></Suspense>
  : <AuthView register={register} />)

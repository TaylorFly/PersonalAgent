import { useState } from 'react'
import { Button } from './ui/button-clean'

const paths = {
  moon: 'M20 15A9 9 0 0 1 9 4a9 9 0 1 0 11 11Z',
  sun: 'M16 12a4 4 0 1 1-8 0 4 4 0 1 1 8 0M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5',
  user: 'M16 8a4 4 0 1 1-8 0 4 4 0 1 1 8 0M5 20a7 6 0 0 1 14 0',
  lock: 'M6 10h12q2 0 2 2v7q0 2-2 2H6q-2 0-2-2v-7q0-2 2-2M8 10V7a4 4 0 0 1 8 0v3m-4 5v2',
  arrow: 'M4 12h16m-6-6 6 6-6 6',
  up: 'M12 20V4m-7 7 7-7 7 7',
  plus: 'M5 12h14M12 5v14',
  close: 'M6 6l12 12M6 18 18 6',
  menu: 'M3 6h18M3 12h18M3 18h18',
  chat: 'M6 4h12q3 0 3 3v8q0 3-3 3h-8l-6 3v-4q-1-1-1-3V7q0-3 3-3Z',
  browser: 'M5 4h14q2 0 2 2v12q0 2-2 2H5q-2 0-2-2V6q0-2 2-2M3 9h18M7 6.5h.1m3 0h.1',
  terminal: 'M4 17l6-5-6-5m8 11h8',
  clock: 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18Zm0-13v4l3 2',
  memory: 'M5 4h14q1 0 1 1v14q0 1-1 1H5q-1 0-1-1V5q0-1 1-1Zm3 5h8m-8 4h8m-8 4h5',
  edit: 'M16.5 3.5a2.1 2.1 0 0 1 3 3L8 18l-4 1 1-4Z',
  search: 'M11 19a8 8 0 1 0 0-16 8 8 0 0 0 0 16Zm10 2-4.3-4.3',
  logout: 'M10 4H4v16h6M9 12h12m-5-5 5 5-5 5',
  reload: 'M20 11a8 8 0 1 0-2 6M20 5v6h-6',
  delete: 'M3 6h18M9 6V3h6v3M6 6l1 15h10l1-15m-8 4v7m4-7v7',
}

export function Icon({ name }) {
  return <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d={paths[name]} /></svg>
}

export function Brand({ onHome }) {
  const [dark, setDark] = useState(document.documentElement.dataset.theme === 'dark')
  function toggle() {
    const theme = dark ? 'light' : 'dark'
    document.documentElement.dataset.theme = theme
    localStorage.setItem('agent.theme', theme)
    setDark(!dark)
  }
  const label = dark ? '切换到浅色模式' : '切换到深色模式'
  return <div className="brand">
    {onHome ? (
      <button type="button" className="brand-home" onClick={onHome} title="返回首页概览">
        <img src="/favicon.svg" alt="" width="32" height="32" />
        <span>Swift</span>
      </button>
    ) : (
      <>
        <img src="/favicon.svg" alt="" width="32" height="32" />
        <span>Swift</span>
      </>
    )}
    <Button variant="ghost" aria-label={label} title={label} onClick={toggle} icon={<Icon name={dark ? 'sun' : 'moon'} />} />
  </div>
}

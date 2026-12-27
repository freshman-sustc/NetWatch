import { useCallback, useEffect, useRef, useState } from 'react'
import { createRoot } from 'react-dom/client'
import {
  BellRing,
  CircleAlert,
  CircleCheck,
  Download,
  History,
  LayoutDashboard,
  Layers3,
  Moon,
  Pause,
  Play,
  Power,
  Settings2,
  Sun,
  X,
} from 'lucide-react'
import { api, clock, ranges, recent, type Desktop, type Incident, type Span, type Status } from './api'
import mark from './mark.svg'
import Dashboard from './Dashboard'
import Layers from './Layers'
import Records from './Records'
import Settings from './Settings'
import { ExportDialog } from './Widgets'
import './style.css'

const sections = [
  { name: '网络概览', icon: LayoutDashboard },
  { name: '三层监测', icon: Layers3 },
  { name: '历史记录', icon: History },
  { name: '异常事件', icon: BellRing },
  { name: '监测设置', icon: Settings2 },
]

function App() {
  const [state, setState] = useState<Status>()
  const [desktop, setDesktop] = useState<Desktop>()
  const [fatal, setFatal] = useState('')
  const [dark, setDark] = useState(() => localStorage.getItem('theme') === 'dark')
  const [tab, setTab] = useState(0)
  const [period, setPeriod] = useState(0)
  const [w, setW] = useState(() => recent(86400000))
  const [back, setBack] = useState<Span>()
  const [exporting, setExporting] = useState<Span>()
  const [toast, setToast] = useState<{ text: string; error: boolean }>()
  const main = useRef<HTMLElement>(null)
  const seq = useRef(0)
  const fail = useCallback((text: string) => setToast({ text, error: true }), [])
  const notify = (text: string) => setToast({ text, error: false })
  const refresh = useCallback(async () => {
    if (!api) {
      setFatal('未连接到本地监测服务。请启动 NetWatch 桌面应用。')
      return
    }
    const n = ++seq.current
    try {
      const [data, info] = await Promise.all([api.Status(), api.Desktop()])
      if (seq.current === n) {
        setDesktop(info)
        setState(data)
        setFatal('')
      }
    } catch (e) {
      if (seq.current === n) setFatal(String(e))
    }
  }, [])
  useEffect(() => {
    void refresh()
    const off = window.runtime?.EventsOn('refresh', refresh)
    window.addEventListener('focus', refresh)
    return () => {
      off?.()
      window.removeEventListener('focus', refresh)
    }
  }, [refresh])
  useEffect(() => {
    document.documentElement.dataset.theme = dark ? 'dark' : 'light'
    localStorage.setItem('theme', dark ? 'dark' : 'light')
    if (dark) window.runtime?.WindowSetDarkTheme?.()
    else window.runtime?.WindowSetLightTheme?.()
  }, [dark])
  useEffect(() => {
    if (!toast) return
    const id = setTimeout(() => setToast(undefined), toast.error ? 8000 : 3500)
    return () => clearTimeout(id)
  }, [toast])
  useEffect(() => {
    main.current?.scrollTo(0, 0)
  }, [tab])

  function move(index: number, span?: Span) {
    setBack(undefined)
    if (index === 2 || index === 3) setW(span ?? recent(86400000))
    setTab(index)
  }
  function inspect(item: Incident) {
    setBack(tab === 3 ? w : recent(ranges[period].ms))
    const to = Math.min(Date.now(), (item.end || item.last) + 30000)
    setW({ from: Math.max(item.start - 30000, to - 91 * 86400000), to })
    setTab(2)
  }
  async function toggle() {
    if (!state) return
    try {
      await api.SetPaused(!state.paused)
      await refresh()
    } catch (e) {
      fail(String(e))
    }
  }
  if (fatal)
    return (
      <div className="startup">
        <CircleAlert className="negative" />
        {fatal}
        <button className="btn" onClick={refresh}>
          重试
        </button>
      </div>
    )
  if (!state)
    return (
      <div className="startup">
        <img src={mark} width={48} />
        正在启动 NetWatch…
      </div>
    )
  const running = !state.paused
  const cfg = state.config.layers
  const disabled = tab === 1 && !(cfg.lan || cfg.direct || cfg.viaProxy)
  const issue = tab === 1 ? state.layerError : state.error
  const last = tab === 1 ? state.layer : state.live
  return (
    <div className="app">
      <aside>
        <div className="brand">
          <img src={mark} alt="" />
          <div>
            NetWatch<small>网络质量记录仪</small>
          </div>
        </div>
        <nav>
          {sections.map(({ name, icon: Icon }, i) => (
            <button
              aria-current={tab === i ? 'page' : undefined}
              key={name}
              onClick={() => {
                if (tab !== i) move(i)
              }}
            >
              <Icon size={18} />
              {name}
            </button>
          ))}
        </nav>
        <div className="sideBottom">
          <button onClick={() => setDark(!dark)}>
            {dark ? <Sun size={17} /> : <Moon size={17} />}
            {dark ? '浅色模式' : '深色模式'}
          </button>
          <button onClick={() => api.ExitApp()}>
            <Power size={17} />
            退出程序
          </button>
          <div>
            NetWatch <span title={desktop?.platform + ' / ' + desktop?.arch}>v{desktop?.version}</span>
          </div>
        </div>
      </aside>
      <main ref={main}>
        <div className="shell">
          <header>
            <div>
              <h1>
                {sections[tab].name}
                <span
                  className={'badge ' + (issue ? 'red' : running && !disabled ? 'green' : 'neutral')}
                >
                  <i />
                  {issue ? '监测异常' : disabled ? '未开启' : running ? '监测中' : '已暂停'}
                </span>
              </h1>
              <p>
                {tab === 0 && '系统路由 Ping · '}
                {disabled ? (
                  '可单独开启任一层'
                ) : (
                  <>
                    每 {tab === 1 ? cfg.interval : state.config.interval} 秒采样{' '}
                    {last && <> · 最近更新 {clock(last.at)}</>}
                  </>
                )}
                {!running && ' · 已停止采样'}
              </p>
            </div>
            <div className="headerRight">
              <button className="btn" onClick={toggle}>
                {running ? <Pause size={15} /> : <Play size={15} />}
                {running ? '暂停监测' : '继续监测'}
              </button>
              <button
                className="btn primary"
                onClick={() => setExporting(tab === 2 || tab === 3 ? w : recent(ranges[period].ms))}
              >
                <Download size={16} />
                导出报告
              </button>
            </div>
          </header>
          {issue && (
            <div role="alert" className="error">
              {issue}
            </div>
          )}
          {tab === 0 && (
            <Dashboard
              state={state}
              period={period}
              setPeriod={setPeriod}
              all={() => move(3, recent(ranges[period].ms))}
              layers={() => move(1)}
              open={inspect}
              fail={fail}
            />
          )}
          {tab === 1 && (
            <Layers
              state={state}
              period={period}
              setPeriod={setPeriod}
              fail={fail}
              saved={() => {
                void refresh()
                notify('三层监测设置已保存')
              }}
            />
          )}
          {(tab === 2 || tab === 3) && (
            <Records
              key={tab}
              events={tab === 3}
              window={w}
              change={setW}
              open={inspect}
              fail={fail}
              back={back ? () => move(3, back) : undefined}
            />
          )}
          {tab === 4 && (
            <Settings
              desktop={desktop}
              value={state.config}
              done={() => {
                void refresh()
                notify('监测设置已保存')
              }}
            />
          )}
        </div>
      </main>
      {exporting && (
        <ExportDialog
          initial={exporting}
          layers={tab === 1}
          close={() => setExporting(undefined)}
          notify={notify}
        />
      )}
      {toast && (
        <div className="toast" role="status">
          {toast.error ? (
            <CircleAlert size={18} className="negative" />
          ) : (
            <CircleCheck size={18} className="positive" />
          )}
          {toast.text}
          <button className="smallBtn" aria-label="关闭提示" onClick={() => setToast(undefined)}>
            <X size={15} />
          </button>
        </div>
      )}
    </div>
  )
}

createRoot(document.getElementById('root')!).render(<App />)

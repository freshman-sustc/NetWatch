import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Check, Download, FileChartColumn, FileSpreadsheet, X } from 'lucide-react'
import { api, ranges, recent, stamp, type Span } from './api'

export function Dialog({
  title,
  close,
  children,
  busy = false,
}: {
  title: string
  close: () => void
  children: ReactNode
  busy?: boolean
}) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const dialog = ref.current!
    dialog.showModal()
    return () => dialog.close()
  }, [])
  return (
    <dialog
      ref={ref}
      aria-label={title}
      onCancel={(e) => {
        e.preventDefault()
        if (!busy) close()
      }}
      onClick={(e) => {
        if (e.target === ref.current && !busy) close()
      }}
    >
      <div className="dialogInner">
        <div className="heading">
          <h2>{title}</h2>
          <button aria-label="关闭" className="smallBtn" onClick={close} disabled={busy}>
            <X size={18} />
          </button>
        </div>
        {children}
      </div>
    </dialog>
  )
}

export function ExportDialog({
  initial,
  layers,
  close,
  notify,
}: {
  initial: Span
  layers: boolean
  close: () => void
  notify: (m: string) => void
}) {
  const [w, setW] = useState(initial)
  const [format, setFormat] = useState<'html' | 'csv' | 'layers'>(layers ? 'layers' : 'html')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  async function save() {
    try {
      setBusy(true)
      setErr('')
      const name = await api.Export(w, format)
      if (name) {
        notify('已导出 ' + name)
        close()
      }
    } catch (e) {
      setErr(String(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Dialog title="导出报告" close={close} busy={busy}>
      <h3>导出时段</h3>
      <div className="choices">
        <button className="softBtn" aria-pressed={initial === w} onClick={() => setW(initial)}>
          当前时段
        </button>
        {ranges.slice(1).map((r) => (
          <button
            key={r.ms}
            className="softBtn"
            aria-pressed={w !== initial && w.to - w.from === r.ms}
            onClick={() => setW(recent(r.ms))}
          >
            近 {r.name}
          </button>
        ))}
      </div>
      <p>
        {stamp(w.from)} 至 {stamp(w.to)}
      </p>
      <h3>文件格式</h3>
      <button className="format" aria-pressed={format === 'html'} onClick={() => setFormat('html')}>
        <FileChartColumn size={24} />
        <span>
          <b>网页报告 · HTML</b>含趋势、异常和三层汇总，省略地址、域名和备注
        </span>
        {format === 'html' && <Check size={17} />}
      </button>
      <button className="format" aria-pressed={format === 'csv'} onClick={() => setFormat('csv')}>
        <FileSpreadsheet size={24} />
        <span>
          <b>采样明细 · CSV</b>含系统路由 Ping、IP 地址和解析域名
        </span>
        {format === 'csv' && <Check size={17} />}
      </button>
      <button className="format" aria-pressed={format === 'layers'} onClick={() => setFormat('layers')}>
        <FileSpreadsheet size={24} />
        <span>
          <b>三层监测 · CSV</b>含每轮分段耗时、网卡、网关、网址、代理地址和备注
        </span>
        {format === 'layers' && <Check size={17} />}
      </button>
      {err && (
        <p className="negative" role="alert">
          {err}
        </p>
      )}
      <footer>
        <button className="btn" onClick={close} disabled={busy}>
          取消
        </button>
        <button className="btn primary" disabled={busy} onClick={save}>
          <Download size={16} />
          {busy ? '正在导出…' : '选择保存位置'}
        </button>
      </footer>
    </Dialog>
  )
}

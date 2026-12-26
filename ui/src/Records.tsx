import { useEffect, useState } from 'react'
import { ChevronLeft, ChevronRight, FileSearch, ListFilter, RefreshCw } from 'lucide-react'
import {
  api,
  dateString,
  labels,
  latency,
  localRange,
  ranges,
  recent,
  stamp,
  type Incident,
  type Results,
  type Sample,
  type Span,
} from './api'
import { Badge, EventLine } from './Dashboard'
import { Dialog } from './Widgets'

type Props = {
  events: boolean
  window: Span
  change: (w: Span) => void
  open: (e: Incident) => void
  fail: (s: string) => void
  back?: () => void
}
const limit = 40
export default function Records({ events, window: w, change, open, fail, back }: Props) {
  const [start, setStart] = useState(dateString(w.from))
  const [end, setEnd] = useState(dateString(w.to))
  const [page, setPage] = useState(0)
  const [kind, setKind] = useState('')
  const [busy, setBusy] = useState(true)
  const [result, setResult] = useState<Results<Sample | Incident>>({ items: [], total: 0 })
  const [detail, setDetail] = useState<Sample>()
  const today = dateString(Date.now())
  function query(next: Span) {
    if (!(next.from < next.to && next.to - next.from <= 91 * 86400000)) {
      fail('请选择不超过 91 天的有效日期范围')
      return
    }
    setStart(dateString(next.from))
    setEnd(dateString(next.to))
    setPage(0)
    change(next)
  }
  useEffect(() => {
    let ignore = false
    setBusy(true)
    const p = { window: w, kind, offset: page * limit, limit }
    const request = events ? api.Events(p) : api.Samples(p)
    request
      .then((res) => {
        if (!ignore) setResult(res)
      })
      .catch((e) => {
        if (!ignore) {
          fail(String(e))
          setResult({ items: [], total: 0 })
        }
      })
      .finally(() => {
        if (!ignore) setBusy(false)
      })
    return () => {
      ignore = true
    }
  }, [w, kind, page, events, fail])
  const pages = Math.max(1, Math.ceil(result.total / limit))
  return (
    <>
      <section className="panel filter">
        <div className="filters">
          <input
            type="date"
            aria-label="开始日期"
            max={today}
            value={start}
            onChange={(e) => setStart(e.target.value)}
          />
          <span className="subtle">至</span>
          <input
            type="date"
            aria-label="结束日期"
            min={start}
            max={today}
            value={end}
            onChange={(e) => setEnd(e.target.value)}
          />
          <button className="btn" onClick={() => query(localRange(start, end))}>
            查询
          </button>
          <span className="divider" />
          {ranges.slice(1).map((r) => (
            <button key={r.name} className="softBtn" onClick={() => query(recent(r.ms))}>
              近 {r.name}
            </button>
          ))}
          <button
            title="更新到当前时间"
            className="smallBtn"
            onClick={() => query({ from: w.from, to: Date.now() })}
          >
            <RefreshCw size={16} />
          </button>
        </div>
        <div className="caption">
          {back && (
            <button className="textBtn" onClick={back}>
              <ChevronLeft size={15} />
              返回事件
            </button>
          )}
          {stamp(w.from)} 至 {stamp(w.to)} · 按本机时间
        </div>
      </section>
      <section className="panel records">
        <div className="heading">
          <h2>
            {events ? '事件列表' : '采样明细'}{' '}
            <small>{busy ? '加载中' : '共 ' + result.total.toLocaleString() + ' 条'}</small>
          </h2>
          <label className="selectWrap">
            <ListFilter size={16} />
            <select
              aria-label="筛选类型"
              value={kind}
              onChange={(e) => {
                setKind(e.target.value)
                setPage(0)
              }}
            >
              <option value="">{events ? '全部事件' : '全部状态'}</option>
              {!events && <option value="abnormal">仅异常</option>}
              {Object.entries(labels)
                .filter(([k]) => (events ? k !== 'ok' : k !== 'outage'))
                .map(([k, v]) => (
                  <option key={k} value={k}>
                    {v}
                  </option>
                ))}
            </select>
          </label>
        </div>
        {events && result.total > 0 && result.hours && (
          <section className="hours" aria-label="异常时间分布">
            <p>按事件开始时间分布 · 跨天按小时合计</p>
            <div>
              {result.hours.map((n, i) => (
                <div key={i} title={i + ' 时 · ' + n + ' 次'}>
                  {n > 0 && <b>{n}</b>}
                  <i
                    style={{
                      height: Math.max(2, (46 * n) / Math.max(1, ...result.hours!)),
                      background: n ? 'var(--blue)' : 'var(--line)',
                    }}
                  />
                  <span>{String(i).padStart(2, '0')}</span>
                </div>
              ))}
            </div>
          </section>
        )}
        {events ? (
          <div className="eventRow tableHead">
            <span>事件</span>
            <span>开始时间</span>
            <span>持续</span>
            <span>采样</span>
            <span>分析与建议</span>
          </div>
        ) : (
          <div className="sampleRow tableHead">
            <span>采样时间</span>
            <span>主目标</span>
            <span>备用目标</span>
            <span>网关</span>
            <span>DNS</span>
            <span>抖动</span>
            <span>状态</span>
          </div>
        )}
        {result.items.map((v, i) =>
          'id' in v ? (
            <EventLine key={v.id} item={v} open={open} />
          ) : (
            <button key={i} className="sampleRow" onClick={() => setDetail(v)} title="查看采样详情">
              <time>{stamp(v.at)}</time>
              {[v.p, v.b, v.g, v.d, v.jitter].map((n, i) => (
                <span key={i} className={n === -1 ? 'negative' : ''}>
                  {latency(n)}
                </span>
              ))}
              <Badge kind={v.kind} />
              <ChevronRight size={15} />
            </button>
          ),
        )}
        {!result.items.length && (
          <div className="empty">
            <FileSearch size={22} />
            {busy ? '正在读取…' : '所选条件下没有记录'}
          </div>
        )}
        <div className="pagination">
          <span>
            {events ? '点击事件可查看前后 30 秒的采样' : '点击记录可查看当时的探测地址和 TCP 复核结果'}
          </span>
          <button
            className="smallBtn"
            aria-label="上一页"
            disabled={page === 0 || busy}
            onClick={() => setPage(page - 1)}
          >
            <ChevronLeft size={17} />
          </button>
          <span>
            {page + 1} / {pages}
          </span>
          <button
            className="smallBtn"
            aria-label="下一页"
            disabled={page + 1 >= pages || busy}
            onClick={() => setPage(page + 1)}
          >
            <ChevronRight size={17} />
          </button>
        </div>
      </section>
      {detail && (
        <Dialog title="采样详情" close={() => setDetail(undefined)}>
          <div className="detailTitle">
            {stamp(detail.at)} <Badge kind={detail.kind} />
          </div>
          <dl className="summary">
            {[
              ['主目标', detail.primary, latency(detail.p)],
              ['备用目标', detail.backup, latency(detail.b)],
              ['本地网关', detail.gateway || '未检测到', latency(detail.g)],
              ['系统解析', detail.host, latency(detail.d)],
              ['TCP 复核', '端口 443', detail.tcp === -2 ? '无需复核' : latency(detail.tcp)],
              ['相邻抖动', detail.gap ? '片段起点' : '', latency(detail.jitter)],
              ['Wi-Fi 信号', '主目标路由', detail.wifi >= 0 ? detail.wifi + '%' : '—'],
            ].map(([title, target, time]) => (
              <div key={title}>
                <dt>{title}</dt>
                <dd>{target}</dd>
                <b>{time}</b>
              </div>
            ))}
          </dl>
          <p>
            该次采样间隔为 {detail.interval} 秒，高延迟阈值为 {detail.threshold} ms。
          </p>
        </Dialog>
      )}
    </>
  )
}

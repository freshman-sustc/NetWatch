import { useEffect, useRef, useState } from 'react'
import { Activity, Info } from 'lucide-react'
import { clock, dateString, latency, ranges, type Overview, type Point } from './api'

const tracks = [
  { id: 'p', name: '主目标', color: 'var(--blue)' },
  { id: 'b', name: '备用目标', color: 'var(--purple)' },
  { id: 'g', name: '网关', color: 'var(--teal)' },
  { id: 'd', name: 'DNS', color: 'var(--amber)' },
] as const
type Key = (typeof tracks)[number]['id']

function tickStep(max: number) {
  const base = Math.pow(10, Math.floor(Math.log10(Math.max(max / 4, 1))))
  return base * ([1, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10].find((v) => v * base >= max / 4) ?? 10)
}

export default function Chart({
  data,
  period,
  change,
}: {
  data?: Overview
  period: number
  change: (v: number) => void
}) {
  const [visible, setVisible] = useState<Key[]>(['p', 'g'])
  const [cursor, setCursor] = useState<number>()
  const plot = useRef<HTMLDivElement>(null)
  const [size, setSize] = useState([540, 190])
  useEffect(() => {
    const ro = new ResizeObserver(([v]) =>
      setSize([Math.max(10, v.contentRect.width), Math.max(10, v.contentRect.height)]),
    )
    if (plot.current) ro.observe(plot.current)
    return () => ro.disconnect()
  }, [])
  const points = data?.points ?? []
  const last = data?.window.to ?? Date.now()
  const first = Math.max(data?.window.from ?? 0, Math.min(last - 60000, data?.stats.first ?? 0))
  const span = Math.max(1, last - first)
  const step = tickStep(
    Math.max(8, ...points.flatMap((v) => visible.map((k) => (k === 'p' ? v.peak : v[k])))),
  )
  const max = 4 * step
  const [w, h] = size
  const x = (at: number) => ((at - first) / span) * w
  const y = (v: number) => h - (h * v) / max
  const tick = (v: number) =>
    span <= 3600000
      ? clock(v)
      : span < 86400000
        ? clock(v, false)
        : dateString(v).slice(5) + ' ' + clock(v, false)
  const selected =
    cursor === undefined
      ? null
      : points.reduce<Point | null>(
          (best, v) => (!best || Math.abs(x(v.at) - cursor) < Math.abs(x(best.at) - cursor) ? v : best),
          null,
        )
  function toggle(k: Key) {
    if (!visible.includes(k)) setVisible([...visible, k])
    else if (visible.length > 1) setVisible(visible.filter((i) => i !== k))
  }
  function draw(k: Key, color: string) {
    const sets: Point[][] = []
    let line: Point[] = []
    for (const point of points) {
      if (point.gap || point[k] < 0 || (k === 'p' && line.at(-1)?.lost)) line = []
      if (point[k] < 0) continue
      if (!line.length) sets.push(line)
      line.push(point)
    }
    return (
      <g key={k}>
        {sets.map((seg, i) => {
          const v = seg.map((pt) => x(pt.at) + ',' + y(pt[k])).join(' ')
          return (
            <g key={i}>
              {k === 'p' && seg.length > 1 && (
                <polygon
                  points={x(seg[0].at) + ',' + h + ' ' + v + ' ' + x(seg[seg.length - 1].at) + ',' + h}
                  fill="url(#tint)"
                />
              )}
              <polyline
                points={v}
                stroke={color}
                fill="none"
                strokeLinecap="round"
                strokeLinejoin="round"
                strokeWidth={k === 'p' ? 2.15 : 1.75}
              />
              {(seg.length === 1 || i === sets.length - 1) && (
                <circle
                  cx={x(seg[seg.length - 1].at)}
                  cy={y(seg[seg.length - 1][k])}
                  r="3.5"
                  fill={color}
                  stroke="var(--panel)"
                  strokeWidth="1.2"
                />
              )}
            </g>
          )
        })}
      </g>
    )
  }

  return (
    <section className="panel chart">
      <div className="heading">
        <h2>
          延迟趋势 <span className="subtle unit">ms</span>
        </h2>
        <div className="seg" aria-label="统计区间">
          {ranges.map((r, i) => (
            <button key={r.name} aria-pressed={period === i} onClick={() => change(i)}>
              {r.name}
            </button>
          ))}
        </div>
      </div>
      <div className="legend">
        {tracks.map((t) => (
          <button key={t.id} aria-pressed={visible.includes(t.id)} onClick={() => toggle(t.id)}>
            <i style={{ background: t.color }} />
            {t.name}
          </button>
        ))}
        {data && data.stats.lost > 0 && (
          <span>
            <i />
            丢包
          </span>
        )}
        <span
          className="tip"
          title="点击图例切换曲线。长时段按时间段显示均值，主目标细线保留峰值。无数据的时段不连线。"
        >
          <Info size={14} />
        </span>
      </div>
      <div
        className="plot"
        ref={plot}
        onPointerLeave={() => setCursor(undefined)}
        onPointerMove={(e) => setCursor(e.clientX - e.currentTarget.getBoundingClientRect().left)}
      >
        {[0, 1, 2, 3, 4].map((i) => (
          <div key={i} className="gridline" style={{ bottom: i * 25 + '%' }}>
            <span>{+(step * i).toFixed(1)}</span>
          </div>
        ))}
        {!points.length ? (
          <div className="empty plotEmpty">
            <Activity size={22} />
            等待采样数据
          </div>
        ) : (
          <>
            <svg width={w} height={h} aria-label="延迟变化曲线">
              <defs>
                <linearGradient id="tint" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="0" stopColor="var(--blue)" stopOpacity=".19" />
                  <stop offset="1" stopColor="var(--blue)" stopOpacity=".015" />
                </linearGradient>
              </defs>
              {visible.includes('p') &&
                points.map((p) =>
                  p.peak > p.p ? (
                    <line
                      key={p.at}
                      x1={x(p.at)}
                      x2={x(p.at)}
                      y1={y(p.peak)}
                      y2={y(p.p)}
                      stroke="var(--blue)"
                      opacity=".55"
                    />
                  ) : null,
                )}
              {tracks.filter((t) => visible.includes(t.id)).map((t) => draw(t.id, t.color))}
              {points
                .filter((p) => p.lost)
                .map((p) => (
                  <circle key={p.at} cx={x(p.at)} cy={h - 2} r="3" fill="var(--red)" />
                ))}
              {selected && (
                <g>
                  <line
                    x1={x(selected.at)}
                    x2={x(selected.at)}
                    y1={0}
                    y2={h}
                    stroke="var(--muted)"
                    strokeDasharray="3 3"
                  />
                  {tracks
                    .filter((t) => visible.includes(t.id) && selected[t.id] >= 0)
                    .map((t) => (
                      <circle
                        key={t.id}
                        cx={x(selected.at)}
                        cy={y(selected[t.id])}
                        r="4"
                        fill={t.color}
                        stroke="var(--panel)"
                        strokeWidth="2"
                      />
                    ))}
                </g>
              )}
            </svg>
            {Array.from({ length: span >= 86400000 ? 3 : 5 }, (_, i) => {
              const part = i / (span >= 86400000 ? 2 : 4)
              return (
                <span
                  key={i}
                  className="xlabel"
                  style={{ left: part * 100 + '%', transform: 'translateX(-' + part * 100 + '%)' }}
                >
                  {tick(first + part * span)}
                </span>
              )
            })}
            {selected && (
              <div
                className="plotTip"
                style={{
                  left: Math.max(
                    -25,
                    Math.min(w - 160, x(selected.at) + (x(selected.at) > w / 2 ? -180 : 12)),
                  ),
                }}
              >
                <b>
                  {dateString(selected.at).slice(5)} {clock(selected.at)}
                </b>
                {tracks.map((t) => (
                  <div key={t.id}>
                    <i style={{ background: t.color }} />
                    {t.name}
                    <strong>{latency(selected[t.id])}</strong>
                  </div>
                ))}
                {selected.n > 1 && (
                  <div>
                    {selected.n} 次 · 峰值 {latency(selected.peak)}
                  </div>
                )}
                {selected.lost > 0 && <div className="negative">丢包 {selected.lost} 次</div>}
              </div>
            )}
          </>
        )}
      </div>
    </section>
  )
}

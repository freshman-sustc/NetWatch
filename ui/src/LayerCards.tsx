import { Globe2, Router, Waypoints } from 'lucide-react'
import {
  num,
  stamp,
  type LayerSample,
  type PathKey,
  type Status,
  type LayerOverview,
  type WebResult,
} from './api'
import {
  resultState,
  sampleTime,
  names,
  describe,
  enabled,
  tones,
  states,
  signed,
  problem,
  type CardState,
} from './layerLogic'

const icons = { lan: Router, direct: Globe2, proxied: Waypoints }
const hints = {
  lan: '实体网卡 → 路由器',
  direct: '绑定网卡访问 HTTPS',
  proxied: '指定本机代理访问 HTTPS',
}

export function LayerCard({
  state,
  path,
  data,
  setup,
}: {
  state: Status
  path: PathKey
  data?: LayerOverview
  setup: () => void
}) {
  const Icon = icons[path]
  const c = state.config.layers
  const last = state.layer
  const status: CardState = !enabled(c, path)
    ? 'off'
    : state.paused
      ? 'paused'
      : !last
        ? 'pending'
        : resultState(last, path)
  const value = last && status === 'ok' ? sampleTime(last, path) : null
  const stat = data?.[path]
  const hint = last && status !== 'off' ? describe(last, path) : hints[path]
  const recent = data?.recent.slice().reverse() ?? []
  const hasData = recent.some((r) => resultState(r, path) !== 'off')
  const peak = Math.max(
    1,
    ...recent.map((r) => (resultState(r, path) === 'ok' ? sampleTime(r, path) : 0)),
  )
  return (
    <section className={'panel layerCard ' + path} data-state={status}>
      <div className="heading">
        <h2>
          <Icon size={17} />
          {names[path]}
        </h2>
        <span className={'badge ' + tones[status]}>
          <i />
          {states[status]}
        </span>
      </div>
      <div className="layerReading">
        {value !== null ? (
          <>
            <strong>{value}</strong>
            <small>ms</small>
          </>
        ) : (
          <strong className="noReading">—</strong>
        )}
        {status === 'off' ? (
          <button className="textBtn" onClick={setup}>
            配置路径
          </button>
        ) : (
          <span>{path === 'lan' ? '网关 Ping' : '首字节'}</span>
        )}
      </div>
      <p className="layerHint" title={path === 'lan' && last ? last.link.name + ' ' + hint : hint}>
        {hint}
      </p>
      {(status === 'off' || status === 'paused') && hasData && (
        <small className="historyOnly">以下为所选时段的历史记录</small>
      )}
      <div className="strips" aria-label={names[path] + '最近采样状态'}>
        {hasData ? (
          recent.map((r, i) => {
            const s = resultState(r, path)
            return (
              <i
                key={i}
                data-check={s}
                style={{ height: s === 'ok' ? 18 + (82 * sampleTime(r, path)) / peak + '%' : '100%' }}
                title={stamp(r.at) + ' · ' + (s === 'ok' ? sampleTime(r, path) + ' ms' : states[s])}
              />
            )
          })
        ) : (
          <span />
        )}
      </div>
      <div className="layerNumbers">
        <div>
          <small>成功率</small>
          <b>{stat?.total ? num(stat.successRate, 1) + '%' : '—'}</b>
        </div>
        <div>
          <small>平均 ms</small>
          <b>{num(stat?.average, 1)}</b>
        </div>
        <div>
          <small>抖动 ms</small>
          <b>{num(stat?.jitter, 1)}</b>
        </div>
      </div>
      <div className="layerFoot">
        <span
          title={`失败 ${stat?.failed ?? 0} 次，无法确认 ${stat?.unknown ?? 0} 次，共 ${stat?.incidents ?? 0} 段连续失败`}
        >
          失败 {stat?.failed ?? 0} / {stat?.total ?? 0}
        </span>
        <span>峰值 {num(stat?.peak)} ms</span>
      </div>
    </section>
  )
}

const parts = [
  ['dns', 'DNS'],
  ['connect', 'TCP 建连'],
  ['tunnel', '代理协商'],
  ['tls', 'TLS 握手'],
  ['wait', '等待响应'],
] as const

function StageRow({ v, proxy, max }: { v?: WebResult; proxy: boolean; max: number }) {
  const sum = v ? [v.dns, v.connect, v.tunnel, v.tls].reduce((n, x) => n + Math.max(0, x), 0) : 0
  const timing = v ? { ...v, wait: v.ttfb >= 0 ? Math.max(0, v.ttfb - sum) : -2 } : null
  const status = !v
    ? '待采样'
    : v.state === 'ok'
      ? 'HTTP ' + v.code
      : v.state === 'off'
        ? '未开启'
        : problem(v)
  return (
    <div className="stageLine">
      <b>{proxy ? '代理' : '直连'}</b>
      <div>
        <div className="stageTrack">
          {timing &&
            timing.ttfb >= 0 &&
            parts.map(([key, name]) =>
              timing[key] > 0 ? (
                <i
                  key={key}
                  className={key}
                  style={{ width: (100 * timing[key]) / max + '%' }}
                  title={name + ' ' + timing[key] + ' ms'}
                />
              ) : null,
            )}
        </div>
        <div className="stageValues">
          {parts.map(([key, name]) => (
            <span key={key}>
              <i className={key} />
              {name} <b>{num(timing?.[key])}</b>
            </span>
          ))}
        </div>
      </div>
      <div className="stageSum">
        <b>{v && v.ttfb >= 0 ? v.ttfb + ' ms' : '—'}</b>
        <small title={status} className={v?.state === 'failed' ? 'negative' : ''}>
          {status}
        </small>
      </div>
    </div>
  )
}

export function Breakdown({ row, data }: { row?: LayerSample; data?: LayerOverview }) {
  const max = Math.max(1, row?.direct.ttfb ?? 0, row?.proxied.ttfb ?? 0)
  return (
    <section className="panel breakdown">
      <div className="heading">
        <h2>
          HTTPS 分段耗时 <small>毫秒</small>
        </h2>
        {data && data.pairs > 0 ? (
          <span className="delta">
            同轮成功 {data.pairs} 次 · 平均差值 <b>{signed(data.delta, 1)}</b>
          </span>
        ) : (
          <small>代理减直连 · 仅比较同轮成功请求</small>
        )}
      </div>
      <p className="layerHint" title={row?.url}>
        {row?.url || '启用直连或代理监测后显示 HTTPS 请求耗时'}
      </p>
      <StageRow v={row?.direct} max={max} proxy={false} />
      <StageRow v={row?.proxied} max={max} proxy />
    </section>
  )
}

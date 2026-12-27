import { useEffect, useState } from 'react'
import {
  Activity,
  ArrowRight,
  ChevronRight,
  CircleHelp,
  RefreshCw,
  SlidersHorizontal,
} from 'lucide-react'
import {
  api,
  duration,
  ranges,
  recent,
  stamp,
  type LayerOverview,
  type LayerSample,
  type Status,
  type PathKey,
} from './api'
import {
  diagnose,
  describe,
  paths,
  resultState,
  names,
  states,
  tones,
  sampleTime,
  signed,
} from './layerLogic'
import { Breakdown, LayerCard } from './LayerCards'
import { LayerDialog } from './LayerSettings'
import { Dialog } from './Widgets'
import './layers.css'

function History({ data }: { data: LayerOverview }) {
  const [events, setEvents] = useState(true)
  const [inspect, setInspect] = useState<LayerSample>()
  const [filter, setFilter] = useState<PathKey | ''>('')
  const items = data.events.filter((v) => !filter || v.layer === filter)
  return (
    <section className="panel layerHistory">
      <div className="heading">
        <div className="seg">
          <button aria-pressed={events} onClick={() => setEvents(true)}>
            失败与恢复
          </button>
          <button aria-pressed={!events} onClick={() => setEvents(false)}>
            逐轮记录
          </button>
        </div>
        {events ? (
          <div className="layerTools">
            <small>最近 30 段</small>
            <select
              aria-label="筛选路径"
              value={filter}
              onChange={(e) => setFilter(e.target.value as PathKey | '')}
            >
              <option value="">全部路径</option>
              {paths.map((path) => (
                <option key={path} value={path}>
                  {names[path]}
                </option>
              ))}
            </select>
          </div>
        ) : (
          <small>最近 60 轮 · 可导出完整 CSV</small>
        )}
      </div>
      {events ? (
        items.length ? (
          <div className="layerScroll">
            <div className="layerEvent tableHead">
              <span>路径</span>
              <span>首次失败</span>
              <span>失败原因</span>
              <span>次数</span>
              <span>首次恢复 / 间隔</span>
            </div>
            {items.map((e, i) => (
              <div key={i} className="layerEvent">
                <b className={e.layer} title={e.label}>
                  {names[e.layer]}
                </b>
                <time>{stamp(e.start)}</time>
                <span title={e.reason + (e.label ? ' · ' + e.label : '')}>
                  {e.code ? 'HTTP ' + e.code : e.reason}
                  {e.label && <small>{e.label}</small>}
                </span>
                <span>{e.count}</span>
                <span className={e.recovered ? 'positive' : 'subtle'}>
                  {e.recovered ? (
                    <>
                      {stamp(e.recovered)}
                      <small>{duration(e.recovered - e.start)} 后恢复</small>
                    </>
                  ) : (
                    <>
                      未观测到恢复<small>末次失败 {stamp(e.last)}</small>
                    </>
                  )}
                </span>
              </div>
            ))}
          </div>
        ) : (
          <div className="empty">
            {data.rounds ? '所选时段内没有该路径的失败记录' : '所选时段内没有三层采样'}
          </div>
        )
      ) : data.recent.length ? (
        <div className="layerScroll">
          <div className="layerLog tableHead">
            <span>采样时间</span>
            <span>网关 Ping</span>
            <span>直连首字节</span>
            <span>代理首字节</span>
            <span>差值</span>
            <span />
          </div>
          {data.recent.map((r, i) => (
            <button key={i} className="layerLog" onClick={() => setInspect(r)}>
              <time>{stamp(r.at)}</time>
              {paths.map((path) => {
                const status = resultState(r, path)
                return (
                  <span key={path} className={tones[status]} title={describe(r, path)}>
                    {status === 'ok' ? sampleTime(r, path) + ' ms' : states[status]}
                  </span>
                )
              })}
              <span>
                {r.direct.state === 'ok' && r.proxied.state === 'ok'
                  ? signed(r.proxied.ttfb - r.direct.ttfb)
                  : '—'}
              </span>
              <ChevronRight size={15} />
            </button>
          ))}
        </div>
      ) : (
        <div className="empty">所选时段内没有三层采样</div>
      )}
      {inspect && (
        <Dialog title="三层采样详情" close={() => setInspect(undefined)}>
          <div className="layerDetail">
            <p>
              {stamp(inspect.at)} · {inspect.gap ? '采样片段开始' : '连续采样'} · 间隔 {inspect.interval}{' '}
              秒
            </p>
            <p>
              {inspect.link.name || '实体网卡未知'} · {describe(inspect, 'lan')}
              {inspect.lan >= 0 ? ' · ' + inspect.lan + ' ms' : ''}
            </p>
            {inspect.proxy && (
              <p>
                代理 {inspect.proxy} {inspect.label}
              </p>
            )}
            <Breakdown row={inspect} />
            <p>系统 Ping 路由 · {routeNames[inspect.route]}</p>
          </div>
        </Dialog>
      )}
    </section>
  )
}

const routeNames = { physical: '实体网卡', virtual: '虚拟网卡', unknown: '未确认' }
type Props = {
  state: Status
  period: number
  setPeriod: (v: number) => void
  fail: (s: string) => void
  saved: () => void
}

export default function Layers({ state, period, setPeriod, fail, saved }: Props) {
  const [data, setData] = useState<LayerOverview>()
  const [edit, setEdit] = useState(false)
  const [error, setError] = useState('')
  const [retry, setRetry] = useState(0)
  const cfg = state.config.layers
  const at = state.layer?.at
  useEffect(() => {
    let ignored = false
    api
      .LayerOverview(recent(ranges[period].ms))
      .then((v) => {
        if (!ignored) {
          setData(v)
          setError('')
        }
      })
      .catch((e) => {
        if (!ignored) {
          setError(String(e))
          setData(undefined)
        }
      })
    return () => {
      ignored = true
    }
  }, [at, period, state.paused, retry])
  async function check() {
    try {
      await api.CheckLayers()
    } catch (err) {
      fail(String(err))
    }
  }
  const latest = state.layer
  const showHTTPS = cfg.direct || cfg.viaProxy
  const message = diagnose(latest, cfg, state.paused, data?.recent)
  return (
    <>
      <div className="heading layerControls">
        <div className="seg">
          {ranges.map((range, i) => (
            <button
              key={i}
              aria-pressed={period === i}
              onClick={() => {
                if (i !== period) {
                  setData(undefined)
                  setPeriod(i)
                }
              }}
            >
              {range.name}
            </button>
          ))}
        </div>
        <div className="layerTools">
          <button
            className="btn"
            disabled={state.paused || state.measuring || (!cfg.lan && !showHTTPS)}
            onClick={check}
          >
            <RefreshCw size={15} />
            {state.measuring ? '采样中…' : '立即测量'}
          </button>
          <button className="btn" onClick={() => setEdit(true)}>
            <SlidersHorizontal size={15} />
            路径设置
          </button>
        </div>
      </div>
      {error && (
        <div className="error" role="alert">
          {error}
          <button className="textBtn" onClick={() => setRetry((v) => v + 1)}>
            重试
          </button>
        </div>
      )}
      <div className="layerGrid">
        {paths.map((path) => (
          <LayerCard key={path} path={path} state={state} data={data} setup={() => setEdit(true)} />
        ))}
      </div>
      <div className="layerDiagnosis">
        <Activity size={18} />
        <div>
          <b>
            {latest
              ? latest.route === 'unknown'
                ? '系统 Ping 路由未确认'
                : '系统 Ping 经' + routeNames[latest.route]
              : '路径提示'}
          </b>
          <span>{state.layerError ? '未能保存本轮三层数据，请检查本地存储。' : message}</span>
          {data?.mixed && <p>所选时段内配置有变化，统计包含不同配置的样本。</p>}
        </div>
        {!showHTTPS && (
          <button className="textBtn" onClick={() => setEdit(true)}>
            设置对比 <ArrowRight size={14} />
          </button>
        )}
      </div>
      {showHTTPS && (
        <Breakdown row={state.paused ? data?.recent[0] : (latest ?? undefined)} data={data} />
      )}
      {data && <History data={data} />}
      <details className="panel help layerHelp">
        <summary>
          <CircleHelp size={17} />
          测量原理和判读方法
        </summary>
        <p>
          局域网按物理网卡与 IPv4 默认路由识别网关，测量本机到网关的 Ping。系统支持时显示 Wi-Fi
          信号。主目标走虚拟网卡时，概览网关与这里的网关可能不同。
        </p>
        <p>
          直连测试绑定实体网卡和源地址，使用系统 DNS。合成地址或无法绑定时显示“无法确认”。透明转发、VPN
          或网络策略仍可能影响实际出口。
        </p>
        <p>
          代理测试只连接指定的本机端口。TCP 建连测到本机代理，代理协商包含 HTTP CONNECT 或 SOCKS5
          请求。代理决定转发路径，无法仅凭端口判断远端节点和 RTT。
        </p>
        <p>
          两条路径均新建 HTTPS 连接，发送 HEAD 请求，不跟随跳转。TLS 证书有效且返回 HTTP 2xx 或 3xx
          视为成功。首字节从请求开始累计，等待响应为扣除已测阶段的估算值，短横线表示该阶段没有数据。
        </p>
        <p>
          卡片数值取最新结果，统计按所选时段计算。色条按时间从左至右展示最近 60
          轮，每张卡片单独缩放。成功时柱高反映耗时，红色表示失败，橙色表示无法确认，灰色表示关闭。抖动取相邻连续成功样本的耗时差绝对值均值。
        </p>
        <p>
          成功率不计关闭及无法确认的轮次。失败记录显示时段内连续失败及首次观测到恢复的时间。更换配置、长间隔或暂停会切断记录，不能把空档当作实际断网时长。
        </p>
        <p>
          “明显升高”以之前连续成功的 5 至 10 轮为基准。本轮耗时至少为基准中位数的两倍，且网关增加至少 20
          ms 或 HTTPS 增加至少 100 ms 时提示。仅供排查参考。
        </p>
      </details>
      {edit && <LayerDialog config={state.config} saved={saved} close={() => setEdit(false)} />}
    </>
  )
}

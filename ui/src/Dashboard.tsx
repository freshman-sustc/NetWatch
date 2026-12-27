import { useEffect, useState, type ReactNode } from 'react'
import {
  Activity,
  ArrowRight,
  Cable,
  Check,
  ChevronRight,
  CircleCheck,
  Globe2,
  Network,
  Wifi,
  PackageX,
  RadioTower,
  Router,
  Timer,
  Unplug,
  Waypoints,
  type LucideIcon,
} from 'lucide-react'
import {
  api,
  clock,
  dateString,
  duration,
  labels,
  latency,
  num,
  ranges,
  recent,
  stamp,
  type Incident,
  type Kind,
  type Overview,
  type Status,
} from './api'
import Chart from './Chart'

const tones: Record<Kind, string> = {
  ok: 'green',
  slow: 'orange',
  dns: 'violet',
  outage: 'red',
  unreachable: 'red',
  loss: 'orange',
}
export function Badge({ kind }: { kind: Kind }) {
  return (
    <span className={'badge ' + tones[kind]}>
      <i />
      {labels[kind]}
    </span>
  )
}

export function EventLine({
  item,
  open,
  compact = false,
}: {
  item: Incident
  open: (i: Incident) => void
  compact?: boolean
}) {
  const end = item.end || item.last
  const inProgress = !item.end
  const time =
    dateString(item.start) === dateString(Date.now())
      ? clock(item.start)
      : dateString(item.start).slice(5) + ' ' + clock(item.start)
  return (
    <button
      className={'eventRow ' + (compact ? 'compact' : '')}
      onClick={() => open(item)}
      title={item.hint + ' 点击可查看事件前后的采样。'}
    >
      <Badge kind={item.kind} />
      <time>{compact ? time : stamp(item.start)}</time>
      <span>{inProgress ? '记录中' : duration(end - item.start)}</span>
      <span>{item.count} 次</span>
      <span className="hint">{item.hint}</span>
      <ChevronRight size={15} />
    </button>
  )
}

function Metric({
  title,
  value,
  unit,
  caption,
  icon: Icon,
  tone,
}: {
  title: string
  value: string
  unit: string
  caption: string
  icon: LucideIcon
  tone: string
}) {
  return (
    <section className={'panel metric ' + tone}>
      <div>
        <span>{title}</span>
        <span className="iconBox">
          <Icon size={18} />
        </span>
      </div>
      <strong>
        {value}
        {value !== '—' && <small>{unit}</small>}
      </strong>
      <p>{caption}</p>
    </section>
  )
}

function LinkRow({
  icon: Icon,
  name,
  address,
  value,
}: {
  icon: LucideIcon
  name: string
  address: string
  value?: number
}) {
  return (
    <div className="linkRow">
      <span className="linkIcon">
        <Icon size={18} />
      </span>
      <div>
        <b>{name}</b>
        <small title={address}>{address}</small>
      </div>
      <strong className={value === -1 ? 'negative' : ''}>{latency(value)}</strong>
    </div>
  )
}

function LinkPanel({ state, last }: { state: Status; last: Overview['latest'] }) {
  const v = state.live ?? (state.paused ? last : null)
  const c = state.config
  let message: ReactNode = (
    <>
      <Check size={14} /> 主目标与 DNS 均有响应
    </>
  )
  let tone = 'positive'
  if (state.paused || !v) {
    tone = 'subtle'
    message = state.paused ? '已暂停 · 显示最近一次结果' : '正在连接探测目标…'
  } else if (v.kind !== 'ok') {
    tone = 'negative'
    message = v.kind === 'loss' && v.tcp >= 0 ? 'Ping 未响应，TCP 可连接' : labels[v.kind]
  } else if (v.g < 0 || v.b < 0) {
    tone = 'warning'
    message = v.g === -2 ? '未识别到网关' : v.g < 0 ? '网关未回复 Ping' : '备用目标未回复 Ping'
  }
  return (
    <section className="panel links">
      <div className="heading">
        <h2>系统路由</h2>
        {v && v.wifi >= 0 ? (
          <small className="noteWifi" title="主目标所用无线网卡的连接质量">
            <Wifi size={15} />
            {v.wifi}%
          </small>
        ) : (
          <Network size={18} className="subtle" />
        )}
      </div>
      <LinkRow
        icon={Router}
        name={c.gateway ? '指定网关' : '路由网关'}
        address={v?.gateway || c.gateway || (v ? '未识别' : '自动检测')}
        value={v?.g}
      />
      <LinkRow icon={Globe2} name="主目标" address={v?.primary ?? c.primary} value={v?.p} />
      <LinkRow icon={RadioTower} name="备用目标" address={v?.backup ?? c.backup} value={v?.b} />
      <LinkRow icon={Waypoints} name="DNS 解析" address={v?.host ?? c.host} value={v?.d} />
      <div className={'note ' + tone}>{message}</div>
    </section>
  )
}

type Props = {
  state: Status
  period: number
  setPeriod: (v: number) => void
  all: () => void
  layers: () => void
  open: (e: Incident) => void
  fail: (s: string) => void
}
export default function Dashboard({ state, period, setPeriod, all, layers, open, fail }: Props) {
  const [view, setView] = useState<Overview>()
  useEffect(() => {
    let ignore = false
    api
      .Overview(recent(ranges[period].ms))
      .then((v) => {
        if (!ignore) setView(v)
      })
      .catch((e) => {
        if (!ignore) fail(String(e))
      })
    return () => {
      ignore = true
    }
  }, [state, period, fail])
  const stats = view?.stats
  const total = stats?.total ?? 0
  const loss = total ? num(((stats?.lost ?? 0) * 100) / total, 2) : '—'
  const last = state.live ?? (state.paused ? view?.latest : null)
  const range = ranges[period].name
  return (
    <>
      <div className="metrics">
        <Metric
          title={state.paused ? '最近延迟' : '当前延迟'}
          value={num(last?.p)}
          unit="ms"
          caption={
            last?.p === -1
              ? '主目标未响应'
              : '平均 ' + latency(stats?.average) + ' · 峰值 ' + latency(stats?.peak)
          }
          tone="blue"
          icon={Timer}
        />
        <Metric
          title="平均抖动"
          value={num(stats?.jitter, 1)}
          unit="ms"
          caption={'近 ' + range + ' · 相邻延迟差'}
          tone="violet"
          icon={Activity}
        />
        <Metric
          title="主目标丢包率"
          value={loss}
          unit="%"
          caption={'丢失 ' + (stats?.lost ?? 0) + ' / ' + total.toLocaleString() + ' 次采样'}
          tone="orange"
          icon={PackageX}
        />
        <Metric
          title="探测中断"
          value={stats ? String(stats.outages) : '—'}
          unit="次"
          caption={'累计 ' + duration(stats?.outageMS ?? 0)}
          tone="red"
          icon={Unplug}
        />
      </div>
      <div className="middle">
        <Chart data={view} period={period} change={setPeriod} />
        <LinkPanel state={state} last={view?.latest ?? null} />
      </div>
      {state.layer?.route === 'virtual' && (
        <button className="routeHint" onClick={layers}>
          <Network size={16} />
          主目标经虚拟网卡访问，Ping 数据可能受 TUN 或 VPN 影响。<b>查看三层监测</b>
          <ArrowRight size={15} />
        </button>
      )}
      <section className="panel events">
        <div className="heading">
          <h2>
            近期异常 <small>近 {range}</small>
          </h2>
          <button className="textBtn" onClick={all}>
            查看全部 <ArrowRight size={15} />
          </button>
        </div>
        {view?.events.length ? (
          <div>
            <div className="eventRow compact tableHead">
              <span>事件</span>
              <span>开始时间</span>
              <span>持续</span>
              <span>采样</span>
              <span>分析与建议</span>
            </div>
            {view.events.map((item) => (
              <EventLine key={item.id} item={item} open={open} compact />
            ))}
          </div>
        ) : (
          <div className="empty">
            {total ? (
              <>
                <CircleCheck className="positive" size={21} />
                本时段未记录到异常
              </>
            ) : (
              <>
                <Cable size={20} />
                开始采样后，这里将记录异常事件
              </>
            )}
          </div>
        )}
      </section>
    </>
  )
}

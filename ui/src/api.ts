export type Config = {
  primary: string
  backup: string
  gateway: string
  host: string
  interval: number
  timeout: number
  threshold: number
  retention: number
  tray: boolean
  layers: LayerConfig
}
export type LayerConfig = {
  lan: boolean
  direct: boolean
  viaProxy: boolean
  proxy: string
  label: string
  url: string
  interval: number
}
export type CheckState = 'ok' | 'off' | 'failed' | 'unavailable'
export type WebResult = {
  state: CheckState
  phase: string
  reason: string
  dns: number
  connect: number
  tunnel: number
  tls: number
  ttfb: number
  code: number
}
export type LayerSample = {
  at: number
  gap: boolean
  interval: number
  url: string
  proxy: string
  label: string
  route: 'physical' | 'virtual' | 'unknown'
  link: { name: string; gateway: string; kind: string; wifi: number }
  lan: number
  direct: WebResult
  proxied: WebResult
}
export type LayerStats = {
  total: number
  failed: number
  unknown: number
  incidents: number
  successRate: number
  average: number
  peak: number
  jitter: number
}
export type PathKey = 'lan' | 'direct' | 'proxied'
export type LayerEvent = {
  layer: PathKey
  start: number
  last: number
  recovered: number
  count: number
  reason: string
  phase: string
  code: number
  label: string
}
export type LayerOverview = Record<PathKey, LayerStats> & {
  rounds: number
  mixed: boolean
  pairs: number
  delta: number
  recent: LayerSample[]
  events: LayerEvent[]
}
export type Kind = 'ok' | 'slow' | 'unreachable' | 'outage' | 'loss' | 'dns'
export type Sample = {
  at: number
  primary: string
  backup: string
  gateway: string
  host: string
  p: number
  b: number
  g: number
  d: number
  tcp: number
  wifi: number
  jitter: number
  kind: Kind
  interval: number
  threshold: number
  gap: boolean
}
export type Incident = {
  id: number
  start: number
  last: number
  end: number
  kind: Kind
  peak: number
  count: number
  hint: string
}
export type Span = { from: number; to: number }
export type Status = {
  config: Config
  paused: boolean
  error: string
  live: Sample | null
  layer: LayerSample | null
  layerError: string
  measuring: boolean
}
export type Point = {
  at: number
  p: number
  b: number
  g: number
  d: number
  peak: number
  n: number
  lost: number
  gap: boolean
}
export type Stats = {
  total: number
  lost: number
  average: number
  jitter: number
  peak: number
  min: number
  dnsFailures: number
  outages: number
  outageMS: number
  first: number
  last: number
}
export type Overview = {
  window: Span
  stats: Stats
  points: Point[]
  events: Incident[]
  latest: Sample | null
}
type Page = { window: Span; kind: string; offset: number; limit: number }
export type Results<T> = { items: T[]; total: number; hours?: number[] }

export type Desktop = {
  platform: 'windows' | 'darwin' | 'linux'
  version: string
  arch: string
  tray: boolean
}
interface API {
  Desktop(): Promise<Desktop>
  Status(): Promise<Status>
  Defaults(): Promise<Config>
  DataDirectory(): Promise<string>
  SetPaused(v: boolean): Promise<void>
  Configure(c: Config): Promise<void>
  CheckLayers(): Promise<void>
  LayerOverview(w: Span): Promise<LayerOverview>
  Overview(w: Span): Promise<Overview>
  Events(p: Page): Promise<Results<Incident>>
  Samples(p: Page): Promise<Results<Sample>>
  Export(w: Span, format: 'html' | 'csv' | 'layers'): Promise<string>
  ExitApp(): Promise<void>
}
declare global {
  interface Window {
    go: { main: { App: API } }
    runtime: {
      EventsOn: (name: string, callback: () => void) => () => void
      WindowSetDarkTheme: () => void
      WindowSetLightTheme: () => void
    }
  }
}
export const api = window.go?.main?.App
export const labels: Record<Kind, string> = {
  ok: '正常',
  slow: '高延迟',
  loss: '主目标丢包',
  unreachable: '目标无响应',
  outage: '探测中断',
  dns: '解析失败',
}
export const ranges = [
  { name: '15 分钟', ms: 900000 },
  { name: '1 小时', ms: 3600000 },
  { name: '24 小时', ms: 86400000 },
  { name: '7 天', ms: 604800000 },
]
export const recent = (ms: number): Span => {
  const to = Date.now()
  return { from: to - ms, to }
}
export function num(n?: number, digits = 0) {
  return n === undefined || n < 0 ? '—' : n.toFixed(digits)
}
export const latency = (n?: number) =>
  n === undefined || n === -2 ? '—' : n < 0 ? '未响应' : Math.round(n) + ' ms'
export const pad = (n: number) => String(n).padStart(2, '0')
export function dateString(ms: number) {
  const d = new Date(ms)
  return d.getFullYear() + '-' + pad(d.getMonth() + 1) + '-' + pad(d.getDate())
}
export function clock(ms: number, seconds = true) {
  const d = new Date(ms)
  return pad(d.getHours()) + ':' + pad(d.getMinutes()) + (seconds ? ':' + pad(d.getSeconds()) : '')
}
export const stamp = (ms: number) => dateString(ms) + ' ' + clock(ms)
export function duration(ms: number) {
  const s = Math.max(0, Math.round(ms / 1000))
  if (s < 60) return s + ' 秒'
  if (s < 3600) return Math.floor(s / 60) + ' 分' + (s % 60 ? ' ' + (s % 60) + ' 秒' : '')
  return Math.floor(s / 3600) + ' 小时 ' + Math.floor((s / 60) % 60) + ' 分'
}
export function localRange(start: string, end: string): Span {
  return {
    from: new Date(start + 'T00:00:00').getTime(),
    to: Math.min(Date.now(), new Date(end + 'T23:59:59.999').getTime()),
  }
}

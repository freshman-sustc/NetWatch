import type { LayerSample, LayerConfig, PathKey, WebResult, CheckState } from './api'

export const names: Record<PathKey, string> = {
  lan: '局域网',
  direct: '直连互联网',
  proxied: '代理访问',
}
export const paths: PathKey[] = ['lan', 'direct', 'proxied']
export const states = {
  ok: '正常',
  off: '未开启',
  failed: '失败',
  unavailable: '无法确认',
  pending: '待采样',
  paused: '已暂停',
}
export type CardState = keyof typeof states
export const tones: Record<CardState, string> = {
  ok: 'green',
  off: 'neutral',
  failed: 'red',
  unavailable: 'orange',
  pending: 'neutral',
  paused: 'neutral',
}

export function lanState(v: number): CheckState {
  return v === -2 ? 'off' : v === -3 ? 'unavailable' : v < 0 ? 'failed' : 'ok'
}
export function resultState(r: LayerSample, path: PathKey) {
  return path === 'lan' ? lanState(r.lan) : r[path].state
}
export function enabled(c: LayerConfig, path: PathKey) {
  return path === 'proxied' ? c.viaProxy : c[path]
}
export function sampleTime(r: LayerSample, path: PathKey) {
  return path === 'lan' ? r.lan : r[path].ttfb
}
export function signed(v: number, decimals = 0) {
  return (v > 0 ? '+' : '') + v.toFixed(decimals) + ' ms'
}
export function problem(v: WebResult) {
  return v.code >= 400 ? 'HTTP ' + v.code : v.reason
}
export function describe(r: LayerSample, path: PathKey) {
  if (path === 'lan') {
    if (r.lan === -3) return r.link.name ? '系统无法执行网关 Ping' : '未找到实体 IPv4 网关'
    if (r.lan === -1) return '网关未回复 Ping'
    if (r.lan === -2) return '实体网关 Ping'
    return (
      (r.link.kind === 'wifi' ? 'Wi-Fi' + (r.link.wifi >= 0 ? ' ' + r.link.wifi + '%' : '') : '以太网') +
      ' · ' +
      r.link.gateway
    )
  }
  const v = r[path]
  if (v.state === 'failed' || v.state === 'unavailable') return problem(v)
  return path === 'direct' ? (r.link.name || '实体网卡') + ' · HTTPS' : r.label || r.proxy || '本机代理'
}
function spike(row: LayerSample, path: PathKey, history: LayerSample[]) {
  if (!history.length || history[0].at !== row.at || row.gap || resultState(row, path) !== 'ok')
    return false
  const values: number[] = []
  for (const prev of history.slice(1, 11)) {
    if (resultState(prev, path) !== 'ok') break
    values.push(sampleTime(prev, path))
    if (prev.gap) break
  }
  if (values.length < 5) return false
  values.sort((a, b) => a - b)
  const median =
    (values[Math.floor((values.length - 1) / 2)] + values[Math.floor(values.length / 2)]) / 2
  const current = sampleTime(row, path)
  return current >= median * 2 && current - median >= (path === 'lan' ? 20 : 100)
}

export function diagnose(
  row: LayerSample | null,
  c: LayerConfig,
  paused: boolean,
  history: LayerSample[] = [],
) {
  if (paused) return '监测已暂停，以下统计和记录保留了所选时段内的历史数据。'
  if (!c.lan && !c.direct && !c.viaProxy)
    return '三层监测已关闭。可在路径设置中单独开启局域网、直连或代理探测。'
  if (!row) return '正在识别网卡并采集首轮数据。HTTPS 请求最多等待 8 秒。'
  const { lan, direct: d, proxied: p } = row
  if (p.state === 'failed' && p.phase === 'connect')
    return '本机代理端口未连通。请确认代理软件正在运行，并核对地址和端口。'
  if (d.state === 'unavailable') return d.reason + '。本轮无法确认直连质量，不计作直连失败。'
  if (d.state === 'failed' && p.state === 'failed') {
    if (lan === -1) return '网关与两条 HTTPS 路径均未响应或请求失败，建议先检查本机连接和路由器。'
    if (d.phase === 'http' && p.phase === 'http')
      return '两条路径都收到了 HTTP 错误响应，请先检查目标服务是否支持 HEAD 请求。'
    return '两条 HTTPS 路径都失败。先对比失败阶段，再换一个测试网址排除目标服务问题。'
  }
  if (p.state === 'failed') {
    const prefix = d.state === 'ok' ? '直连成功，' : ''
    if (p.phase === 'tunnel')
      return prefix + '本机代理端口可达，但代理协商失败。请核对协议、代理规则和上游连接。'
    if (p.phase === 'http')
      return prefix + '代理请求收到 HTTP ' + p.code + '，目标服务可能限制代理出口或 HEAD 请求。'
    if (p.phase === 'tls') return prefix + '代理路径的 TLS 握手或证书校验失败。请核对系统时间与证书。'
    return prefix + '代理路径未取得有效响应，请检查代理线路或目标服务。'
  }
  if (d.state === 'failed') {
    if (d.phase === 'dns') return '系统解析测试域名失败，请检查 DNS 或代理的域名解析策略。'
    return (
      (p.state === 'ok' ? '代理请求成功，' : '') +
      '直连路径出现 ' +
      problem(d) +
      '。请检查实体出口、网络策略或目标服务。'
    )
  }
  if (lan === -1) return '网关未回复 Ping。路由器可能限制 ICMP，单次未响应无法证明局域网中断。'
  if (lan === -3)
    return row.link.name
      ? '本机无法执行实体网关 Ping，本轮不计入丢包。'
      : '未能确认实体 IPv4 网关。请检查网卡状态和默认路由。'
  if (spike(row, 'lan', history))
    return '网关 Ping 比近期明显升高。建议检查 Wi-Fi 干扰、路由器负载或本机占用。'
  const directSlow = spike(row, 'direct', history)
  const proxySlow = spike(row, 'proxied', history)
  if (directSlow && proxySlow)
    return '两条路径的首字节耗时都比近期明显升高，建议换测试网址对比目标服务与共用链路。'
  if (proxySlow && d.state === 'ok')
    return '代理首字节耗时明显升高，直连未见同等增幅。可对比代理协商和 TLS 耗时。'
  if (directSlow && p.state === 'ok')
    return '直连首字节耗时明显升高，代理未见同等增幅。请对比解析、建连和握手各阶段。'
  if (d.state === 'ok' && p.state === 'ok') {
    const delta = p.ttfb - d.ttfb
    return (
      (lan >= 0 ? '三条路径均有响应。' : '两条 HTTPS 路径均有响应。') +
      (delta === 0
        ? '本轮首字节耗时相同。'
        : '本轮代理首字节比直连' + (delta > 0 ? '慢 ' : '快 ') + Math.abs(delta) + ' ms。')
    )
  }
  if (p.state === 'ok') return '通过指定端口访问成功。代理软件如何转发请求取决于它的分流规则。'
  if (d.state === 'ok') return '实体网卡已绑定，直连请求成功。开启代理监测后可对比两条路径。'
  return '实体网关有响应。要比较直连和代理访问，请在路径设置中开启两项 HTTPS 监测。'
}

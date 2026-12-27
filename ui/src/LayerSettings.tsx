import { useState, type FormEvent } from 'react'
import { Save } from 'lucide-react'
import { api, type Config, type LayerConfig } from './api'
import { Dialog } from './Widgets'

export function LayerFields({
  value,
  change,
}: {
  value: LayerConfig
  change: (next: LayerConfig) => void
}) {
  const toggle = (key: 'lan' | 'direct' | 'viaProxy', title: string, desc: string) => (
    <div className="settingRow">
      <div>
        <b>{title}</b>
        <p>{desc}</p>
      </div>
      <button
        type="button"
        className="switch"
        role="switch"
        aria-checked={value[key]}
        aria-label={title}
        onClick={() => change({ ...value, [key]: !value[key] })}
      >
        <i />
      </button>
    </div>
  )
  return (
    <div className="layerFields">
      {toggle('lan', '局域网监测', '自动识别实体网卡，用 Ping 测量到网关的往返时间。')}
      {toggle('direct', '直连监测', '绑定实体 IPv4 网卡，可能绕过代理并向目标暴露真实出口 IP。')}
      {toggle('viaProxy', '代理监测', '指定本机 HTTP 或 SOCKS5 代理，连接失败时不会回退到直连。')}
      <div className="fields">
        <label>
          HTTPS 测试网址
          <input
            aria-label="HTTPS 测试网址"
            type="url"
            autoComplete="off"
            spellCheck={false}
            maxLength={400}
            required={value.viaProxy || value.direct}
            value={value.url}
            onChange={(e) => change({ ...value, url: e.target.value.trim() })}
          />
          <small>两条路径共用，限 443 端口，不含凭证、查询参数或片段</small>
        </label>
        <label>
          本机代理地址
          <input
            aria-label="本机代理地址"
            placeholder="http://127.0.0.1:7890"
            type="text"
            spellCheck={false}
            autoComplete="off"
            maxLength={80}
            required={value.viaProxy}
            value={value.proxy}
            onChange={(e) => change({ ...value, proxy: e.target.value.trim() })}
          />
          <small>按代理软件的实际端口填写，也支持 socks5://127.0.0.1:1080</small>
        </label>
        <label>
          三层采样间隔（秒）
          <input
            aria-label="三层采样间隔（秒）"
            type="number"
            min={15}
            max={300}
            required
            value={value.interval || ''}
            onChange={(e) => change({ ...value, interval: Number(e.target.value) })}
          />
          <small>15 至 300 秒，独立于概览的 Ping 频率</small>
        </label>
        <label>
          线路备注（可选）
          <input
            aria-label="线路备注"
            type="text"
            autoComplete="off"
            placeholder="例如 家庭线路"
            maxLength={32}
            value={value.label}
            onChange={(e) => change({ ...value, label: e.target.value })}
          />
          <small>手动标记代理线路，不读取节点信息</small>
        </label>
      </div>
    </div>
  )
}

export function LayerDialog({
  config,
  close,
  saved,
}: {
  config: Config
  close: () => void
  saved: () => void
}) {
  const [value, change] = useState(config.layers)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  async function submit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await api.Configure({ ...config, layers: value })
      saved()
      close()
    } catch (err) {
      setError(String(err))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Dialog title="三层监测设置" close={close} busy={busy}>
      <form onSubmit={submit} className="layerForm">
        <LayerFields value={value} change={change} />
        {error && (
          <p role="alert" className="negative">
            {error}
          </p>
        )}
        <footer>
          <button type="button" className="btn" disabled={busy} onClick={close}>
            取消
          </button>
          <button className="btn primary" type="submit" disabled={busy}>
            <Save size={15} />
            保存设置
          </button>
        </footer>
      </form>
    </Dialog>
  )
}

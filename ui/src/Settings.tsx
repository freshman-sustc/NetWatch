import { useEffect, useState, type FormEvent } from 'react'
import { CircleHelp, Database, RotateCcw, Save } from 'lucide-react'
import { api, type Config, type Desktop } from './api'
import { Dialog } from './Widgets'
import { LayerFields } from './LayerSettings'

export default function Settings({
  value,
  done,
  desktop,
}: {
  value: Config
  done: () => void
  desktop?: Desktop
}) {
  const closeHint =
    desktop?.platform === 'darwin'
      ? '在 macOS 菜单栏中打开 NetWatch，或使用应用菜单的“显示主窗口”。'
      : desktop?.platform === 'linux' && !desktop.tray
        ? '当前桌面未提供托盘，关闭窗口时会最小化到任务栏。'
        : '从托盘菜单打开 NetWatch，或再次启动程序恢复窗口。'
  const [c, setC] = useState(value)
  const [path, setPath] = useState('')
  useEffect(() => {
    void api
      .DataDirectory()
      .then(setPath)
      .catch(() => setPath('无法读取目录'))
  }, [])
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const [confirm, setConfirm] = useState(false)
  async function save() {
    setSaving(true)
    setError('')
    try {
      await api.Configure(c)
      done()
    } catch (e) {
      setError(String(e))
    } finally {
      setSaving(false)
      setConfirm(false)
    }
  }
  function submit(e: FormEvent) {
    e.preventDefault()
    if (c.retention < value.retention) setConfirm(true)
    else void save()
  }
  const text = (key: 'primary' | 'backup' | 'gateway' | 'host', label: string, hint: string) => (
    <label>
      {label}
      <input
        type="text"
        aria-label={label}
        spellCheck={false}
        maxLength={key === 'host' ? 253 : 15}
        value={c[key]}
        required={key !== 'gateway'}
        placeholder={key === 'gateway' ? '自动检测' : ''}
        onChange={(e) => setC({ ...c, [key]: e.target.value.trim() })}
      />
      <small>{hint}</small>
    </label>
  )
  const number = (
    key: 'interval' | 'timeout' | 'threshold' | 'retention',
    label: string,
    min: number,
    max: number,
    hint: string,
  ) => (
    <label>
      {label}
      <input
        type="number"
        aria-label={label}
        min={min}
        max={max}
        required
        value={c[key] || ''}
        onChange={(e) => setC({ ...c, [key]: Number(e.target.value) })}
      />
      <small>{hint}</small>
    </label>
  )
  return (
    <form onSubmit={submit} className="settings">
      <section className="panel">
        <h2>探测目标</h2>
        <div className="fields">
          {text('primary', '主目标 IPv4', '用于统计延迟、抖动和 ICMP 丢包率')}
          {text('backup', '备用目标 IPv4', '用于交叉验证，建议选择另一条网络路径')}
          {text('gateway', '概览网关 IPv4', '留空按主目标路由检测，不改变三层监测的实体网关')}
          {text('host', 'DNS 测试域名', '使用系统解析，可能命中本机缓存')}
        </div>
      </section>
      <section className="panel">
        <h2>三层监测</h2>
        <LayerFields value={c.layers} change={(layers) => setC({ ...c, layers })} />
      </section>
      <section className="panel">
        <h2>采样与存储</h2>
        <div className="fields">
          {number('interval', '采样间隔（秒）', 3, 300, '允许 3 至 300 秒，间隔越短，记录越详细')}
          {number('timeout', '单次超时（毫秒）', 300, 5000, '300 至 5000 毫秒，不超过采样间隔的一半')}
          {number('threshold', '高延迟阈值（毫秒）', 10, 5000, '主目标延迟达到此值时记录事件')}
          {number('retention', '记录保留天数', 1, 90, '1 至 90 天，超过期限的记录会自动清理')}
        </div>
        <div className="settingRow">
          <div>
            <b>关闭窗口后继续在后台监测</b>
            <p>{c.tray ? closeHint : '关闭窗口后会退出程序并停止采样。'}</p>
          </div>
          <button
            type="button"
            className="switch"
            role="switch"
            aria-checked={c.tray}
            aria-label="关闭窗口后继续在后台监测"
            onClick={() => setC({ ...c, tray: !c.tray })}
          >
            <i />
          </button>
        </div>
        <p className="storage">
          <Database size={14} /> 本机数据目录 <code>{path}</code>
        </p>
      </section>
      <details className="panel help">
        <summary>
          <CircleHelp size={17} /> 指标口径与隐私说明
        </summary>
        <p>
          延迟取主目标的 ICMP
          往返时间，平均抖动取连续成功采样的相邻延迟差绝对值均值。丢包率为主目标未回复次数占总采样数的比例。网关或目标可能拒绝回复
          Ping。
        </p>
        <p>
          两个外网目标同时未回复时，程序会尝试与它们的 TCP 443
          端口建立连接。连续两轮全部失败才记录探测中断。中断也可能由策略限制引起，无法单独证明运营商故障。
        </p>
        <p>
          探测会向配置的目标发送网络请求。采样和设置保存在本机，无需登录，也不会自动上传。暂停期间不记录，重启程序会自动恢复监测。
        </p>
      </details>
      <div className="actions">
        {error && (
          <span className="negative" role="alert">
            {error}
          </span>
        )}
        <button
          type="button"
          className="btn"
          onClick={async () => {
            setC(await api.Defaults())
            setError('')
          }}
        >
          <RotateCcw size={15} />
          恢复默认
        </button>
        <button className="btn primary" type="submit" disabled={saving}>
          <Save size={15} />
          保存设置
        </button>
      </div>
      {confirm && (
        <Dialog title="缩短记录保留时间" close={() => setConfirm(false)} busy={saving}>
          <p>保存后，程序将在监测时删除 {c.retention} 天以前的记录。需要留存的记录请先导出。</p>
          <footer>
            <button type="button" className="btn" onClick={() => setConfirm(false)}>
              取消
            </button>
            <button className="btn primary" type="button" disabled={saving} onClick={save}>
              确认保存
            </button>
          </footer>
        </Dialog>
      )}
    </form>
  )
}

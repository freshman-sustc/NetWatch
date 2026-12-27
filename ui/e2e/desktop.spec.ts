import { test, expect } from '@playwright/test'
import { resolve } from 'node:path'
import type { Config, Incident, Sample, Status, LayerSample, LayerStats } from '../src/api'

// Synthetic bridge only in this test context. The real desktop check uses a temporary database.
test.beforeEach(async ({ page }) => {
  // Test the packaged UI, without opening a local HTTP port.
  await page.route('**/*', (route) => {
    const url = new URL(route.request().url())
    if (url.hostname !== 'netwatch.test') return route.abort()
    const file = url.pathname === '/' ? 'index.html' : url.pathname.slice(1)
    if (file !== 'index.html' && !/^assets\/[\w.-]+\.(css|js|svg)$/.test(file)) {
      return route.fulfill({ status: 404, body: '' })
    }
    return route.fulfill({ path: resolve('dist', file) })
  })
  await page.clock.setFixedTime(new Date('2026-06-08T10:40:00Z'))
  await page.addInitScript(() => {
    const c: Config = {
      primary: '223.5.5.5',
      backup: '119.29.29.29',
      gateway: '',
      host: 'www.qq.com',
      interval: 5,
      threshold: 150,
      timeout: 1500,
      retention: 30,
      tray: true,
      layers: {
        lan: true,
        direct: true,
        viaProxy: true,
        proxy: 'http://127.0.0.1:7890',
        label: '家庭线路',
        url: 'https://example.org/',
        interval: 30,
      },
    }
    const now = Date.now()
    const records: Sample[] = Array.from({ length: 180 }, (_, i) => {
      const p =
        i === 47
          ? 161
          : i === 102 || i === 103
            ? -1
            : i === 179
              ? 28
              : Math.round(
                  30 +
                    Math.sin(i * 0.7) * 4 +
                    Math.cos(i * 1.9) * 3 +
                    Math.sin(i * 0.1) * 5 +
                    Math.pow(Math.max(0, Math.sin(i * 0.195)), 7) * 17 +
                    Math.pow(Math.max(0, Math.cos(i * 1.45)), 3) * 6,
                )
      return {
        ...c,
        gateway: '192.0.2.1',
        wifi: 86,
        at: now - (179 - i) * 5000,
        p,
        b: p < 0 ? -1 : 40,
        g: 3 + (i % 5),
        d: 9,
        tcp: p < 0 ? -1 : -2,
        jitter: 4,
        kind: p < 0 ? 'unreachable' : p >= 150 ? 'slow' : 'ok',
        gap: false,
      }
    })
    const rounds: LayerSample[] = Array.from({ length: 30 }, (_, i) => ({
      at: now - i * 30000,
      gap: i === 29,
      interval: 30,
      route: 'virtual',
      link: { name: 'Wi-Fi', gateway: '192.0.2.1', kind: 'wifi', wifi: 86 },
      lan: 2 + (i % 4),
      url: c.layers.url,
      proxy: c.layers.proxy,
      label: c.layers.label,
      direct: {
        state: 'ok',
        phase: '',
        reason: '',
        dns: 4,
        connect: 16,
        tunnel: -2,
        tls: 27,
        ttfb: 72 + (i % 6),
        code: 200,
      },
      proxied:
        i === 11 || i === 10
          ? {
              state: 'failed',
              phase: 'connect',
              reason: '代理端口连接失败',
              dns: -2,
              connect: 1,
              tunnel: -2,
              tls: -2,
              ttfb: -2,
              code: 0,
            }
          : {
              state: 'ok',
              phase: '',
              reason: '',
              dns: -2,
              connect: 1,
              tunnel: 46,
              tls: 52,
              ttfb: 138 + (i % 8),
              code: 200,
            },
    }))
    const stats = (path: 'lan' | 'direct' | 'proxied'): LayerStats => {
      const values = rounds.map((r) => (path === 'lan' ? r.lan : r[path].ttfb))
      const successful = values.filter((v) => v >= 0)
      const changes = values
        .slice(1)
        .map((v, i) => (v < 0 || values[i] < 0 ? -1 : Math.abs(v - values[i])))
        .filter((v) => v >= 0)
      const mean = (list: number[]) => list.reduce((a, b) => a + b, 0) / list.length
      return {
        total: 30,
        failed: 30 - successful.length,
        unknown: 0,
        incidents: path === 'proxied' ? 1 : 0,
        successRate: (successful.length / 30) * 100,
        average: mean(successful),
        jitter: mean(changes),
        peak: Math.max(...successful),
      }
    }
    const state: Status = {
      paused: false,
      error: '',
      config: { ...c },
      live: records[179],
      layer: rounds[0],
      layerError: '',
      measuring: false,
    }
    const incidents: Incident[] = [
      {
        id: 2,
        start: records[102].at,
        last: records[103].at,
        end: records[104].at,
        count: 2,
        peak: -1,
        kind: 'outage',
        hint: '网关有响应，两个外网目标的 Ping 和 TCP 443 均失败。建议核实上游链路与探测策略。',
      },
      {
        id: 1,
        start: records[47].at,
        last: records[47].at,
        end: records[48].at,
        count: 1,
        peak: 161,
        kind: 'slow',
        hint: '主目标达到延迟阈值。对比网关和备用目标，判断波动是否只出现在某条路径。',
      },
    ]
    let update = () => {}
    window.runtime = {
      EventsOn: (_, cb) => {
        update = cb
        return () => {}
      },
      WindowSetDarkTheme() {},
      WindowSetLightTheme() {},
    }
    window.go = {
      main: {
        App: {
          Desktop: async () => ({ platform: 'windows', version: '1.2.0', arch: 'amd64', tray: true }),
          Status: async () => structuredClone(state),
          Defaults: async () => ({
            ...c,
            layers: { ...c.layers, direct: false, viaProxy: false, label: '' },
          }),
          LayerOverview: async () => ({
            rounds: 30,
            mixed: false,
            pairs: 28,
            delta:
              rounds.reduce(
                (sum, r) => sum + (r.proxied.state === 'ok' ? r.proxied.ttfb - r.direct.ttfb : 0),
                0,
              ) / 28,
            lan: stats('lan'),
            direct: stats('direct'),
            proxied: stats('proxied'),
            recent: rounds,
            events: [
              {
                layer: 'proxied',
                start: rounds[11].at,
                last: rounds[10].at,
                recovered: rounds[9].at,
                count: 2,
                reason: '代理端口连接失败',
                phase: 'connect',
                code: 0,
                label: '家庭线路',
              },
            ],
          }),
          CheckLayers: async () => {
            state.layer = { ...rounds[0], at: Date.now() + 1000 }
            update()
          },
          DataDirectory: async () => 'NetWatch-data',
          SetPaused: async (v) => {
            state.paused = v
            state.layer = v ? null : rounds[0]
            update()
          },
          Configure: async (v) => {
            if (v.layers.viaProxy && !v.layers.proxy.includes('127.0.0.1'))
              throw Error('请填写本机代理地址')
            state.config = { ...v }
            state.layer = {
              ...rounds[0],
              label: v.layers.label,
              proxy: v.layers.proxy,
              lan: v.layers.lan ? 2 : -2,
              proxied: { ...rounds[0].proxied, state: v.layers.viaProxy ? 'ok' : 'off' },
              direct: { ...rounds[0].direct, state: v.layers.direct ? 'ok' : 'off' },
            }
            update()
          },
          Export: async (_, format) =>
            format === 'layers' ? 'example-layers.csv' : 'example.' + format,
          ExitApp: async () => {},
          Samples: async (p) => {
            const rows = records
              .filter(
                (v) =>
                  v.at >= p.window.from &&
                  v.at <= p.window.to &&
                  (!p.kind || v.kind === p.kind || (p.kind === 'abnormal' && v.kind !== 'ok')),
              )
              .reverse()
            return { items: rows.slice(p.offset, p.offset + p.limit), total: rows.length }
          },
          Events: async (p) => {
            const rows = incidents.filter((v) => !p.kind || v.kind === p.kind)
            const hours = Array.from({ length: 24 }, () => 0)
            for (const row of rows) hours[new Date(row.start).getHours()]++
            return { items: rows, total: rows.length, hours }
          },
          Overview: async (w) => ({
            window: w,
            latest: state.live,
            events: incidents,
            stats: {
              total: records.length,
              lost: 2,
              average: 35,
              jitter: 6.2,
              peak: 161,
              min: 18,
              dnsFailures: 0,
              outages: 1,
              outageMS: 10000,
              first: records[0].at,
              last: now,
            },
            points: records.map((r) => ({ ...r, n: 1, lost: r.p < 0 ? 1 : 0, peak: r.p })),
          }),
        },
      },
    }
  })
  await page.goto('/')
  await expect(page.locator('.metric').first()).toContainText('28')
})

test('trend, theme and pause', async ({ page }, info) => {
  await expect(page.getByText('1.11', { exact: false })).toBeVisible()
  await expect(page.locator('.plot svg')).toBeVisible()
  await page.screenshot({ path: info.outputPath('overview.png') })
  await page.getByRole('button', { name: '备用目标', exact: true }).click()
  await page.getByRole('button', { name: '7 天', exact: true }).click()
  await page.locator('.plot').hover()
  await expect(page.locator('.plotTip')).toContainText('DNS')
  await page.getByText('暂停监测').click()
  await expect(page.getByText('已暂停', { exact: true })).toBeVisible()
  await page.getByText('继续监测').click()
  await page.getByText('深色模式').click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await page.screenshot({ path: info.outputPath('dark.png'), animations: 'disabled' })
  await page.reload()
  await expect(page.getByText('浅色模式')).toBeVisible()
})

test('events drill down into samples and return', async ({ page }) => {
  await page.getByText('查看全部').click()
  await page.getByLabel('筛选类型').selectOption('outage')
  await expect(page.locator('button.eventRow')).toHaveCount(1)
  await expect(page.getByLabel('异常时间分布')).toContainText('开始时间')
  await page.locator('button.eventRow').first().click()
  await expect(page.locator('button.sampleRow')).toHaveCount(15)
  await page.getByLabel('筛选类型').selectOption('unreachable')
  await expect(page.locator('button.sampleRow')).toHaveCount(2)
  await page.locator('button.sampleRow').first().click()
  await expect(page.getByRole('dialog')).toContainText('TCP 复核')
  await page.keyboard.press('Escape')
  await page.getByText('返回事件').click()
  await expect(page.locator('h1')).toContainText('异常事件')
})

test('pages and calendar filters', async ({ page }) => {
  await page.locator('nav').getByText('历史记录').click()
  await expect(page.locator('button.sampleRow')).toHaveCount(40)
  await page.getByLabel('下一页').click()
  await expect(page.locator('.pagination')).toContainText('2 / 5')
  await page.getByLabel('上一页').click()
  await page.getByLabel('筛选类型').selectOption('abnormal')
  await expect(page.locator('button.sampleRow')).toHaveCount(3)
  await page.getByLabel('开始日期').fill('2026-06-05')
  await page.getByLabel('结束日期').fill('2026-06-05')
  await page.getByText('查询', { exact: true }).click()
  await expect(page.locator('.empty')).toContainText('没有记录')
})

test('export formats and settings', async ({ page }) => {
  await page.getByText('导出报告').click()
  await page.getByText('采样明细 · CSV').click()
  await page.getByText('选择保存位置').click()
  await expect(page.getByRole('status')).toContainText('example.csv')
  await page.locator('nav').getByText('监测设置').click()
  await page.getByRole('spinbutton', { name: /^采样间隔/ }).fill('10')
  await page.getByLabel(/记录保留天数/).fill('7')
  await page.getByText('保存设置').click()
  await expect(page.getByRole('dialog')).toContainText('7 天')
  await page.getByText('取消', { exact: true }).click()
  await page.getByText('恢复默认').click()
  await page.getByRole('spinbutton', { name: /^采样间隔/ }).fill('10')
  await page.getByRole('switch', { name: '关闭窗口后继续在后台监测' }).click()
  await page.getByText('保存设置').click()
  await expect(page.locator('header')).toContainText('每 10 秒采样')
})

test('settings explain how to reopen the window on each desktop', async ({ page }) => {
  await page.locator('nav').getByText('监测设置').click()
  await expect(page.getByText(/从托盘菜单打开/)).toBeVisible()
  for (const [platform, tray, hint] of [
    ['linux', false, '最小化到任务栏'],
    ['linux', true, '从托盘菜单打开'],
    ['darwin', true, '在 macOS 菜单栏中打开'],
  ] as const) {
    await page.evaluate(
      ({ platform, tray }) => {
        window.go!.main.App.Desktop = async () => ({ platform, tray, version: '1.2.0', arch: 'arm64' })
        window.dispatchEvent(new Event('focus'))
      },
      { platform, tray },
    )
    await expect(page.getByText(hint, { exact: false })).toBeVisible()
  }
  await page.getByRole('switch', { name: '关闭窗口后继续在后台监测' }).click()
  await expect(page.getByText(/关闭窗口后会退出程序/)).toBeVisible()
})

test('compact layout at minimum window size', async ({ page }, info) => {
  await page.setViewportSize({ width: 836, height: 525 })
  const check = async () => {
    const delta = await page.locator('main').evaluate((el) => el.scrollWidth - el.clientWidth)
    expect(delta).toBeLessThanOrEqual(1)
  }
  await check()
  await page.screenshot({ path: info.outputPath('compact.png'), fullPage: true })
  for (const label of ['三层监测', '历史记录', '异常事件', '监测设置']) {
    await page.locator('nav').getByText(label).click()
    await expect(page.locator('h1')).toContainText(label)
    if (label === '三层监测') {
      await expect(page.locator('.layerEvent .positive')).toBeVisible()
      await page.screenshot({ path: info.outputPath('compact-layers.png'), animations: 'disabled' })
      await page.getByText('路径设置', { exact: true }).click()
      await page.getByText('保存设置').click()
      await expect(page.getByRole('dialog')).toHaveCount(0)
    }
    await check()
  }
})

test('compare the same HTTPS target and inspect proxy recovery', async ({ page }, info) => {
  await page.getByText('查看三层监测').click()
  await expect(page.locator('.layerCard')).toHaveCount(3)
  await expect(page.locator('.proxied.layerCard')).toContainText('93.3%')
  await expect(page.locator('.layerDiagnosis')).toContainText('慢 66 ms')
  await expect(page.locator('.stageSum').first()).toContainText('72 ms')
  await expect(page.locator('.stageSum').last()).toContainText('138 ms')
  await expect(page.locator('.layerEvent .positive')).toContainText('1 分 后恢复')
  await page.setViewportSize({ width: 1220, height: 960 })
  await page.screenshot({ path: info.outputPath('layers.png'), animations: 'disabled' })
  await page.getByLabel('筛选路径').selectOption('direct')
  await expect(page.locator('.empty')).toContainText('没有该路径的失败记录')
  await page.getByText('逐轮记录').click()
  await expect(page.locator('button.layerLog')).toHaveCount(30)
  await page.locator('button.layerLog').nth(10).click()
  await expect(page.getByRole('dialog')).toContainText('代理端口连接失败')
  await page.keyboard.press('Escape')
  await page.locator('main').evaluate((el) => el.scrollTo(0, 0))
  await page.getByText('立即测量').click()
  await expect(page.locator('header p')).toContainText('18:40:01')
  await page.getByText('暂停监测').click()
  await expect(page.getByText('立即测量')).toBeDisabled()
  await expect(page.locator('.layerCard[data-state=paused]')).toHaveCount(3)
  await page.getByText('继续监测').click()
  await page.getByText('导出报告').click()
  await expect(page.locator('.format[aria-pressed=true]')).toContainText('三层监测')
  await page.getByText('选择保存位置').click()
  await expect(page.getByRole('status')).toContainText('example-layers.csv')
})

test('layer settings and disabled pathways', async ({ page }, info) => {
  await page.locator('nav').getByText('三层监测').click()
  await page.getByText('路径设置', { exact: true }).click()
  await expect(page.getByRole('dialog')).toContainText('真实出口 IP')
  await page.screenshot({ path: info.outputPath('path-settings.png') })
  await page.getByLabel('本机代理地址', { exact: true }).fill('http://example.org:7890')
  await page.getByText('保存设置').click()
  await expect(page.getByRole('alert')).toContainText('本机代理')
  await page.getByLabel('本机代理地址', { exact: true }).fill('socks5://127.0.0.1:1080')
  await page.getByLabel('线路备注', { exact: true }).fill('自选线路')
  await page.getByRole('switch', { name: '直连监测' }).click()
  await page.getByText('保存设置').click()
  await expect(page.locator('.direct.layerCard')).toContainText('未开启')
  await expect(page.locator('.proxied.layerCard')).toContainText('自选线路')
  await page.getByText('路径设置', { exact: true }).click()
  await page.getByRole('switch', { name: '代理监测' }).click()
  await page.getByRole('switch', { name: '局域网监测' }).click()
  await page.getByText('保存设置').click()
  await expect(page.locator('.layerCard[data-state=off]')).toHaveCount(3)
  await expect(page.getByText('立即测量')).toBeDisabled()
})

test('TUN, DNS and proxy failure explanations', async ({ page }, info) => {
  await page.locator('nav').getByText('三层监测').click()
  const simulate = async (kind: string) => {
    await page.evaluate(async (kind) => {
      const app = window.go.main.App
      const state = await app.Status()
      const row = state.layer!
      row.direct.state = kind === 'dns' ? 'unavailable' : 'ok'
      row.direct.reason = kind === 'dns' ? '没有真实公网 IPv4' : ''
      row.proxied.state = kind === 'dns' ? 'ok' : 'failed'
      row.proxied.phase = kind
      row.proxied.reason = kind === 'tunnel' ? '代理协商失败' : '代理端口连接失败'
      if (kind !== 'dns') {
        row.proxied.ttfb = -2
        row.proxied.code = 0
      }
      app.Status = async () => state
      window.dispatchEvent(new Event('focus'))
    }, kind)
  }
  await simulate('dns')
  await expect(page.locator('.layerDiagnosis')).toContainText('不计作直连失败')
  await simulate('connect')
  await expect(page.locator('.layerDiagnosis')).toContainText('本机代理端口未连通')
  await simulate('tunnel')
  await expect(page.locator('.layerDiagnosis')).toContainText('代理协商失败')
  await page.getByText('深色模式').click()
  await page.screenshot({ path: info.outputPath('layers-dark.png'), animations: 'disabled' })
})

test('layer spikes respect the session boundary', async ({ page }) => {
  await page.locator('nav').getByText('三层监测').click()
  await expect(page.locator('.layerDiagnosis')).toContainText('慢 66 ms')
  const setReadings = async (lan: number, proxied: number, gap: boolean) => {
    await page.evaluate(
      async ({ lan, proxied, gap }) => {
        const app = window.go.main.App
        const state = await app.Status()
        const row = state.layer!
        row.lan = lan
        row.proxied.ttfb = proxied
        row.gap = gap
        app.Status = async () => state
        window.dispatchEvent(new Event('focus'))
      },
      { lan, proxied, gap },
    )
  }
  await setReadings(90, 800, false)
  await expect(page.locator('.layerDiagnosis')).toContainText('网关 Ping 比近期明显升高')
  await setReadings(2, 800, false)
  await expect(page.locator('.layerDiagnosis')).toContainText('代理首字节耗时明显升高')
  await setReadings(2, 800, true)
  await expect(page.locator('.layerDiagnosis')).toContainText('慢 728 ms')
})

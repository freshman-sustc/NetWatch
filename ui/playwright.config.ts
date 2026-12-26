import { defineConfig } from '@playwright/test'

export default defineConfig({
  testDir: './e2e',
  workers: 1,
  retries: 0,
  timeout: 20000,
  use: {
    channel: process.env.NETWATCH_BROWSER || 'msedge',
    viewport: { width: 1220, height: 826 },
    locale: 'zh-CN',
    timezoneId: 'Asia/Shanghai',
    baseURL: 'https://netwatch.test',
    screenshot: 'only-on-failure',
  },
})

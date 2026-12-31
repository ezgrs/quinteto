import { defineConfig } from '@playwright/test'

const origin = 'http://127.0.0.1:4176'

export default defineConfig({
  testDir: './tests',
  use: {
    baseURL: origin,
    channel: process.env.QUINTETO_E2E_CHANNEL,
    trace: 'retain-on-failure',
  },
  webServer: {
    command: 'go -C ../server run ./cmd/quinteto -addr 127.0.0.1:4176',
    url: origin + '/healthz',
    timeout: 60_000,
  },
})

// @playwright/test 1.49.1 配置。关键三条：retries 默认 0、trace 失败留存、单浏览器。
const { defineConfig, devices } = require('@playwright/test');

module.exports = defineConfig({
  testDir: './tests',
  timeout: 8000,
  retries: process.env.RETRIES ? Number(process.env.RETRIES) : 0, // 重试默认关，掩盖 flake；要演示时 RETRIES=2
  workers: 1,
  reporter: process.env.CI ? 'line' : 'list',
  use: {
    baseURL: process.env.BASE_URL || 'http://127.0.0.1:3210',
    trace: 'retain-on-failure',       // 失败留 trace，能回放定位是哪一步断的
    screenshot: 'only-on-failure',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
});

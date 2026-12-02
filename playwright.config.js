module.exports = {
  testDir: './tests/e2e',
  timeout: 30000,
  use: { baseURL: 'http://127.0.0.1:8080', browserName: 'chromium', viewport: { width: 1440, height: 1000 } },
  reporter: 'list',
  webServer: {
    command: process.platform === 'win32' && require('fs').existsSync('.tools/go/bin/go.exe') ? `"${require('path').resolve('.tools/go/bin/go.exe')}" run ./cmd/api` : 'go run ./cmd/api',
    url: 'http://127.0.0.1:8080/ready',
    timeout: 120000,
    reuseExistingServer: !process.env.CI,
    env: { APP_HOST: '127.0.0.1', APP_PORT: '8080', DATABASE_PATH: './data/taskflow-e2e.db', RATE_LIMIT_RPS: '1000', RATE_LIMIT_BURST: '1000' },
  },
};

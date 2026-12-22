import { defineConfig } from '@playwright/test'

// Tests dans un vrai Chrome (mise en page) : npm run test:e2e. L'API est simulée dans chaque test.
export default defineConfig({
  testDir: 'e2e',
  testMatch: '*.e2e.ts',
  use: { baseURL: 'http://localhost:5199', browserName: 'chromium' },
  webServer: { command: 'npx vite --port 5199 --strictPort', url: 'http://localhost:5199', reuseExistingServer: false },
})

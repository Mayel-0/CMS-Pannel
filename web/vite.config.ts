/// <reference types="vitest/config" />
import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// Le build est embarqué dans le binaire Go (internal/ui).
export default defineConfig({
  plugins: [react()],
  build: { outDir: '../internal/ui/static', emptyOutDir: true },
  server: { proxy: { '/api': 'http://127.0.0.1:8080' } },
  test: { environment: 'jsdom', setupFiles: ['./src/setup.ts'] },
})

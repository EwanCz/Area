import { fileURLToPath, URL } from 'node:url'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  server: {
    proxy: {
      '/api': 'http://localhost:8080',
      '/docs': 'http://localhost:8080',
    },
  },
  test: {
    environment: 'jsdom',
    // Dates show in the local time zone: the tests fix it so they read the same on every machine.
    env: { TZ: 'UTC' },
    setupFiles: ['./src/test/setup.ts'],
  },
})

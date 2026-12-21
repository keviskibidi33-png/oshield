import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

const apiTarget = process.env.VITE_PROXY_TARGET || 'http://localhost:8080'
const devPort = Number(process.env.VITE_PORT) || 3000

export default defineConfig({
  plugins: [react()],
  server: {
    port: devPort,
    proxy: {
      '/v1': apiTarget,
    },
  },
  test: {
    environment: 'jsdom',
    globals: true,
    setupFiles: './src/test/setup.js',
  },
})

import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// In development (`npm run dev`) Vite forwards /api to the Go backend, just
// like nginx does in the Docker image, so the frontend code always calls /api.
export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      '/api': process.env.VITE_API_PROXY || 'http://localhost:8080',
    },
  },
})

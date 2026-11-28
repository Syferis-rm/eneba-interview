import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    // In dev, forward /api to the Go API so the browser only ever sees one
    // origin. Production does the same thing with a Vercel rewrite
    // (vercel.json), which is why the app never needs CORS.
    // API_PROXY lets a second copy run against another API port.
    proxy: {
      '/api': process.env.API_PROXY ?? 'http://localhost:8080',
    },
  },
})

import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

export default defineConfig({
  plugins: [react()],
  server: {
    // En développement, l'API vient du ptt-server local et de son certificat de test.
    proxy: { '/api': { target: 'https://127.0.0.1:8443', secure: false } },
  },
})

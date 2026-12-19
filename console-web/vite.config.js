import { execSync } from 'node:child_process'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

/** Version de la console : 0.1.<nombre de commits>, comme les apps Android, puis le commit. */
function version() {
  try {
    const git = (args) => execSync(`git ${args}`, { stdio: ['ignore', 'pipe', 'ignore'] }).toString().trim()
    return `0.1.${git('rev-list --count HEAD')} (${git('rev-parse --short HEAD')})`
  } catch {
    return 'inconnue' // construite sans l'historique git
  }
}

export default defineConfig({
  plugins: [react()],
  define: { __CONSOLE_VERSION__: JSON.stringify(version()) },
  server: {
    // En développement, l'API vient du ptt-server local et de son certificat de test.
    proxy: { '/api': { target: 'https://127.0.0.1:8443', secure: false } },
  },
})

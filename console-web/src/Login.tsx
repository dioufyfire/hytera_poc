import { useState } from 'react'
import { api } from './api'
import { useAction } from './ui'

export function Login({ expired, onDone }: { expired: boolean; onDone: () => Promise<void> }) {
  const [user, setUser] = useState('admin')
  const [password, setPassword] = useState('')
  const { busy, error, run } = useAction()

  return (
    <main className="login">
      <form
        onSubmit={e => {
          e.preventDefault()
          run(async () => {
            await api.login(user, password)
            await onDone()
          })
        }}
      >
        <h1>PoC Pro</h1>
        <p>Administration des radios</p>
        {expired && (
          <p className="warning" role="alert">
            Votre connexion a pris fin. Les alertes SOS ne sonnent plus ici : reconnectez-vous.
          </p>
        )}
        <label>
          Utilisateur
          <input value={user} onChange={e => setUser(e.target.value)} autoComplete="username" required />
        </label>
        <label>
          Mot de passe
          <input
            type="password" value={password} onChange={e => setPassword(e.target.value)}
            autoComplete="current-password" autoFocus required
          />
        </label>
        {error && <p className="error" role="alert">{error}</p>}
        <button className="primary" disabled={busy}>Se connecter</button>
      </form>
    </main>
  )
}

import { useState } from 'react'
import { api, type Brand } from './api'
import { logoUrl } from './brand'
import { useAction } from './ui'

export function Login({ brand, expired, onDone }: { brand: Brand; expired: boolean; onDone: () => Promise<void> }) {
  const [user, setUser] = useState('')
  const [password, setPassword] = useState('')
  const { busy, error, run } = useAction()
  const logo = logoUrl(brand)

  return (
    <main className="login">
      <section className="login-brand">
        {logo && <img src={logo} alt="" />}
        <h1>{brand.name || 'PoC Pro'}</h1>
        <p>Console radio : voix, positions, messages et alertes de vos équipes.</p>
      </section>
      <form
        onSubmit={e => {
          e.preventDefault()
          run(async () => {
            await api.login(user, password)
            await onDone()
          })
        }}
      >
        <h2>Connexion</h2>
        {expired && (
          <p className="warning" role="alert">
            Votre connexion a pris fin. Les alertes SOS ne sonnent plus ici : reconnectez-vous.
          </p>
        )}
        <label>
          Utilisateur
          <input value={user} onChange={e => setUser(e.target.value)} autoComplete="username" autoFocus required />
        </label>
        <label>
          Mot de passe
          <input
            type="password" value={password} onChange={e => setPassword(e.target.value)}
            autoComplete="current-password" required
          />
        </label>
        {error && <p className="error" role="alert">{error}</p>}
        <button className="primary" disabled={busy}>Se connecter</button>
        {brand.name && <small className="powered">PoC Pro</small>}
      </form>
    </main>
  )
}

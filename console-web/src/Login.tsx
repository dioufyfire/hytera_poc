import { useState } from 'react'
import { api, type Brand } from './api'
import { logoUrl } from './brand'
import { useAction } from './ui'

export function Login({ brand, expired, onDone }: { brand: Brand; expired: boolean; onDone: () => Promise<void> }) {
  const [user, setUser] = useState('')
  const [password, setPassword] = useState('')
  const [step, setStep] = useState<'password' | 'app' | 'recovery'>('password') // app : code du téléphone
  const [code, setCode] = useState('')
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
            const reply = await api.login(user, password, step === 'password' ? '' : code)
            if (reply?.second_factor) setStep('app')
            else await onDone()
          })
        }}
      >
        <h2>Connexion</h2>
        {expired && (
          <p className="warning" role="alert">
            Votre connexion a pris fin. Les alertes SOS ne sonnent plus ici : reconnectez-vous.
          </p>
        )}
        {step === 'password' ? <>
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
        </> : (
          <label key={step}>
            {step === 'app' ? 'Code à 6 chiffres' : 'Code de secours'}
            <input
              value={code} onChange={e => setCode(e.target.value)} required autoFocus spellCheck={false}
              autoComplete={step === 'app' ? 'one-time-code' : 'off'} inputMode={step === 'app' ? 'numeric' : 'text'}
              maxLength={step === 'app' ? 7 : 20}
            />
            <small>
              {step === 'app' ? "Affiché par l'application d'authentification de votre téléphone." : "Un des codes donnés à l'activation. Il ne servira qu'une fois."}
            </small>
          </label>
        )}
        {error && <p className="error" role="alert">{error}</p>}
        <button className="primary" disabled={busy}>Se connecter</button>
        {step !== 'password' && (
          <div className="login-other">
            <button type="button" onClick={() => { setCode(''); setStep(step === 'app' ? 'recovery' : 'app') }}>
              {step === 'app' ? 'Utiliser un code de secours' : "Utiliser l'application"}
            </button>
            <button type="button" onClick={() => { setCode(''); setPassword(''); setStep('password') }}>Changer de compte</button>
          </div>
        )}
        {brand.name && <small className="powered">PoC Pro</small>}
      </form>
    </main>
  )
}

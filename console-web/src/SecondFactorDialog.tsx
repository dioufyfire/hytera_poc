import { useEffect, useMemo, useRef, useState } from 'react'
import { encode } from 'uqr'
import { api } from './api'
import { Dialog } from './ui'

type Props = {
  /** Déjà active au moment d'ouvrir la fenêtre. */
  active: boolean
  /** Codes de secours restants. */
  left: number
  refresh: () => Promise<void>
  onClose: () => void
}

/** Active ou arrête la double authentification du compte connecté. */
export function SecondFactorDialog({ active, left, refresh, onClose }: Props) {
  const [was] = useState(active) // l'état change pendant l'activation, pas la fenêtre
  return was ? <DisableDialog left={left} refresh={refresh} onClose={onClose} /> : <EnableDialog refresh={refresh} onClose={onClose} />
}

/** Proposée une seule fois, à la première connexion d'un compte. */
export function SecondFactorOffer({ onAccept, onClose }: { onAccept: () => void; onClose: () => void }) {
  const accepted = useRef(false)
  return (
    <Dialog title="Protéger votre compte" submit="Activer maintenant" cancel="Plus tard"
      onSubmit={async () => { accepted.current = true }}
      onClose={() => {
        if (accepted.current) return onAccept()
        api.skipSecondFactor().catch(() => {}) // sinon elle sera proposée encore une fois
        onClose()
      }}>
      <p>
        Avec la double authentification, la console demande un code de votre téléphone en plus du mot de passe.
        Un mot de passe volé ne suffit alors plus pour entrer.
      </p>
      <p className="note">C'est facultatif. Vous pourrez aussi l'activer plus tard, dans le menu à votre nom, en haut de la console.</p>
    </Dialog>
  )
}

function EnableDialog({ refresh, onClose }: { refresh: () => Promise<void>; onClose: () => void }) {
  const [setup, setSetup] = useState<{ secret: string; uri: string } | null>(null)
  const [failed, setFailed] = useState('')
  const [code, setCode] = useState('')
  const [password, setPassword] = useState('')
  const [recovery, setRecovery] = useState<string[] | null>(null)
  const done = useRef(false)
  useEffect(() => { api.setupSecondFactor().then(setSetup, e => setFailed(e.message)) }, [])

  if (recovery) return <RecoveryDialog codes={recovery} onClose={onClose} />
  if (!setup) return <Dialog title="Double authentification" onClose={onClose}>{failed ? <p className="error" role="alert">{failed}</p> : <p>Préparation</p>}</Dialog>
  const save = async () => {
    const reply = await api.enableSecondFactor(password, code)
    done.current = true // la fenêtre reste, pour montrer les codes de secours
    setRecovery(reply.recovery)
    refresh()
  }
  return (
    <Dialog title="Activer la double authentification" submit="Activer" onSubmit={save} onClose={() => { if (!done.current) onClose() }}>
      <p>
        1. Dans une application d'authentification (Google Authenticator, Microsoft Authenticator ou autre),
        ajoutez un compte en scannant ce code.
      </p>
      <QRCode text={setup.uri} />
      <details className="by-hand">
        <summary>L'application est sur ce téléphone, ou le code ne se scanne pas</summary>
        <p><a href={setup.uri}>Ouvrir l'application d'authentification</a></p>
        <p>Ou recopiez cette clé dans l'application :</p>
        <code>{setup.secret.match(/.{1,4}/g)?.join(' ')}</code>
      </details>
      <label>
        2. Code à 6 chiffres affiché par l'application
        <input value={code} onChange={e => setCode(e.target.value)} required inputMode="numeric" autoComplete="one-time-code" maxLength={7} />
      </label>
      <label>
        3. Votre mot de passe de la console
        <input type="password" value={password} onChange={e => setPassword(e.target.value)} required autoComplete="current-password" />
      </label>
    </Dialog>
  )
}

function DisableDialog({ left, refresh, onClose }: { left: number; refresh: () => Promise<void>; onClose: () => void }) {
  const [code, setCode] = useState('')
  const [password, setPassword] = useState('')
  const save = async () => {
    await api.disableSecondFactor(password, code)
    await refresh()
  }
  return (
    <Dialog title="Double authentification active" submit="Désactiver" danger onSubmit={save} onClose={onClose}>
      <p>
        Il vous reste {left} code{left > 1 ? 's' : ''} de secours. Pour en avoir de nouveaux, ou pour changer de téléphone,
        désactivez la double authentification puis activez-la de nouveau.
      </p>
      <label>
        Votre mot de passe
        <input type="password" value={password} onChange={e => setPassword(e.target.value)} required autoComplete="current-password" />
      </label>
      <label>
        Code de l'application, ou code de secours
        <input value={code} onChange={e => setCode(e.target.value)} required autoComplete="one-time-code" maxLength={20} spellCheck={false} />
      </label>
    </Dialog>
  )
}

/** Montre les codes de secours, que le serveur ne pourra plus redonner. */
function RecoveryDialog({ codes, onClose }: { codes: string[]; onClose: () => void }) {
  const [copied, setCopied] = useState<'' | 'oui' | 'non'>('')
  const copy = () => navigator.clipboard.writeText(codes.join('\n')).then(() => setCopied('oui'), () => setCopied('non'))
  return (
    <Dialog title="Codes de secours" onClose={onClose}>
      <p>
        La double authentification est active. Gardez ces codes en lieu sûr, ailleurs que sur ce téléphone :
        chacun remplace une fois le code de l'application, si vous la perdez. Ils ne seront plus jamais affichés.
      </p>
      <code className="recovery">{codes.join('\n')}</code>
      <button type="button" onClick={copy}>{copied === 'oui' ? 'Codes copiés' : 'Copier les codes'}</button>
      {copied === 'non' && <p className="error" role="alert">Le navigateur a refusé la copie. Sélectionnez le texte à la main.</p>}
      <label className="check"><input type="checkbox" required /> J'ai gardé ces codes en lieu sûr</label>
    </Dialog>
  )
}

/** Toujours noir sur blanc, même en mode sombre : certaines applications ne lisent pas l'inverse. */
function QRCode({ text }: { text: string }) {
  const { size, path } = useMemo(() => {
    const { size, data } = encode(text, { border: 4 })
    return { size, path: data.flatMap((row, y) => row.map((on, x) => (on ? `M${x} ${y}h1v1h-1z` : ''))).join('') }
  }, [text])
  return (
    <svg className="qr" viewBox={`0 0 ${size} ${size}`} role="img" aria-label="Code à scanner" shapeRendering="crispEdges">
      <rect width={size} height={size} fill="#fff" />
      <path d={path} fill="#000" />
    </svg>
  )
}

import { useEffect, useState } from 'react'

/** Dernière réponse du serveur : son heure et le temps qu'elle a pris. */
export type Pulse = { at: number; ms: number }

const LATE_MS = 6000 // la console interroge le serveur toutes les 2 s

/** Montre en direct que le serveur répond : le point bat à chaque réponse. */
export function ServerStatus({ pulse, offline }: { pulse: Pulse; offline: boolean }) {
  const [now, setNow] = useState(Date.now)
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(timer)
  }, [])

  const age = Math.max(0, now - pulse.at)
  const down = offline || age > LATE_MS
  return (
    <span className={down ? 'server down' : 'server'} title={`Dernière réponse à ${new Date(pulse.at).toLocaleTimeString('fr')}`}>
      <i key={pulse.at} aria-hidden="true" />
      <span role="status">{down ? 'Serveur injoignable' : 'Serveur en ligne'}</span>
      <small>{down ? `depuis ${Math.round(age / 1000)} s, état non à jour` : `réponse en ${pulse.ms} ms`}</small>
    </span>
  )
}

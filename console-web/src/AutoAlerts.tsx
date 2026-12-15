import { useEffect, useRef, useState } from 'react'
import { api, type AutoAlert, type Device, type Rules } from './api'
import { chime } from './siren'
import { Dialog, useAction } from './ui'

const REQUEST = 'Batterie faible. Merci de mettre la radio en charge.'
const duration = (minutes: number) => minutes < 60 ? `${minutes} min` : `${Math.floor(minutes / 60)} h ${String(minutes % 60).padStart(2, '0')}`

export function describe(a: Pick<AutoAlert, 'kind' | 'value' | 'zone'>) {
  switch (a.kind) {
    case 'battery': return `batterie à ${a.value} %`
    case 'offline': return `hors ligne depuis ${duration(a.value)}`
    case 'stop': return `arrêtée depuis ${duration(a.value)}`
    case 'speed': return `roule à ${a.value} km/h`
    case 'zone_in': return `entrée dans la zone interdite ${a.zone}`
    case 'zone_out': return `sortie du site ${a.zone}`
  }
}

type Props = { alerts: AutoAlert[]; devices: Device[]; refresh: () => Promise<void>; onLocate: (id: string) => void }

/** Alertes automatiques en cours : un son court à chaque nouvelle, jusqu'à ce qu'on la marque vue. */
export function AutoAlerts({ alerts, devices, refresh, onLocate }: Props) {
  const heard = useRef(new Set<number>())
  useEffect(() => {
    const fresh = alerts.filter(a => !a.seen_by && !heard.current.has(a.id))
    fresh.forEach(a => heard.current.add(a.id))
    if (fresh.length > 0) chime()
  }, [alerts])
  if (alerts.length === 0) return null
  return (
    <section className="auto-alerts" aria-label="Alertes automatiques">
      <strong>{alerts.length > 1 ? `${alerts.length} alertes` : 'Alerte'}</strong>
      <ul>{alerts.map(a => <Row key={a.id} alert={a} device={devices.find(d => d.id === a.device)} refresh={refresh} onLocate={onLocate} />)}</ul>
    </section>
  )
}

function Row({ alert: a, device, refresh, onLocate }: { alert: AutoAlert; device?: Device; refresh: () => Promise<void>; onLocate: (id: string) => void }) {
  const [sent, setSent] = useState(false)
  const { busy, error, run } = useAction()
  return (
    <li className={a.seen_by ? 'seen' : undefined}>
      <span><b>{a.label}</b> : {describe(a)}</span>
      {a.kind === 'battery' && (sent ? <span className="note">Demande envoyée</span> : (
        <button disabled={busy} onClick={() => run(async () => { await api.sendMessage({ to: a.device, text: REQUEST }); setSent(true) })}>
          Demander de recharger
        </button>
      ))}
      {a.kind !== 'battery' && a.kind !== 'offline' && device?.position && <button onClick={() => onLocate(a.device)}>Voir sur la carte</button>}
      {a.seen_by ? <span className="note">Vue par {a.seen_by}</span> : (
        <button disabled={busy} onClick={() => run(async () => { await api.seeAlert(a.id); await refresh() })}>Vu</button>
      )}
      {error && <span className="error" role="alert">{error}</span>}
    </li>
  )
}

/** Seuils des alertes automatiques. Réservé aux administrateurs. */
export function RulesDialog({ rules, refresh, onClose }: { rules: Rules; refresh: () => Promise<void>; onClose: () => void }) {
  const [form, setForm] = useState(rules)
  const [always, setAlways] = useState(rules.start === '')
  const number = (key: 'battery' | 'offline' | 'stop' | 'speed', label: string, max: number) => (
    <label>
      {label}
      <input type="number" min={0} max={max} required value={Number.isNaN(form[key]) ? '' : form[key]}
        onChange={e => setForm({ ...form, [key]: e.target.valueAsNumber })} />
    </label>
  )
  const save = async () => {
    await api.setRules(always ? { ...form, start: '', end: '' } : form)
    await refresh()
  }
  return (
    <Dialog title="Alertes automatiques" submit="Enregistrer" onSubmit={save} onClose={onClose}>
      <p className="note">0 coupe l'alerte. Une alerte disparaît d'elle-même quand la cause cesse.</p>
      {number('battery', 'Batterie faible, en pourcentage', 99)}
      {number('offline', 'Radio hors ligne depuis, en minutes', 1440)}
      {number('stop', 'Radio arrêtée depuis, en minutes', 1440)}
      {number('speed', 'Vitesse excessive, en km/h', 300)}
      <label className="check">
        <input type="checkbox" checked={always} onChange={e => {
          setAlways(e.target.checked)
          if (!e.target.checked && form.start === '') setForm({ ...form, start: '07:00', end: '19:00' })
        }} />
        Prévenir à toute heure
      </label>
      {!always && (
        <div className="hours">
          <label>Début du service<input type="time" required value={form.start} onChange={e => setForm({ ...form, start: e.target.value })} /></label>
          <label>Fin<input type="time" required value={form.end} onChange={e => setForm({ ...form, end: e.target.value })} /></label>
        </div>
      )}
      <p className="note">Une radio n'est signalée hors ligne qu'après avoir été vue en ligne depuis le dernier démarrage du serveur. L'arrêt et la vitesse demandent le suivi de position.</p>
    </Dialog>
  )
}

import { named } from './Holder'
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
type Kind = AutoAlert['kind']

/** Familles d'alertes, de la plus grave à la moins grave. */
const FAMILIES: { name: string; kinds: Kind[] }[] = [
  { name: 'Zones', kinds: ['zone_in', 'zone_out'] },
  { name: 'Hors ligne', kinds: ['offline'] },
  { name: 'Vitesse', kinds: ['speed'] },
  { name: 'Arrêts', kinds: ['stop'] },
  { name: 'Batteries', kinds: ['battery'] },
]
const ORDER: Kind[] = ['zone_in', 'zone_out', 'offline', 'speed', 'stop', 'battery'] // gravité, dans le panneau
const rank = (k: Kind) => ORDER.indexOf(k)
/** Ces alertes se regroupent sur une ligne quand plusieurs radios sont concernées (les sorties d'un même site). */
const GROUPED: Partial<Record<Kind, (n: number, a: AutoAlert) => string>> = {
  battery: n => `${n} radios à batterie faible`,
  offline: n => `${n} radios hors ligne pendant le service`,
  zone_out: (n, a) => `${n} radios sorties du site ${a.zone}`,
}
const ago = (iso: string) => {
  const s = Math.max(0, Math.round((Date.now() - Date.parse(iso)) / 1000))
  return s < 60 ? `${s} s` : s < 3600 ? `${Math.floor(s / 60)} min` : `${Math.floor(s / 3600)} h`
}

/**
 * Alertes automatiques en cours : un son court à chaque nouvelle, une ligne de résumé,
 * et le détail trié par gravité dans un panneau qu'on ouvre à la demande.
 */
export function AutoAlerts({ alerts, devices, refresh, onLocate }: Props) {
  const heard = useRef(new Set<number>())
  const [open, setOpen] = useState(false)
  const [only, setOnly] = useState<string | null>(null) // famille filtrée dans le panneau
  const { busy, error, run } = useAction()
  useEffect(() => {
    const fresh = alerts.filter(a => !a.seen_by && !heard.current.has(a.id))
    fresh.forEach(a => heard.current.add(a.id))
    if (fresh.length > 0) chime()
  }, [alerts])
  if (alerts.length === 0) return null

  const unseen = alerts.filter(a => !a.seen_by)
  const latest = [...alerts].sort((a, b) => Date.parse(b.since) - Date.parse(a.since))[0]!
  const counts = FAMILIES.map(f => ({ ...f, n: alerts.filter(a => f.kinds.includes(a.kind)).length })).filter(f => f.n > 0)
  const shown = alerts
    .filter(a => !only || FAMILIES.find(f => f.name === only)!.kinds.includes(a.kind))
    .sort((a, b) => Number(!!a.seen_by) - Number(!!b.seen_by) || rank(a.kind) - rank(b.kind) || Date.parse(b.since) - Date.parse(a.since))
  // Une ligne par alerte, sauf batteries et hors ligne : une ligne pour toutes les radios du même cas
  const lines: AutoAlert[][] = []
  for (const a of shown) {
    const same = GROUPED[a.kind] && lines.find(l => l[0]!.kind === a.kind && l[0]!.zone === a.zone && !!l[0]!.seen_by === !!a.seen_by)
    if (same) same.push(a)
    else lines.push([a])
  }
  const pick = (name: string | null) => { setOnly(name); setOpen(true) }

  return (
    <section className={unseen.length > 0 ? 'auto-alerts' : 'auto-alerts calm'} aria-label="Alertes automatiques">
      <div className="alert-bar">
        <strong>{alerts.length > 1 ? `${alerts.length} alertes en cours` : '1 alerte en cours'}{unseen.length > 0 && unseen.length < alerts.length && <small>, {unseen.length} non {unseen.length > 1 ? 'vues' : 'vue'}</small>}</strong>
        <span className="alert-counts">
          {counts.map(f => <button key={f.name} className="chip" aria-pressed={open && only === f.name} onClick={() => pick(only === f.name && open ? null : f.name)}>{f.name} <b>{f.n}</b></button>)}
        </span>
        <span className="alert-latest">Dernière : <b>{holderName(latest, devices)}</b>, {describe(latest)}, il y a {ago(latest.since)}</span>
        <button className={open ? undefined : 'primary'} aria-expanded={open} onClick={() => { setOpen(!open); setOnly(null) }}>{open ? 'Masquer' : 'Voir les alertes'}</button>
      </div>
      {open && (
        <div className="alert-panel">
          <div className="alert-tools">
            <button className="chip" aria-pressed={!only} onClick={() => setOnly(null)}>Toutes <b>{alerts.length}</b></button>
            {counts.map(f => <button key={f.name} className="chip" aria-pressed={only === f.name} onClick={() => setOnly(f.name)}>{f.name} <b>{f.n}</b></button>)}
            <span className="grow" />
            {unseen.length > 0 && <button disabled={busy} onClick={() => run(async () => { for (const a of unseen) await api.seeAlert(a.id); await refresh() })}>Tout marquer vu</button>}
            {error && <span className="error" role="alert">{error}</span>}
          </div>
          <ul>{lines.map(l => <Line key={l[0]!.id} alerts={l} devices={devices} refresh={refresh} onLocate={onLocate} />)}</ul>
        </div>
      )}
    </section>
  )
}

/** L'affectation du moment : ces alertes sont en cours. */
const holderName = (a: AutoAlert, devices: Device[]) => named(a.label, devices.find(d => d.id === a.device)?.holder)

const TAGS: Record<Kind, string> = { zone_in: 'Zone', zone_out: 'Zone', offline: 'Hors ligne', speed: 'Vitesse', stop: 'Arrêt', battery: 'Batterie' }

/** Une alerte, ou plusieurs radios dans le même cas (batterie faible, hors ligne). */
function Line({ alerts, devices, refresh, onLocate }: { alerts: AutoAlert[]; devices: Device[]; refresh: () => Promise<void>; onLocate: (id: string) => void }) {
  const [sent, setSent] = useState(false)
  const { busy, error, run } = useAction()
  const a = alerts[0]!
  const many = alerts.length > 1
  const seen = alerts.every(x => x.seen_by)
  const position = !many && a.kind !== 'battery' && a.kind !== 'offline' && devices.find(d => d.id === a.device)?.position
  return (
    <li className={seen ? `seen ${a.kind}` : a.kind}>
      <span className="tag">{TAGS[a.kind]}</span>
      <span className="what">
        {many ? <><b>{GROUPED[a.kind]!(alerts.length, a)}</b> : {alerts.map(x => a.kind === 'battery' ? `${holderName(x, devices)} : ${x.value} %` : holderName(x, devices)).join(', ')}</> : <><b>{holderName(a, devices)}</b> : {describe(a)}</>}
      </span>
      <span className="when">il y a {ago(alerts.reduce((m, x) => x.since > m ? x.since : m, a.since))}</span>
      <span className="do">
        {a.kind === 'battery' && (sent ? <span className="note">Demande envoyée</span> : (
          <button disabled={busy} onClick={() => run(async () => { for (const x of alerts) await api.sendMessage({ to: x.device, text: REQUEST }); setSent(true) })}>
            {many ? 'Demander de recharger à toutes' : 'Demander de recharger'}
          </button>
        ))}
        {position && <button onClick={() => onLocate(a.device)}>Carte</button>}
        {seen ? <span className="note">Vue par {[...new Set(alerts.map(x => x.seen_by))].join(', ')}</span> : (
          <button disabled={busy} onClick={() => run(async () => { for (const x of alerts) if (!x.seen_by) await api.seeAlert(x.id); await refresh() })}>Vu</button>
        )}
      </span>
      {error && <span className="error" role="alert">{error}</span>}
    </li>
  )
}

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
    await api.setRules(always ? { ...form, start: '', end: '', locate_on_duty: false } : form)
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
      {!always && (
        <label className="check">
          <input type="checkbox" checked={!!form.locate_on_duty} onChange={e => setForm({ ...form, locate_on_duty: e.target.checked })} />
          Ne localiser les radios que pendant les heures de service
        </label>
      )}
      <p className="note">Une radio n'est signalée hors ligne qu'après avoir été vue en ligne depuis le dernier démarrage du serveur. L'arrêt et la vitesse demandent le suivi de position. En dehors des heures de service, ou quand l'agent se met hors service sur sa radio, seul un SOS est localisé.</p>
    </Dialog>
  )
}

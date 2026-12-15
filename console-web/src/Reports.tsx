import { useState } from 'react'
import { api, type Brand, type Group, type ActivityReport } from './api'
import { describe } from './AutoAlerts'
import { logoUrl } from './brand'
import { useAction } from './ui'

const day = (d: Date) => d.toISOString().slice(0, 10)
const daysAgo = (n: number) => day(new Date(Date.now() - n * 86_400_000))
const when = (at: string) => new Date(at).toLocaleString('fr-FR', { dateStyle: 'short', timeStyle: 'short' })
const longDay = (d: string) => new Date(d + 'T12:00:00Z').toLocaleDateString('fr-FR', { day: 'numeric', month: 'long', year: 'numeric' })
const number = (n: number, digits = 0) => n.toLocaleString('fr-FR', { maximumFractionDigits: digits })

/** Durée en mots : 1 h 05, 12 min, 40 s. */
function duration(ms: number) {
  const s = Math.round(ms / 1000)
  if (s < 60) return `${s} s`
  const m = Math.round(s / 60)
  return m < 60 ? `${m} min` : `${Math.floor(m / 60)} h ${String(m % 60).padStart(2, '0')}`
}
const delay = (from: string, to?: string) => (to ? duration(Date.parse(to) - Date.parse(from)) : '')

/** Fichier CSV pour Excel en français : point-virgule, et marque UTF-8 pour les accents. */
function downloadCsv(name: string, rows: (string | number)[][]) {
  const cell = (v: string | number) => {
    const text = typeof v === 'number' ? number(v, 2) : v
    return /[";\n]/.test(text) ? `"${text.replace(/"/g, '""')}"` : text
  }
  const url = URL.createObjectURL(new Blob(['﻿' + rows.map(r => r.map(cell).join(';')).join('\r\n')], { type: 'text/csv' }))
  const link = document.createElement('a')
  link.href = url
  link.download = name
  link.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

type Props = { brand: Brand; group?: Group }

/** Rapport d'activité d'une période, aux couleurs du client, à imprimer en PDF ou à exporter en CSV. */
export function Reports({ brand, group }: Props) {
  const [from, setFrom] = useState(() => daysAgo(6))
  const [to, setTo] = useState(() => day(new Date()))
  const [report, setReport] = useState<(ActivityReport & { group?: Group }) | null>(null)
  const { busy, error, run } = useAction()

  const load = () => run(async () => setReport({ ...(await api.report(from, to, group?.id ?? 0)), group }))
  const preset = (days: number) => { setFrom(daysAgo(days - 1)); setTo(day(new Date())) }
  const lastMonth = () => {
    const now = new Date()
    setFrom(day(new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() - 1, 1))))
    setTo(day(new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), 0))))
  }

  const total = report?.devices.reduce((t, d) => ({
    talks: t.talks + d.talks, talk_ms: t.talk_ms + d.talk_ms, calls: t.calls + d.calls, meters: t.meters + d.meters,
  }), { talks: 0, talk_ms: 0, calls: 0, meters: 0 })
  const acked = report?.alarms.filter(a => a.acked_at) ?? []
  const meanAck = acked.length ? acked.reduce((t, a) => t + Date.parse(a.acked_at!) - Date.parse(a.raised_at), 0) / acked.length : 0
  const slug = report ? `${report.from}-${report.to}` : ''

  return (
    <section className="reports">
      <form className="replay-form no-print" onSubmit={e => { e.preventDefault(); load() }}>
        <label>Du<input type="date" value={from} max={to} required onChange={e => setFrom(e.target.value)} /></label>
        <label>Au<input type="date" value={to} min={from} required onChange={e => setTo(e.target.value)} /></label>
        <button type="button" onClick={() => preset(7)}>7 jours</button>
        <button type="button" onClick={() => preset(30)}>30 jours</button>
        <button type="button" onClick={lastMonth}>Mois dernier</button>
        <button className="primary" disabled={busy}>Afficher le rapport</button>
      </form>
      <p className="note no-print">Pour {group ? `le groupe ${group.name}` : 'toutes les radios'} ; choisissez un groupe à gauche pour le limiter. 92 jours au plus. Les jours vont de minuit à minuit, en temps universel.</p>
      {error && <p className="error no-print" role="alert">{error}</p>}
      {report && total && (
        <>
          <div className="replay-controls no-print">
            <button className="primary" onClick={() => window.print()}>Enregistrer en PDF</button>
            <button onClick={() => downloadCsv(`activite-${slug}.csv`, [
              ['Radio', 'Numéro de série', 'Prises de parole', 'Temps de parole (min)', 'Appels privés', 'SOS', 'Alertes', 'Distance (km)'],
              ...report.devices.map(d => [d.label, d.id, d.talks, d.talk_ms / 60_000, d.calls, d.sos, d.alerts, d.meters / 1000]),
            ])}>CSV des radios</button>
            <button onClick={() => downloadCsv(`sos-${slug}.csv`, [
              ['Déclenché le', 'Radio', 'Cause', 'Pris en charge par', 'Pris en charge le', 'Délai (min)'],
              ...report.alarms.map(a => [when(a.raised_at), a.label, a.reason === 'lone_worker' ? 'Travailleur isolé sans réponse' : 'SOS', a.acked_by ?? '', a.acked_at ? when(a.acked_at) : 'En cours',
                a.acked_at ? (Date.parse(a.acked_at) - Date.parse(a.raised_at)) / 60_000 : '']),
            ])}>CSV des SOS</button>
            <button onClick={() => downloadCsv(`alertes-${slug}.csv`, [
              ['Début', 'Fin', 'Radio', 'Alerte', 'Vue par', 'Délai avant d\'être vue (min)'],
              ...report.alerts.map(a => [when(a.since), a.ended ? when(a.ended) : 'En cours', a.label, describe(a), a.seen_by ?? '',
                a.seen_at ? (Date.parse(a.seen_at) - Date.parse(a.since)) / 60_000 : '']),
            ])}>CSV des alertes</button>
            <span className="note">Dans la fenêtre d'impression, choisissez « Enregistrer au format PDF ».</span>
          </div>

          <article className="report-sheet">
            <header>
              {logoUrl(brand) && <img src={logoUrl(brand)} alt="" />}
              <div>
                <h2>Rapport d'activité{report.group ? ` : ${report.group.name}` : ''}</h2>
                <p>{brand.name || 'PoC Pro'}, du {longDay(report.from)} au {longDay(report.to)}</p>
              </div>
            </header>
            <dl className="tiles">
              <div><dt>Prises de parole</dt><dd>{number(total.talks)}</dd></div>
              <div><dt>Temps de parole</dt><dd>{duration(total.talk_ms)}</dd></div>
              <div><dt>Appels privés</dt><dd>{number(total.calls)}</dd></div>
              <div><dt>SOS</dt><dd>{report.alarms.length}</dd></div>
              <div><dt>Prise en charge moyenne</dt><dd>{acked.length ? duration(meanAck) : 'Aucun SOS'}</dd></div>
              <div><dt>Alertes automatiques</dt><dd>{report.alerts.length}</dd></div>
              <div><dt>Distance parcourue</dt><dd>{number(total.meters / 1000, 1)} km</dd></div>
            </dl>

            <h3>Activité par radio</h3>
            <table>
              <thead><tr><th>Radio</th><th>Prises de parole</th><th>Temps de parole</th><th>Appels privés</th><th>SOS</th><th>Alertes</th><th>Distance</th></tr></thead>
              <tbody>
                {report.devices.map(d => (
                  <tr key={d.id}><td>{d.label}</td><td>{d.talks}</td><td>{duration(d.talk_ms)}</td><td>{d.calls}</td><td>{d.sos}</td><td>{d.alerts}</td><td>{number(d.meters / 1000, 1)} km</td></tr>
                ))}
              </tbody>
            </table>

            <h3>SOS</h3>
            {report.alarms.length === 0 ? <p className="note">Aucun SOS sur la période.</p> : (
              <table>
                <thead><tr><th>Déclenché le</th><th>Radio</th><th>Cause</th><th>Pris en charge par</th><th>Délai</th></tr></thead>
                <tbody>
                  {report.alarms.map(a => (
                    <tr key={a.id}><td>{when(a.raised_at)}</td><td>{a.label}</td><td>{a.reason === 'lone_worker' ? 'Travailleur isolé sans réponse' : 'SOS'}</td>
                      <td>{a.acked_by ?? 'En cours'}</td><td>{delay(a.raised_at, a.acked_at)}</td></tr>
                  ))}
                </tbody>
              </table>
            )}

            <h3>Alertes automatiques</h3>
            {report.alerts.length === 0 ? <p className="note">Aucune alerte sur la période.</p> : (
              <table>
                <thead><tr><th>Début</th><th>Radio</th><th>Alerte</th><th>Durée</th><th>Vue par</th></tr></thead>
                <tbody>
                  {report.alerts.map(a => (
                    <tr key={`${a.id}-${a.since}`}><td>{when(a.since)}</td><td>{a.label}</td><td>{describe(a)}</td>
                      <td>{a.ended ? delay(a.since, a.ended) : 'En cours'}</td><td>{a.seen_by ? `${a.seen_by}, après ${delay(a.since, a.seen_at)}` : ''}</td></tr>
                  ))}
                </tbody>
              </table>
            )}
            <footer>Rapport établi le {new Date().toLocaleString('fr-FR', { dateStyle: 'long', timeStyle: 'short' })}.</footer>
          </article>
        </>
      )}
    </section>
  )
}

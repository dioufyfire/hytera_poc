import { useEffect, useState } from 'react'
import { api, PRIVATE_CALL, type Count, type Device, type Group, type Report } from './api'
import { useAction } from './ui'

const REFRESH_MS = 60_000
const PERIODS = [1, 7, 30, 90]
const CONSOLE = 'console' // voir stats.go

const number = (n: number, digits = 0) => n.toLocaleString('fr', { maximumFractionDigits: digits })
const megabytes = (n: number) => (n > 0 && n < 50_000 ? 'moins de 0,1 Mo' : n < 1e9 ? `${number(n / 1e6, 1)} Mo` : `${number(n / 1e9, 2)} Go`)
const duration = (ms: number) => {
  const s = Math.round(ms / 1000)
  if (s < 60) return `${s} s`
  if (s < 3600) return `${Math.floor(s / 60)} min ${s % 60} s`
  return `${number(Math.floor(s / 3600))} h ${Math.floor((s % 3600) / 60)} min`
}
const data = (c: Count) => c.up + c.down

/** Ce que le graphique peut montrer. */
const METRICS = {
  data: { name: 'Données', value: data, show: megabytes },
  talks: { name: 'Communications', value: (c: Count) => c.talks, show: (n: number) => number(n) },
  ms: { name: 'Temps de parole', value: (c: Count) => c.ms, show: duration },
}
type Metric = keyof typeof METRICS

const EMPTY: Count = { talks: 0, ms: 0, calls: 0, up: 0, down: 0 }
const sum = (list: Count[]) => list.reduce((a, b) => ({
  talks: a.talks + b.talks, ms: a.ms + b.ms, calls: a.calls + b.calls, up: a.up + b.up, down: a.down + b.down,
}), EMPTY)

type Props = { groups: Group[]; devices: Device[]; /** Groupe affiché, sinon tous. */ group?: Group }

/** Données et communications, par jour, par radio et par groupe. Réservé aux administrateurs. */
export function Dashboard({ groups, devices, group }: Props) {
  const [days, setDays] = useState(7)
  const [metric, setMetric] = useState<Metric>('data')
  const [report, setReport] = useState<Report | null>(null)
  const { error, run } = useAction()

  useEffect(() => {
    let current = true
    setReport(null)
    const load = () => run(async () => {
      const fresh = await api.stats(days, group?.id)
      if (current) setReport(fresh)
    })
    load()
    const timer = setInterval(load, REFRESH_MS)
    return () => { current = false; clearInterval(timer) }
  }, [days, group?.id])

  const total = sum(report?.days ?? [])
  // Moyenne depuis le premier jour compté : diviser par toute la période la sous-estimerait au début.
  const first = report?.days.findIndex(d => data(d) > 0 || d.talks > 0) ?? 0
  const counted = days - Math.max(0, first)
  const by = (field: 'device' | 'group', name: (id: string) => string) =>
    [...new Set(report?.rows.map(r => String(r[field])))].map(id => ({
      id, name: name(id), count: sum(report!.rows.filter(r => String(r[field]) === id)),
    })).sort((a, b) => data(b.count) - data(a.count) || b.count.talks - a.count.talks)
  const radioName = (id: string) => (id === CONSOLE ? 'Console' : devices.find(d => d.id === id)?.label ?? `${id} (supprimée)`)
  const groupName = (id: string) => (id === '0' ? 'Liaison, positions et messages' : Number(id) >= PRIVATE_CALL ? 'Appels privés'
    : groups.find(g => String(g.id) === id)?.name ?? `Groupe ${id} (supprimé)`)

  return (
    <section className="dashboard">
      <div className="filters">
        <label>
          Période
          <select value={days} onChange={e => setDays(Number(e.target.value))}>
            {PERIODS.map(n => <option key={n} value={n}>{n === 1 ? "Aujourd'hui" : `${n} derniers jours`}</option>)}
          </select>
        </label>
        <label>
          Graphique
          <select value={metric} onChange={e => setMetric(e.target.value as Metric)}>
            {Object.entries(METRICS).map(([id, m]) => <option key={id} value={id}>{m.name}</option>)}
          </select>
        </label>
      </div>
      {error && <p className="error" role="alert">{error}</p>}
      {!report ? !error && <p className="empty">Chargement</p> : (
        <>
          <dl className="tiles">
            <Tile name="Données des radios" value={megabytes(data(total))} />
            <Tile name="Communications" value={number(total.talks)} />
            <Tile name="Temps de parole" value={duration(total.ms)} />
            {!group && <Tile name="Appels privés" value={number(total.calls)} />}
          </dl>
          {days > 1 && <Chart report={report} metric={metric} />}
          <h2>Par radio</h2>
          <CountTable head="Radio" days={days} counted={counted} rows={by('device', radioName)} />
          {!group && (
            <>
              <h2>Par groupe</h2>
              <CountTable head="Groupe" days={days} counted={counted} rows={by('group', groupName)} />
            </>
          )}
          <p className="note">
            Les données sont estimées par le serveur depuis la mise en place de ce tableau : votre opérateur mobile peut compter un peu autrement.
            {group ? ' Avec un groupe choisi, seule sa voix est comptée, sans la liaison de chaque radio avec le serveur.'
              : ' « Liaison » est ce qu\'une radio consomme même sans parler.'} Les jours commencent à minuit GMT.
          </p>
        </>
      )}
    </section>
  )
}

const Tile = ({ name, value }: { name: string; value: string }) => <div><dt>{name}</dt><dd>{value}</dd></div>

const dayName = (day: string, weekday?: 'long') =>
  new Date(`${day}T00:00Z`).toLocaleDateString('fr', { weekday, day: 'numeric', month: weekday ?? 'numeric', timeZone: 'UTC' })

/** Une barre par jour. Les mêmes valeurs se lisent au survol ou au clavier. */
function Chart({ report, metric }: { report: Report; metric: Metric }) {
  const [shown, setShown] = useState<number | null>(null)
  const m = METRICS[metric]
  const values = report.days.map(m.value)
  const top = Math.max(...values)
  const every = Math.ceil(values.length / 10) // dates lisibles sous l'axe
  const day = shown === null ? null : report.days[shown]
  return (
    <figure className="chart">
      <figcaption>
        <b>{m.name} par jour</b>
        <span role="status">{day ? <><b>{m.show(m.value(day))}</b> {dayName(day.day, 'long')}</> : `Maximum : ${m.show(top)}`}</span>
      </figcaption>
      <div className="bars" onPointerLeave={() => setShown(null)}>
        {report.days.map((d, i) => (
          <div key={d.day} className="day" tabIndex={0} role="img" aria-label={`${dayName(d.day, 'long')} : ${m.show(values[i]!)}`}
            onPointerEnter={() => setShown(i)} onFocus={() => setShown(i)} onBlur={() => setShown(null)}>
            <span className="slot"><i style={{ height: top > 0 ? `${(values[i]! / top) * 100}%` : 0 }} /></span>
            <small>{(values.length - 1 - i) % every === 0 ? dayName(d.day) : ' '}</small>
          </div>
        ))}
      </div>
    </figure>
  )
}

type Row = { id: string; name: string; count: Count }

function CountTable({ head, days, counted, rows }: { head: string; days: number; counted: number; rows: Row[] }) {
  if (rows.length === 0) return <p className="empty">Rien à cette période.</p>
  return (
    <div className="scroll">
      <table className="counts">
        <thead>
          <tr><th>{head}</th><th>Données</th>{days > 1 && <th>Par jour en moyenne</th>}<th>Communications</th><th>Temps de parole</th><th>Appels privés passés</th></tr>
        </thead>
        <tbody>
          {rows.map(({ id, name, count }) => (
            <tr key={id}>
              <td><b>{name}</b></td>
              <td>{id === CONSOLE ? 'Non comptées' : megabytes(data(count))}</td>
              {days > 1 && <td>{id === CONSOLE ? '' : megabytes(data(count) / counted)}</td>}
              <td>{number(count.talks)}</td>
              <td>{duration(count.ms)}</td>
              <td>{number(count.calls)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

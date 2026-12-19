import { useEffect, useState } from 'react'
import { api, type AuditEntry, type User } from './api'
import { lastDays, PeriodPicker } from './Period'
import { downloadCsv } from './Reports'
import { useAction } from './ui'

const when = (at: string) => new Date(at).toLocaleString('fr-FR', { dateStyle: 'short', timeStyle: 'medium' })

/**
 * Journal des accès : qui s'est connecté, a écouté, consulté un trajet, sorti un rapport ou changé un réglage.
 * Gardé un an par le serveur. Réservé aux administrateurs ; chaque consultation y est elle-même notée.
 */
export function Access() {
  const [period, setPeriod] = useState(() => lastDays(7))
  const [user, setUser] = useState('')
  const [search, setSearch] = useState('')
  const [users, setUsers] = useState<User[]>([])
  const [found, setFound] = useState<{ entries: AuditEntry[]; more: boolean } | null>(null)
  const { busy, error, run } = useAction()

  useEffect(() => { api.users().then(setUsers, () => {}) }, [])

  const show = () => run(async () => {
    const from = new Date(period.from + 'T00:00:00Z')
    const to = new Date(Date.parse(period.to + 'T00:00:00Z') + 86_400_000)
    setFound(await api.audit(from, to, user, search.trim()))
  })
  useEffect(() => { show() }, [period, user]) // la recherche de texte attend le bouton

  const download = () => found && downloadCsv(`pocpro-acces-${period.from}-${period.to}.csv`, [
    ['Date (UTC)', 'Compte', 'Action', 'Cible', 'Adresse'],
    ...found.entries.map(e => [e.at, e.user, e.action, e.target ?? '', e.addr ?? '']),
  ])

  return (
    <section>
      <form className="filters" onSubmit={e => { e.preventDefault(); show() }}>
        <PeriodPicker value={period} onChange={setPeriod} />
        <label>
          Compte
          <select value={user} onChange={e => setUser(e.target.value)}>
            <option value="">Tous</option>
            {users.map(u => <option key={u.user} value={u.user}>{u.user}</option>)}
          </select>
        </label>
        <label>
          Contient
          <input type="search" placeholder="écoute, trajet, radio…" value={search} onChange={e => setSearch(e.target.value)} />
        </label>
        <button type="submit" disabled={busy}>Chercher</button>
        <button type="button" onClick={download} disabled={!found || found.entries.length === 0}>Télécharger (CSV)</button>
      </form>
      <p className="note">
        Connexions, écoutes, appels et annonces de la console, trajets consultés, rapports et changements de réglages,
        gardés un an.
        {found?.more && ' Seules les 500 lignes les plus récentes sont affichées : réduisez la période.'}
      </p>
      {error && <p className="error" role="alert">{error}</p>}
      {!found ? !error && <p className="empty">Chargement</p> : found.entries.length === 0 ? <p className="empty">Aucune ligne ne correspond.</p> : (
        <div className="scroll">
          <table className="logs">
            <thead><tr><th>Date</th><th>Compte</th><th>Action</th><th>Cible</th><th>Adresse</th></tr></thead>
            <tbody>
              {found.entries.map((e, i) => (
                <tr key={i}>
                  <td>{when(e.at)}</td>
                  <td>{e.user}</td>
                  <td className={e.action.includes('refusé') || e.action.includes('bloquée') ? 'warning' : undefined}>{e.action}</td>
                  <td>{e.target}</td>
                  <td>{e.addr}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}

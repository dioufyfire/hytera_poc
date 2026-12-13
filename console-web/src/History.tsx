import { useEffect, useState } from 'react'
import { api, type Device, type Entry, type Group, type Party, type Recording } from './api'
import { useAction } from './ui'

const PAGE = 50 // éléments par réponse du serveur
const when = (id: number) => new Date(id).toLocaleString('fr', { dateStyle: 'short', timeStyle: 'medium' })
const seconds = (ms: number) => (ms < 60_000 ? `${Math.max(1, Math.round(ms / 1000))} s` : `${Math.floor(ms / 60_000)} min ${Math.round((ms % 60_000) / 1000)} s`)
const who = (p: Party) => (p.user ? `${p.label} (${p.user})` : p.label)

type Props = {
  groups: Group[]
  devices: Device[]
  /** Groupe affiché, sinon tous, avec les appels privés. */
  group?: Group
  recording: Recording
  /** Change à chaque nouvel élément. */
  revision: number
  onSettings: () => void
}

/** Historique des prises de parole et des appels privés, avec réécoute. */
export function History({ groups, devices, group, recording, revision, onSettings }: Props) {
  const [device, setDevice] = useState('')
  const [day, setDay] = useState('')
  const [entries, setEntries] = useState<Entry[] | null>(null)
  const [more, setMore] = useState(false) // il reste des éléments plus anciens
  const [playing, setPlaying] = useState(0)
  const { busy, error, run } = useAction()

  const end = day ? new Date(`${day}T00:00`) : null
  end?.setDate(end.getDate() + 1)
  const before = end?.getTime()

  useEffect(() => { setEntries(null); setPlaying(0) }, [group?.id, device, before])
  useEffect(() => {
    let current = true
    run(async () => {
      const fresh = await api.history({ group: group?.id, device, before })
      if (!current) return
      // Les nouveaux s'ajoutent devant, sans perdre les anciens déjà chargés.
      setEntries(old => {
        if (!old) setMore(fresh.length === PAGE)
        const last = fresh.at(-1)?.id ?? 0
        return [...fresh, ...(old ?? []).filter(e => e.id < last)]
      })
    })
    return () => { current = false }
  }, [group?.id, device, before, revision])

  const loadMore = () => run(async () => {
    const older = await api.history({ group: group?.id, device, before: entries?.at(-1)?.id ?? before })
    setMore(older.length === PAGE)
    setEntries(old => [...(old ?? []), ...older])
  })

  return (
    <section className="history">
      <div className="filters">
        <label>
          Radio
          <select value={device} onChange={e => setDevice(e.target.value)}>
            <option value="">Toutes</option>
            {devices.map(d => <option key={d.id} value={d.id}>{d.label}</option>)}
          </select>
        </label>
        <label>
          Jusqu'au
          <input type="date" value={day} onChange={e => setDay(e.target.value)} />
        </label>
        <button onClick={onSettings}>Enregistrement</button>
      </div>
      <p className="note">{rules(recording)}</p>
      {error && <p className="error" role="alert">{error}</p>}
      {!entries ? !error && <p className="empty">Chargement</p> : entries.length === 0 ? <p className="empty">Rien à cette période.</p> : (
        <div className="scroll">
          <table>
            <thead><tr><th>Date</th><th>Qui</th><th>Où</th><th>Durée</th><th /></tr></thead>
            <tbody>
              {entries.map(e => (
                <tr key={e.id}>
                  <td>{when(e.id)}</td>
                  <td><b>{who(e.from)}</b></td>
                  <td>{place(e, groups)}</td>
                  <td>{seconds(e.ms)}</td>
                  <td className="actions">
                    {e.audio && (playing === e.id
                      ? <audio controls autoPlay src={api.recording(e.id)} />
                      : <button onClick={() => setPlaying(e.id)} aria-label={`Écouter ${e.from.label}, ${when(e.id)}`}>Écouter</button>)}
                    {e.audio && <a href={api.recording(e.id)} download={`pocpro-${e.id}.ogg`}>Télécharger</a>}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {entries && more && <button disabled={busy} onClick={loadMore}>Voir plus ancien</button>}
    </section>
  )
}

function place(e: Entry, groups: Group[]) {
  if (e.call) return `Appel privé à ${who(e.to!)}${e.answered ? '' : ', sans réponse'}`
  if (e.to) return `En privé avec ${who(e.to)}`
  return groups.find(g => g.id === e.group)?.name ?? 'Groupe supprimé'
}

function rules(r: Recording) {
  const what = r.groups && r.private ? 'La voix des groupes et des appels privés est enregistrée.'
    : r.groups ? 'La voix des groupes est enregistrée, pas celle des appels privés.'
    : r.private ? 'La voix des appels privés est enregistrée, pas celle des groupes.'
    : "La voix n'est pas enregistrée."
  return `${what} Tout est effacé après ${r.days} ${r.days > 1 ? 'jours' : 'jour'}.`
}

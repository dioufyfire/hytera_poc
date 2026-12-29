import { useEffect, useState } from 'react'
import { AlarmHistory } from './AlarmHistory'
import { api, type Alarm, type Device, type Entry, type Group, type HistoryFilter, type Party, type Recording } from './api'
import { Named, named, nameOf } from './Holder'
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
  /** Change à chaque nouvelle prise de parole et à chaque appel. */
  revision: number
  /** Alarmes en cours : leur historique est relu quand elles changent. */
  alarms: Alarm[]
  /** Absent : pas le droit de régler l'enregistrement. */
  onSettings?: () => void
}

/** Historique des voix ou des alarmes, au choix, avec les mêmes filtres. */
export function History({ groups, devices, group, recording, revision, alarms, onSettings }: Props) {
  const [kind, setKind] = useState<'voice' | 'alarms'>('voice')
  const [device, setDevice] = useState('')
  const [day, setDay] = useState('')
  const end = day ? new Date(`${day}T00:00`) : null
  end?.setDate(end.getDate() + 1)
  const before = end?.getTime()
  const filter = { group: group?.id, device, before }

  return (
    <section className="history">
      <div className="filters">
        <span className="views" role="group" aria-label="Historique à afficher">
          <button aria-pressed={kind === 'voice'} onClick={() => setKind('voice')}>Voix</button>
          <button aria-pressed={kind === 'alarms'} onClick={() => setKind('alarms')}>Alarmes</button>
        </span>
        <label>
          Radio
          <select value={device} onChange={e => setDevice(e.target.value)}>
            <option value="">Toutes</option>
            {devices.map(d => <option key={d.id} value={d.id}>{nameOf(d)}</option>)}
          </select>
        </label>
        <label>
          Jusqu'au
          <input type="date" value={day} onChange={e => setDay(e.target.value)} />
        </label>
        {kind === 'voice' && onSettings && <button onClick={onSettings}>Enregistrement</button>}
      </div>
      {kind === 'alarms' ? (
        <AlarmHistory filter={filter} groups={groups} revision={alarms.map(a => a.id).join()} />
      ) : (
        <>
          <p className="note">{rules(recording)}</p>
          <VoiceHistory filter={filter} groups={groups} revision={revision} />
        </>
      )}
    </section>
  )
}

type VoiceProps = { filter: HistoryFilter; groups: Group[]; revision: number }

/** Prises de parole et appels privés, avec réécoute. */
function VoiceHistory({ filter, groups, revision }: VoiceProps) {
  const { group, device, before } = filter
  const [entries, setEntries] = useState<Entry[] | null>(null)
  const [more, setMore] = useState(false) // il reste des éléments plus anciens
  const [playing, setPlaying] = useState(0)
  const { busy, error, run } = useAction()

  useEffect(() => { setEntries(null); setPlaying(0) }, [group, device, before])
  useEffect(() => {
    let current = true
    run(async () => {
      const fresh = await api.history(filter)
      if (!current) return
      // Les nouveaux s'ajoutent devant, sans perdre les anciens déjà chargés.
      setEntries(old => {
        if (!old) setMore(fresh.length === PAGE)
        const last = fresh.at(-1)?.id ?? 0
        return [...fresh, ...(old ?? []).filter(e => e.id < last)]
      })
    })
    return () => { current = false }
  }, [group, device, before, revision])

  const loadMore = () => run(async () => {
    const older = await api.history({ ...filter, before: entries?.at(-1)?.id ?? before })
    setMore(older.length === PAGE)
    setEntries(old => [...(old ?? []), ...older])
  })

  return (
    <>
      {error && <p className="error" role="alert">{error}</p>}
      {!entries ? !error && <p className="empty">Chargement</p> : entries.length === 0 ? <p className="empty">Rien à cette période.</p> : (
        <div className="scroll">
          <table>
            <thead><tr><th>Date</th><th>Qui</th><th>Où</th><th>Durée</th><th /></tr></thead>
            <tbody>
              {entries.map(e => (
                <tr key={e.id}>
                  <td>{when(e.id)}</td>
                  <td><Named label={who(e.from)} holder={e.from_holder} /></td>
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
    </>
  )
}

function place(e: Entry, groups: Group[]) {
  if (e.call) return `Appel privé à ${named(who(e.to!), e.to_holder)}${e.answered ? '' : ', sans réponse'}`
  if (e.to) return `En privé avec ${named(who(e.to), e.to_holder)}`
  return groups.find(g => g.id === e.group)?.name ?? 'Groupe supprimé'
}

function rules(r: Recording) {
  const what = r.groups && r.private ? 'La voix des groupes et des appels privés est enregistrée.'
    : r.groups ? 'La voix des groupes est enregistrée, pas celle des appels privés.'
    : r.private ? 'La voix des appels privés est enregistrée, pas celle des groupes.'
    : "La voix n'est pas enregistrée."
  return `${what} Tout est effacé après ${r.days} ${r.days > 1 ? 'jours' : 'jour'}.`
}

import { useEffect, useState } from 'react'
import { api, type Alarm, type Group, type HistoryFilter } from './api'
import { Named } from './Holder'
import { useAction } from './ui'

const when = (date: string) => new Date(date).toLocaleString('fr', { dateStyle: 'short', timeStyle: 'medium' })

type Props = {
  filter: HistoryFilter
  groups: Group[]
  /** Change quand une alarme commence ou se termine. */
  revision: string
}

/** Alarmes SOS passées et en cours. */
export function AlarmHistory({ filter, groups, revision }: Props) {
  const [alarms, setAlarms] = useState<Alarm[] | null>(null)
  const { error, run } = useAction()
  useEffect(() => {
    let current = true
    run(async () => {
      const all = await api.alarms()
      if (current) setAlarms(all)
    })
    return () => { current = false }
  }, [revision])

  if (error) return <p className="error" role="alert">{error}</p>
  if (!alarms) return <p className="empty">Chargement</p>
  const shown = alarms.filter(a =>
    (!filter.group || a.group === filter.group) && (!filter.device || a.device === filter.device) &&
    (!filter.before || Date.parse(a.raised_at) < filter.before))
  if (shown.length === 0) return <p className="empty">Aucune alarme à cette période.</p>
  return (
    <div className="scroll">
      <table>
        <thead><tr><th>Date</th><th>Radio</th><th>Groupe</th><th>Prise en charge</th></tr></thead>
        <tbody>
          {shown.map(a => (
            <tr key={a.id}>
              <td>{when(a.raised_at)}</td>
              <td><Named label={a.label} holder={a.holder} /></td>
              <td>{a.group === 0 ? 'Aucun' : groups.find(g => g.id === a.group)?.name ?? 'Groupe supprimé'}</td>
              <td>{a.acked_at ? `${a.acked_by}, le ${when(a.acked_at)}` : <span className="warning">En cours</span>}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

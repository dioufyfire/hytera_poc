import { useEffect, useState } from 'react'
import { api, type Alarm, type Device, type Group } from './api'
import { named } from './Holder'
import { ago, lastAt, origin } from './Map'
import { setSiren, soundReady, unlockSound } from './siren'
import { useAction } from './ui'

const when = (date: string) => new Date(date).toLocaleString('fr', { dateStyle: 'short', timeStyle: 'medium' })
const TITLE = document.title

type Props = {
  /** En cours seulement. */
  alarms: Alarm[]
  groups: Group[]
  devices: Device[]
  refresh: () => Promise<void>
  onLocate: (id: string) => void
  /** Groupe écouté par la console, 0 si aucun. */
  listening: number
  onListen: (group: number) => void
}

/** Alertes SOS en cours, avec la sirène. */
export function Alarms({ alarms, groups, devices, refresh, onLocate, listening, onListen }: Props) {
  const [sound, setSound] = useState(soundReady)
  const ringing = alarms.length > 0

  useEffect(() => {
    const unlock = () => unlockSound().then(() => setSound(soundReady()), () => {})
    unlock() // suffit juste après la connexion ; sinon, au premier clic
    addEventListener('click', unlock)
    addEventListener('keydown', unlock)
    return () => {
      removeEventListener('click', unlock)
      removeEventListener('keydown', unlock)
    }
  }, [])

  useEffect(() => {
    setSiren(ringing)
    document.title = ringing ? `SOS (${alarms.length}) ${TITLE}` : TITLE
  }, [ringing, alarms.length, sound])
  useEffect(() => () => { setSiren(false); document.title = TITLE }, [])

  return (
    <section className="alarms" aria-label="Alertes SOS">
      {!sound && (
        <p className="sound" role="status">
          Le son des alertes SOS est bloqué par le navigateur. <button>Activer le son</button>
        </p>
      )}
      {alarms.map(a => (
        <ActiveAlarm key={a.id} alarm={a} group={groups.find(g => g.id === a.group)?.name}
          device={devices.find(d => d.id === a.device)} refresh={refresh} onLocate={onLocate}
          listening={listening} onListen={onListen} />
      ))}
    </section>
  )
}

type ActiveProps = Pick<Props, 'refresh' | 'onLocate' | 'listening' | 'onListen'> & { alarm: Alarm; group?: string; device?: Device }

function ActiveAlarm({ alarm, group, device, refresh, onLocate, listening, onListen }: ActiveProps) {
  const { busy, error, run } = useAction()
  return (
    <div className="alarm" role="alert">
      <div>
        <strong>{alarm.reason === 'lone_worker' ? `Travailleur isolé sans réponse : ${named(alarm.label, alarm.holder)}` : `SOS de ${named(alarm.label, alarm.holder)}`}</strong>
        <span>{group ? `Groupe ${group}, d` : 'D'}éclenché le {when(alarm.raised_at)}</span>
        <span>{device?.position ? `Position relevée ${ago(lastAt(device.position))}, à ${Math.round(device.position.accuracy)} m près${origin(device.position)}` : 'Position inconnue'}</span>
        {error && <span>{error}</span>}
      </div>
      {group && listening !== alarm.group && <button className="second" onClick={() => onListen(alarm.group)}>Écouter le groupe</button>}
      {device?.position && <button className="second" onClick={() => onLocate(alarm.device)}>Voir sur la carte</button>}
      <button disabled={busy} onClick={() => run(async () => { await api.ackAlarm(alarm.id); await refresh() })}>
        Prendre en charge
      </button>
    </div>
  )
}

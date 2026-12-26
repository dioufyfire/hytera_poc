import { useEffect, useState } from 'react'
import { api, type Device, type NearbyStatus } from './api'
import { Dialog } from './ui'

const FREE = 10_000 // demandes gratuites par mois et par compte Google (tarif du 22/12/2026)
const PRICE = 5 // dollars les 1 000 suivantes

type Props = { devices: Device[]; refresh: () => Promise<void>; onClose: () => void }

/** Localisation par les Wi-Fi et les antennes quand le GPS échoue : activation, clés, plafonds et consommation. */
export function NearbyDialog({ devices, refresh, onClose }: Props) {
  const [saved, setSaved] = useState<NearbyStatus | null>(null)
  const [form, setForm] = useState({ enabled: false, monthly: 0, reserve: 0, key: '', map_key: '' })
  const [failed, setFailed] = useState('')
  useEffect(() => {
    api.nearby().then(n => {
      setSaved(n)
      setForm({ enabled: n.enabled, monthly: n.monthly, reserve: n.reserve, key: '', map_key: '' })
    }, e => setFailed(e.message))
  }, [])
  if (!saved) return <Dialog title="Localisation sans GPS" onClose={onClose}><p className="note">{failed || 'Chargement…'}</p></Dialog>

  const number = (key: 'monthly' | 'reserve', label: string) => (
    <label>
      {label}
      <input type="number" min={0} max={10_000} required value={Number.isNaN(form[key]) ? '' : form[key]}
        onChange={e => setForm({ ...form, [key]: e.target.valueAsNumber })} />
    </label>
  )
  const secret = (key: 'key' | 'map_key', label: string, known: boolean, hint: string) => (
    <label>
      {label}
      <input type="password" autoComplete="off" required={form.enabled && !known} value={form[key]}
        placeholder={known ? 'Enregistrée. Remplir pour la changer' : ''} onChange={e => setForm({ ...form, [key]: e.target.value })} />
      <small>{hint}</small>
    </label>
  )
  const active = devices.filter(d => !d.disabled && !d.no_location).length
  const most = active * (form.monthly + form.reserve)
  const cost = Math.max(0, most - FREE) / 1000 * PRICE
  const use = Object.entries(saved.status.use).sort((a, b) => b[1].calls - a[1].calls)
  const total = use.reduce((sum, [, u]) => sum + u.calls, 0)
  const save = async () => {
    await api.setNearby(form)
    await refresh()
  }
  return (
    <Dialog title="Localisation sans GPS" submit="Enregistrer" onSubmit={save} onClose={onClose}>
      <p className="note">Quand le GPS d'une radio ne trouve rien, elle relève les Wi-Fi et les antennes 4G autour d'elle, et Google en déduit une position. Rien n'est demandé si la radio n'a pas bougé, ou si ses Wi-Fi sont déjà connus.</p>
      <label className="check">
        <input type="checkbox" checked={form.enabled} onChange={e => setForm({ ...form, enabled: e.target.checked })} />
        Activer la localisation sans GPS
      </label>
      {secret('key', 'Clé Google du serveur', saved.has_key, 'API Geolocation, limitée à l\'adresse IP du serveur.')}
      {secret('map_key', 'Clé Google de la carte', saved.has_map_key, `API Map Tiles, limitée au site ${location.origin}.`)}
      {number('monthly', 'Demandes par radio et par mois')}
      {number('reserve', 'En plus, seulement pendant un SOS')}
      {Number.isFinite(most) && (
        <p className="note">
          Au plus {most.toLocaleString('fr-FR')} demandes par mois pour {active} {active > 1 ? 'radios' : 'radio'}, soit {cost > 0 ? `${cost.toLocaleString('fr-FR', { maximumFractionDigits: 0 })} $` : '0 $, dans la part gratuite de Google'}. Hors images de la carte, comptées à part.
        </p>
      )}
      {saved.status.error && <p className="warning">Dernière demande : {saved.status.error}.</p>}
      <details>
        <summary>Ce mois-ci : {total.toLocaleString('fr-FR')} {total > 1 ? 'demandes à Google' : 'demande à Google'}, {saved.status.places.toLocaleString('fr-FR')} Wi-Fi connus</summary>
        {use.length === 0 ? <p className="note">Aucune demande à Google ce mois-ci.</p> : (
          <table className="usage">
            <thead><tr><th>Radio</th><th>Demandes</th><th>Dont SOS</th></tr></thead>
            <tbody>{use.map(([id, u]) => <tr key={id}><td>{devices.find(d => d.id === id)?.label ?? id}</td><td>{u.calls}</td><td>{u.sos ?? 0}</td></tr>)}</tbody>
          </table>
        )}
      </details>
      <p className="note">Google reçoit les identifiants des Wi-Fi et des antennes, sans le nom ni le numéro de la radio. Prévenez les agents. Dès qu'une radio a une position donnée par Google, la carte de la console devient celle de Google. Ces positions sont effacées après 30 jours et ne déclenchent pas d'alerte de zone. Celles des Wi-Fi connus en déclenchent, après deux relevés de suite.</p>
    </Dialog>
  )
}

import { useState } from 'react'
import { api, type Battery, type Device } from './api'
import { ago } from './Map'
import { useAction } from './ui'

const LOW = 20 // pourcentage à partir duquel la console prévient
const REQUEST = 'Batterie faible. Merci de mettre la radio en charge.'

const isLow = (b?: Battery) => b !== undefined && b.level <= LOW && !b.charging

/** Niveau d'une radio dans la liste. Hors ligne, c'est le dernier connu. */
export function BatteryLevel({ device }: { device: Device }) {
  const b = device.battery
  if (!b) return <span className="note">Inconnue</span>
  return (
    <span className={isLow(b) ? 'battery low' : 'battery'}>
      <meter min={0} max={100} value={b.level} aria-hidden="true" /> {b.level} %
      {b.charging ? <small>En charge</small> : !device.online && <small>{ago(b.at)}</small>}
    </span>
  )
}

/** Radios en ligne à recharger, avec un message tout prêt pour leur porteur. */
export function LowBatteries({ devices }: { devices: Device[] }) {
  const low = devices.filter(d => d.online && !d.disabled && isLow(d.battery)).sort((a, b) => a.battery!.level - b.battery!.level)
  if (low.length === 0) return null
  return (
    <section className="low-batteries" role="status" aria-label="Batteries faibles">
      <strong>{low.length > 1 ? `${low.length} batteries faibles` : 'Batterie faible'}</strong>
      <ul>{low.map(d => <LowBattery key={d.id} device={d} />)}</ul>
    </section>
  )
}

function LowBattery({ device }: { device: Device }) {
  const [sent, setSent] = useState(false)
  const { busy, error, run } = useAction()
  return (
    <li>
      <span>{device.label} : {device.battery!.level} %</span>
      {sent ? <span className="note">Demande envoyée</span> : (
        <button disabled={busy} aria-label={`Demander à ${device.label} de recharger`}
          onClick={() => run(async () => { await api.sendMessage({ to: device.id, text: REQUEST }); setSent(true) })}>
          Demander de recharger
        </button>
      )}
      {error && <span className="error" role="alert">{error}</span>}
    </li>
  )
}

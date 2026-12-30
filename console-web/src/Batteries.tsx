import type { Device } from './api'
import { ago } from './Map'

/** Niveau d'une radio dans la liste. Hors ligne, c'est le dernier connu. low : seuil des alertes, 0 : aucun. */
export function BatteryLevel({ device, low }: { device: Device; low: number }) {
  const b = device.battery
  if (!b) return <span className="note">Batterie inconnue</span>
  return (
    <span className={b.level <= low && !b.charging ? 'battery low' : 'battery'}>
      <meter min={0} max={100} value={b.level} aria-hidden="true" /> {b.level} %
      {b.charging ? <small>En charge</small> : !device.online && <small>{ago(b.at)}</small>}
    </span>
  )
}

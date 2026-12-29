import { useState } from 'react'
import { api, type Device, type POI } from './api'
import { nameOf } from './Holder'
import { IconButton } from './Icons'
import { Dialog } from './ui'

type Props = {
  devices: Device[]
  hidden: Set<string> // radios cachées sur la carte
  onHidden: (h: Set<string>) => void
  onLocate: (id: string) => void
  pois: POI[]
  hiddenPois: Set<number>
  onHiddenPois: (h: Set<number>) => void
  admin: boolean
  /** Le point à placer attend un clic sur la carte. */
  adding: boolean
  onAdding: (on: boolean) => void
  /** Ouvre le rejeu du trajet d'une radio. */
  onReplay: (id: string) => void
  refresh: () => Promise<void>
}

const toggle = <T,>(set: Set<T>, item: T) => {
  const next = new Set(set)
  if (!next.delete(item)) next.add(item)
  return next
}

/** Menu de gauche de l'onglet Carte : les radios à montrer, puis les points d'intérêt. */
export function MapSide({ devices, hidden, onHidden, onLocate, pois, hiddenPois, onHiddenPois, admin, adding, onAdding, onReplay, refresh }: Props) {
  const [editing, setEditing] = useState<POI | null>(null)
  const [removing, setRemoving] = useState<POI | null>(null)
  const sorted = [...devices].sort((a, b) => Number(b.online) - Number(a.online) || a.label.localeCompare(b.label, 'fr', { numeric: true }))
  return (
    <>
      <div className="heading">
        <h2>Radios</h2>
        <span className="side-tools">
          <button onClick={() => onHidden(new Set())} disabled={hidden.size === 0}>Toutes</button>
          <button onClick={() => onHidden(new Set(devices.map(d => d.id)))} disabled={hidden.size === devices.length}>Aucune</button>
        </span>
      </div>
      <ul className="picks">
        {sorted.map(d => (
          <li key={d.id}>
            <label className="check">
              <input type="checkbox" checked={!hidden.has(d.id)} onChange={() => onHidden(toggle(hidden, d.id))} />
              <i className={d.online ? 'dot online' : 'dot'} aria-hidden="true" />
              <span>{d.holder ?? d.label}<small>{d.holder && `${d.label}, `}{d.online ? (d.holder ? 'en ligne' : 'En ligne') : d.holder ? 'hors ligne' : 'Hors ligne'}{!d.position && (d.no_location ? ', non localisée' : d.off_duty ? ', hors service' : !d.locating ? ', hors des heures de service' : ', position inconnue')}</small></span>
            </label>
            {d.position && <IconButton icon="locate" label={`Centrer sur ${nameOf(d)}`} onClick={() => onLocate(d.id)} />}
            <IconButton icon="route" label={`Rejouer le trajet de ${nameOf(d)}`} onClick={() => onReplay(d.id)} />
          </li>
        ))}
      </ul>

      <div className="heading">
        <h2>Points d'intérêt</h2>
        {admin && <button onClick={() => onAdding(!adding)} aria-pressed={adding}>{adding ? 'Annuler' : 'Ajouter'}</button>}
      </div>
      {adding && <p className="note">Cliquez sur la carte à l'endroit du point.</p>}
      {pois.length === 0 && !adding && <p className="note">Aucun point. Un point d'intérêt marque un lieu utile : bureau, dépôt, hôpital, rendez-vous.</p>}
      <ul className="picks">
        {pois.map(p => (
          <li key={p.id}>
            <label className="check">
              <input type="checkbox" checked={!hiddenPois.has(p.id)} onChange={() => onHiddenPois(toggle(hiddenPois, p.id))} />
              <i className="poi-pin static" aria-hidden="true" />
              <span>{p.name}</span>
            </label>
            {admin && <IconButton icon="edit" label={`Renommer ${p.name}`} onClick={() => setEditing(p)} />}
            {admin && <IconButton icon="remove" label={`Supprimer ${p.name}`} danger onClick={() => setRemoving(p)} />}
          </li>
        ))}
      </ul>
      {editing && <POIDialog poi={editing} refresh={refresh} onClose={() => setEditing(null)} />}
      {removing && (
        <Dialog title={`Supprimer ${removing.name}`} submit="Supprimer le point" danger onClose={() => setRemoving(null)}
          onSubmit={async () => { await api.removePOI(removing.id); await refresh() }}>
          <p>Le point disparaît de la carte pour tous les comptes.</p>
        </Dialog>
      )}
    </>
  )
}

/** Nom d'un point d'intérêt, nouveau (sans id) ou existant. */
export function POIDialog({ poi, refresh, onClose }: { poi: Omit<POI, 'id'> & { id?: number }; refresh: () => Promise<void>; onClose: () => void }) {
  const [name, setName] = useState(poi.name)
  const save = async () => {
    if (poi.id) await api.setPOI({ ...poi, id: poi.id, name: name.trim() })
    else await api.addPOI({ ...poi, name: name.trim() })
    await refresh()
  }
  return (
    <Dialog title={poi.id ? `Renommer ${poi.name}` : 'Nouveau point d\'intérêt'} submit="Enregistrer" onSubmit={save} onClose={onClose}>
      <label>
        Nom
        <input value={name} onChange={e => setName(e.target.value)} required maxLength={40} autoFocus autoComplete="off" placeholder="Hôpital, dépôt, point de rendez-vous…" />
      </label>
    </Dialog>
  )
}

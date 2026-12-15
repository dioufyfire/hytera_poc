import { useEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import L from 'leaflet'
import { api, type Device, type Group, type POI, type Zone } from './api'
import { baseMap, drawPOIs, drawZones } from './Map'
import { IconButton } from './Icons'
import { Dialog } from './ui'

export const ZONE_KINDS = { forbidden: 'Zone interdite', site: 'Site' } as const
const MAX_POINTS = 50

type Draft = { zone?: Zone; points: [number, number][] }

type Props = {
  zones: Zone[]; pois: POI[]; groups: Group[]; devices: Device[]; admin: boolean; refresh: () => Promise<void>
  /** Menu de gauche, où va la liste des zones. */
  side: HTMLElement | null
  /** Zones cachées sur les cartes. */
  hidden: Set<number>
  onHidden: (h: Set<number>) => void
}

/** Liste et carte des zones. Un administrateur les dessine point par point. */
export function Zones({ zones, pois, groups, devices, admin, refresh, side, hidden, onHidden }: Props) {
  const [draft, setDraft] = useState<Draft | null>(null) // zone en cours de dessin
  const [saving, setSaving] = useState<Draft | null>(null) // dessin fini : nom et type à choisir
  const [removing, setRemoving] = useState<Zone | null>(null)
  const box = useRef<HTMLDivElement>(null)
  const map = useRef<L.Map | null>(null)
  const layer = useRef<L.LayerGroup | null>(null)
  const drawing = useRef<Draft | null>(null)
  drawing.current = draft

  useEffect(() => {
    const m = baseMap(box.current!)
    map.current = m
    layer.current = L.layerGroup().addTo(m)
    m.on('click', e => {
      const d = drawing.current
      if (d && d.points.length < MAX_POINTS) setDraft({ ...d, points: [...d.points, [e.latlng.lat, e.latlng.lng]] })
    })
    return () => { m.remove() }
  }, [])

  useEffect(() => { // cadre les zones, ou à défaut les radios, une fois
    const all = zones.flatMap(z => z.points).concat(devices.filter(d => d.position).map(d => [d.position!.lat, d.position!.lon] as [number, number]))
    if (all.length > 0) map.current!.fitBounds(L.latLngBounds(all).pad(0.2), { maxZoom: 16 })
  }, []) // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    const group = layer.current!
    group.clearLayers()
    drawZones(group, zones.filter(z => z.id !== draft?.zone?.id && !hidden.has(z.id)))
    drawPOIs(group, pois)
    for (const d of devices) {
      if (d.position) L.circleMarker([d.position.lat, d.position.lon], { radius: 6, className: `point ${d.online ? 'fresh' : 'stale'}`, interactive: false }).addTo(group)
    }
    if (draft && draft.points.length > 0) {
      L.polygon(draft.points, { className: 'area draft', interactive: false }).addTo(group)
      for (const p of draft.points) L.circleMarker(p, { radius: 4, className: 'vertex', interactive: false }).addTo(group)
    }
    box.current!.classList.toggle('drawing', draft !== null)
  }, [zones, pois, devices, draft, hidden])

  const show = (z: Zone) => map.current!.fitBounds(L.latLngBounds(z.points).pad(0.3), { maxZoom: 18 })
  const scope = (z: Zone) => z.all ? 'toutes les radios' : z.groups.length === 0 ? 'aucune radio, son groupe a été supprimé' : `le groupe ${z.groups.map(id => groups.find(g => g.id === id)?.name).join(', ')}`

  return (
    <section className="zones" aria-label="Zones">
      {draft ? (
        <div className="replay-controls">
          <span>Cliquez sur la carte pour placer les coins de la zone, dans l'ordre. {draft.points.length} {draft.points.length > 1 ? 'points' : 'point'}.</span>
          <button onClick={() => setDraft({ ...draft, points: draft.points.slice(0, -1) })} disabled={draft.points.length === 0}>Retirer le dernier point</button>
          <button className="primary" disabled={draft.points.length < 3} onClick={() => setSaving(draft)}>Terminer</button>
          <button onClick={() => setDraft(null)}>Annuler</button>
        </div>
      ) : zones.length === 0 && <p className="note">Aucune zone. Une zone interdite prévient quand une radio y entre ; un site prévient quand une radio en sort.</p>}
      {side && createPortal(
        <>
          <div className="heading">
            <h2>Zones</h2>
            {admin && <button className="primary" onClick={() => setDraft({ points: [] })} disabled={draft !== null}>Ajouter</button>}
          </div>
          {zones.length > 1 && (
            <p className="side-tools">
              <button onClick={() => onHidden(new Set())} disabled={hidden.size === 0}>Toutes</button>
              <button onClick={() => onHidden(new Set(zones.map(z => z.id)))} disabled={hidden.size === zones.length}>Aucune</button>
            </p>
          )}
          <ul className="picks wide">
            {zones.map(z => (
              <li key={z.id}>
                <label className="check">
                  <input type="checkbox" checked={!hidden.has(z.id)} onChange={() => {
                    const next = new Set(hidden)
                    if (!next.delete(z.id)) next.add(z.id)
                    onHidden(next)
                  }} />
                  <i className={`zone-mark ${z.kind}`} aria-hidden="true" />
                  <span>{z.name}<small>{ZONE_KINDS[z.kind]}, {scope(z)}</small></span>
                </label>
                <IconButton icon="locate" label={`Voir ${z.name}`} onClick={() => show(z)} />
                {admin && <IconButton icon="edit" label={`Modifier ${z.name}`} onClick={() => setSaving({ zone: z, points: z.points })} />}
                {admin && <IconButton icon="draw" label={`Redessiner ${z.name}`} onClick={() => setDraft({ zone: z, points: [] })} />}
                {admin && <IconButton icon="remove" label={`Supprimer ${z.name}`} danger onClick={() => setRemoving(z)} />}
              </li>
            ))}
          </ul>
        </>, side)}
      <div className="map" ref={box} aria-label="Carte des zones" />
      {saving && <ZoneDialog draft={saving} groups={groups} refresh={refresh} onClose={() => setSaving(null)} onSaved={() => setDraft(null)} />}
      {removing && (
        <Dialog title={`Supprimer ${removing.name}`} submit="Supprimer la zone" danger onClose={() => setRemoving(null)}
          onSubmit={async () => { await api.removeZone(removing.id); await refresh() }}>
          <p>Ses alertes en cours s'arrêtent.</p>
        </Dialog>
      )}
    </section>
  )
}

function ZoneDialog({ draft, groups, refresh, onClose, onSaved }: { draft: Draft; groups: Group[]; refresh: () => Promise<void>; onClose: () => void; onSaved: () => void }) {
  const [name, setName] = useState(draft.zone?.name ?? '')
  const [kind, setKind] = useState<Zone['kind']>(draft.zone?.kind ?? 'forbidden')
  const [all, setAll] = useState(draft.zone?.all ?? true)
  const [chosen, setChosen] = useState(draft.zone?.groups ?? [])
  const save = async () => {
    const zone = { name: name.trim(), kind, points: draft.points, all, groups: all ? [] : chosen }
    if (draft.zone) await api.setZone({ ...zone, id: draft.zone.id })
    else await api.addZone(zone)
    await refresh()
    onSaved()
  }
  return (
    <Dialog title={draft.zone ? draft.zone.name : 'Nouvelle zone'} submit="Enregistrer" onSubmit={save} onClose={onClose}>
      <label>
        Nom
        <input value={name} onChange={e => setName(e.target.value)} required maxLength={40} autoFocus autoComplete="off" />
      </label>
      <label>
        Type
        <select value={kind} onChange={e => setKind(e.target.value as Zone['kind'])}>
          <option value="forbidden">Zone interdite : alerte quand une radio y entre</option>
          <option value="site">Site : alerte quand une radio en sort</option>
        </select>
      </label>
      <fieldset>
        <legend>Radios concernées</legend>
        <label className="check">
          <input type="checkbox" checked={all} onChange={e => setAll(e.target.checked)} />
          Toutes les radios
        </label>
        {!all && groups.map(g => (
          <label className="check" key={g.id}>
            <input type="checkbox" checked={chosen.includes(g.id)}
              onChange={e => setChosen(e.target.checked ? [...chosen, g.id] : chosen.filter(id => id !== g.id))} />
            Celles du groupe {g.name}
          </label>
        ))}
      </fieldset>
      <p className="note">Les alertes suivent les heures de service des alertes automatiques, et demandent le suivi de position. Une position imprécise de plus de 100 m est ignorée.</p>
    </Dialog>
  )
}

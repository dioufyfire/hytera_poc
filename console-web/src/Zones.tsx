import { useEffect, useRef, useState } from 'react'
import L from 'leaflet'
import { api, type Device, type Group, type Zone } from './api'
import { baseMap, drawZones } from './Map'
import { Dialog } from './ui'

export const ZONE_KINDS = { forbidden: 'Zone interdite', site: 'Site' } as const
const MAX_POINTS = 50

type Draft = { zone?: Zone; points: [number, number][] }

type Props = { zones: Zone[]; groups: Group[]; devices: Device[]; admin: boolean; refresh: () => Promise<void> }

/** Liste et carte des zones. Un administrateur les dessine point par point. */
export function Zones({ zones, groups, devices, admin, refresh }: Props) {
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
    drawZones(group, zones.filter(z => z.id !== draft?.zone?.id))
    for (const d of devices) {
      if (d.position) L.circleMarker([d.position.lat, d.position.lon], { radius: 6, className: `point ${d.online ? 'fresh' : 'stale'}`, interactive: false }).addTo(group)
    }
    if (draft && draft.points.length > 0) {
      L.polygon(draft.points, { className: 'area draft', interactive: false }).addTo(group)
      for (const p of draft.points) L.circleMarker(p, { radius: 4, className: 'vertex', interactive: false }).addTo(group)
    }
    box.current!.classList.toggle('drawing', draft !== null)
  }, [zones, devices, draft])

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
      ) : (
        <>
          {zones.length === 0 && <p className="note">Aucune zone. Une zone interdite prévient quand une radio y entre ; un site prévient quand une radio en sort.</p>}
          {zones.length > 0 && (
            <ul className="zone-list">
              {zones.map(z => (
                <li key={z.id}>
                  <span><b className={`zone-kind ${z.kind}`}>{ZONE_KINDS[z.kind]}</b> {z.name} <small className="note">pour {scope(z)}</small></span>
                  <button onClick={() => show(z)}>Voir</button>
                  {admin && <button onClick={() => setSaving({ zone: z, points: z.points })}>Modifier</button>}
                  {admin && <button onClick={() => setDraft({ zone: z, points: [] })}>Redessiner</button>}
                  {admin && <button onClick={() => setRemoving(z)}>Supprimer</button>}
                </li>
              ))}
            </ul>
          )}
          {admin && <p><button className="primary" onClick={() => setDraft({ points: [] })}>Dessiner une zone</button></p>}
        </>
      )}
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

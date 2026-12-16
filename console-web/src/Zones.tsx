import { useState } from 'react'
import { api, type Group, type Zone } from './api'
import { IconButton } from './Icons'
import { Dialog } from './ui'

export const ZONE_KINDS = { forbidden: 'Zone interdite', site: 'Site' } as const
const MAX_POINTS = 50

/** Zone en cours de dessin : nouvelle, ou redessinée quand zone est donnée. */
export type ZoneDraft = { zone?: Zone; points: [number, number][] }

/** Ajoute un point au dessin, dans la limite permise. */
export const addPoint = (d: ZoneDraft, lat: number, lon: number): ZoneDraft =>
  d.points.length < MAX_POINTS ? { ...d, points: [...d.points, [lat, lon]] } : d

type SideProps = {
  zones: Zone[]; groups: Group[]; admin: boolean; refresh: () => Promise<void>
  /** Zones cachées sur la carte. */
  hidden: Set<number>
  onHidden: (h: Set<number>) => void
  drawing: boolean
  onDraw: (d: ZoneDraft) => void
  /** Cadre la carte sur une zone. */
  onShow: (z: Zone) => void
}

/** Liste des zones dans le menu de gauche de la carte. Un administrateur les dessine point par point sur la carte. */
export function ZoneSide({ zones, groups, admin, refresh, hidden, onHidden, drawing, onDraw, onShow }: SideProps) {
  const [editing, setEditing] = useState<ZoneDraft | null>(null)
  const [removing, setRemoving] = useState<Zone | null>(null)
  const scope = (z: Zone) => z.all ? 'toutes les radios' : z.groups.length === 0 ? 'aucune radio, son groupe a été supprimé' : `le groupe ${z.groups.map(id => groups.find(g => g.id === id)?.name).join(', ')}`
  return (
    <>
      <div className="heading">
        <h2>Zones</h2>
        <span className="side-tools">
          {zones.length > 1 && (
            <>
              <button onClick={() => onHidden(new Set())} disabled={hidden.size === 0}>Toutes</button>
              <button onClick={() => onHidden(new Set(zones.map(z => z.id)))} disabled={hidden.size === zones.length}>Aucune</button>
            </>
          )}
          {admin && <button onClick={() => onDraw({ points: [] })} disabled={drawing}>Ajouter</button>}
        </span>
      </div>
      {zones.length === 0 && !drawing && <p className="note">Aucune zone. Une zone interdite prévient quand une radio y entre ; un site prévient quand une radio en sort.</p>}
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
            <IconButton icon="locate" label={`Voir ${z.name}`} onClick={() => onShow(z)} />
            {admin && <IconButton icon="edit" label={`Modifier ${z.name}`} onClick={() => setEditing({ zone: z, points: z.points })} />}
            {admin && <IconButton icon="draw" label={`Redessiner ${z.name}`} onClick={() => onDraw({ zone: z, points: [] })} disabled={drawing} />}
            {admin && <IconButton icon="remove" label={`Supprimer ${z.name}`} danger onClick={() => setRemoving(z)} />}
          </li>
        ))}
      </ul>
      {editing && <ZoneDialog draft={editing} groups={groups} refresh={refresh} onClose={() => setEditing(null)} onSaved={() => {}} />}
      {removing && (
        <Dialog title={`Supprimer ${removing.name}`} submit="Supprimer la zone" danger onClose={() => setRemoving(null)}
          onSubmit={async () => { await api.removeZone(removing.id); await refresh() }}>
          <p>Ses alertes en cours s'arrêtent.</p>
        </Dialog>
      )}
    </>
  )
}

type BarProps = { draft: ZoneDraft; groups: Group[]; refresh: () => Promise<void>; onDraft: (d: ZoneDraft | null) => void }

/** Consignes et boutons au-dessus de la carte pendant le dessin d'une zone. */
export function ZoneDrawBar({ draft, groups, refresh, onDraft }: BarProps) {
  const [saving, setSaving] = useState(false)
  return (
    <div className="replay-controls">
      <span>Cliquez sur la carte pour placer les coins de la zone, dans l'ordre. {draft.points.length} {draft.points.length > 1 ? 'points' : 'point'}.</span>
      <button onClick={() => onDraft({ ...draft, points: draft.points.slice(0, -1) })} disabled={draft.points.length === 0}>Retirer le dernier point</button>
      <button className="primary" disabled={draft.points.length < 3} onClick={() => setSaving(true)}>Terminer</button>
      <button onClick={() => onDraft(null)}>Annuler</button>
      {saving && <ZoneDialog draft={draft} groups={groups} refresh={refresh} onClose={() => setSaving(false)} onSaved={() => onDraft(null)} />}
    </div>
  )
}

function ZoneDialog({ draft, groups, refresh, onClose, onSaved }: { draft: ZoneDraft; groups: Group[]; refresh: () => Promise<void>; onClose: () => void; onSaved: () => void }) {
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

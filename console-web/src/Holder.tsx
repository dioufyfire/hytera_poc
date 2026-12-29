// Affectation des radios : à un employé, à un emplacement fixe, ou à personne.
import { useState } from 'react'
import { api, type Device, type Employee, type Place, type POI } from './api'
import { Icon } from './Icons'
import { Dialog } from './ui'
import { UsageIcon } from './Usage'

/** « Awa Ndiaye (Radio 01) », ou le seul nom de la radio si elle n'est pas affectée. */
export const named = (label: string, holder?: string) => (holder ? `${holder} (${label})` : label)
export const nameOf = (d: Device) => named(d.label, d.holder)

export function Named({ label, holder }: { label: string; holder?: string }) {
  return holder ? <><b>{holder}</b><small>{label}</small></> : <b>{label}</b>
}

/** Ajoute à chaque radio le nom de son employé ou de son lieu. */
export function withHolders(devices: Device[], employees: Employee[]): Device[] {
  const names = new Map(employees.map(e => [e.id, e.name]))
  return devices.map(d => ({ ...d, holder: d.place?.name ?? (d.employee ? names.get(d.employee) : undefined) }))
}

/** Seconde ligne d'une carte : fonction de l'employé, ou client du lieu. */
export function holderDetail(d: Device, employees: Employee[]) {
  if (d.place) return d.place.client ? `Client : ${d.place.client}` : 'Emplacement fixe'
  if (d.holder) return employees.find(e => e.id === d.employee)?.role || 'Employé'
  return 'Non affectée'
}

const initials = (name: string) => name.split(/\s+/).map(w => w[0] ?? '').join('').slice(0, 2).toUpperCase()

export function Avatar({ name, place }: { name?: string; place?: boolean }) {
  if (place) return <span className="avatar place" aria-hidden="true"><UsageIcon usage="post" /></span>
  if (!name) return <span className="avatar nobody" aria-hidden="true"><Icon name="add" /></span>
  return <span className="avatar" aria-hidden="true">{initials(name)}</span>
}

export const matches = (text: string, ...fields: (string | undefined)[]) => fields.join(' ').toLowerCase().includes(text.trim().toLowerCase())

type Kind = 'employee' | 'place' | 'none'
const KINDS: [Kind, string][] = [['employee', 'Employé'], ['place', 'Emplacement fixe'], ['none', 'Non affectée']]

type AssignProps = { device: Device; devices: Device[]; employees: Employee[]; pois: POI[]; refresh: () => Promise<void>; onClose: () => void }

/** Choisit à qui, ou à quel endroit, une radio est affectée. */
export function AssignDialog({ device, devices, employees, pois, refresh, onClose }: AssignProps) {
  const [kind, setKind] = useState<Kind>(device.place ? 'place' : 'employee')
  const [employee, setEmployee] = useState(device.employee ?? 0)
  const [place, setPlace] = useState<Place>(device.place ?? { name: '', client: '', contact: '' })
  const [text, setText] = useState('')
  const [order] = useState(() => { // ordre fixé à l'ouverture : la liste ne bouge pas sous le doigt
    const busy = new Set(devices.map(d => d.employee))
    return [...employees].sort((a, b) => Number(b.id === device.employee) - Number(a.id === device.employee)
      || Number(busy.has(a.id)) - Number(busy.has(b.id)) || a.name.localeCompare(b.name, 'fr')).map(e => e.id)
  })
  const people = order.flatMap(id => employees.find(e => e.id === id) ?? []).filter(e => matches(text, e.name, e.number, e.role))
  const chosen = employees.find(e => e.id === employee)
  const other = chosen && devices.find(d => d.employee === chosen.id && d.id !== device.id)
  const set = (change: Partial<Place>) => setPlace(p => ({ ...p, ...change }))

  const save = async () => {
    if (kind === 'employee' && !chosen) throw new Error('Choisissez un employé.')
    await api.assign(device.id, kind === 'employee' ? { employee } : kind === 'place' ? { place } : {})
    await refresh()
  }

  return (
    <Dialog title={`Affecter ${device.label}`} onSubmit={save} onClose={onClose}
      submit={kind === 'none' ? "Retirer l'affectation" : kind === 'employee' && chosen ? `Affecter à ${chosen.name}` : 'Affecter'}>
      <div className="choice" role="group" aria-label="Affectée à">
        {KINDS.map(([k, name]) => <button key={k} type="button" aria-pressed={kind === k} onClick={() => setKind(k)}>{name}</button>)}
      </div>
      {kind === 'employee' && (employees.length === 0 ? (
        <p className="note">Aucun employé pour le moment. Ajoutez-les d'abord dans Radios, Employés.</p>
      ) : (
        <>
          <label>
            Chercher un employé
            <input type="search" value={text} onChange={e => setText(e.target.value)} placeholder="Nom, matricule ou fonction" autoComplete="off" />
          </label>
          <div className="people" role="radiogroup" aria-label="Employés">
            {people.map(e => {
              const has = devices.find(d => d.employee === e.id)
              return (
                <label className="check" key={e.id}>
                  <input type="radio" name="employee" checked={employee === e.id} onChange={() => setEmployee(e.id)} />
                  <Avatar name={e.name} />
                  <span><b>{e.name}</b>{e.role && <small>{e.role}</small>}</span>
                  <small className={has ? 'has' : 'has free'}>{!has ? 'Sans radio' : has.id === device.id ? 'A cette radio' : `A déjà ${has.label}`}</small>
                </label>
              )
            })}
            {people.length === 0 && <p className="note">Aucun employé ne correspond.</p>}
          </div>
          {other && <p className="note">{chosen.name} rendra {other.label}, qui ne sera plus affectée.</p>}
        </>
      ))}
      {kind === 'place' && (
        <>
          <label>Nom de l'emplacement<input value={place.name} onChange={e => set({ name: e.target.value })} required maxLength={60} autoComplete="off" /></label>
          <label>Client (facultatif)<input value={place.client} onChange={e => set({ client: e.target.value })} maxLength={60} autoComplete="off" /></label>
          <label>Contact sur place (facultatif)<input value={place.contact} onChange={e => set({ contact: e.target.value })} maxLength={60} autoComplete="off" /></label>
          <label>
            Point sur la carte (facultatif)
            <select value={place.poi ?? 0} onChange={e => set({ poi: Number(e.target.value) || undefined })}>
              <option value={0}>Aucun</option>
              {pois.map(p => <option key={p.id} value={p.id}>{p.name}</option>)}
            </select>
            <small>Parmi les points d'intérêt déjà placés sur la carte.</small>
          </label>
        </>
      )}
      {kind === 'none' && <p className="note">La radio continue de marcher. Son ancienne affectation reste visible dans l'historique.</p>}
    </Dialog>
  )
}

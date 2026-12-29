import { useRef, useState } from 'react'
import { api, type Device, type Employee } from './api'
import { Avatar, matches, nameOf } from './Holder'
import { IconButton } from './Icons'
import { Status } from './DeviceList'
import { Dialog } from './ui'

type Props = { employees: Employee[]; devices: Device[]; admin: boolean; refresh: () => Promise<void> }
type Open = { kind: 'edit'; employee?: Employee } | { kind: 'radio' | 'remove'; employee: Employee }
type Filter = 'all' | 'with' | 'without'

/** Employés et la radio de chacun. Un opérateur les voit sans pouvoir les changer. */
export function Staff({ employees, devices, admin, refresh }: Props) {
  const [text, setText] = useState('')
  const [filter, setFilter] = useState<Filter>('all')
  const [open, setOpen] = useState<Open | null>(null)
  const close = () => setOpen(null)
  const radio = new Map(devices.filter(d => d.employee).map(d => [d.employee!, d]))
  const count = employees.filter(e => radio.has(e.id)).length
  const shown = employees
    .filter(e => filter === 'all' || radio.has(e.id) === (filter === 'with'))
    .filter(e => matches(text, e.name, e.role, e.phone, e.number, radio.get(e.id)?.label))
    .sort((a, b) => a.name.localeCompare(b.name, 'fr'))

  return (
    <section>
      <div className="heading">
        <h1>Employés</h1>
        <input type="search" placeholder="Nom, fonction ou téléphone" aria-label="Chercher un employé" value={text} onChange={e => setText(e.target.value)} />
        {admin && <button className="primary" onClick={() => setOpen({ kind: 'edit' })}>Ajouter un employé</button>}
      </div>
      <div className="chips" role="group" aria-label="Employés à afficher">
        {([['all', 'Tous', employees.length], ['with', 'Avec radio', count], ['without', 'Sans radio', employees.length - count]] as const).map(([f, name, n]) => (
          <button key={f} className="chip" aria-pressed={filter === f} onClick={() => setFilter(f)}>{name} <b>{n}</b></button>
        ))}
      </div>
      {shown.length === 0 ? <p className="empty">{employees.length === 0 ? 'Aucun employé pour le moment.' : 'Aucun employé ne correspond.'}</p> : (
        <div className="scroll">
          <table className="staff">
            <thead><tr><th>Employé</th><th>Fonction</th><th>Téléphone</th><th>Radio affectée</th>{admin && <th />}</tr></thead>
            <tbody>
              {shown.map(e => {
                const d = radio.get(e.id)
                return (
                  <tr key={e.id}>
                    <td><span className="person"><Avatar name={e.name} /><span><b>{e.name}</b>{e.number && <small>Matricule {e.number}</small>}</span></span></td>
                    <td>{e.role}</td>
                    <td>{e.phone && <a href={`tel:${e.phone.replace(/[^+\d]/g, '')}`}>{e.phone}</a>}</td>
                    <td>{d ? <><b>{d.label}</b><small><Status device={d} /></small></>
                      : admin ? <button onClick={() => setOpen({ kind: 'radio', employee: e })}>Affecter une radio</button> : <span className="note">Aucune</span>}</td>
                    {admin && (
                      <td className="actions">
                        {d && <IconButton icon="assign" label={`Changer la radio de ${e.name}`} onClick={() => setOpen({ kind: 'radio', employee: e })} />}
                        <IconButton icon="edit" label={`Modifier ${e.name}`} onClick={() => setOpen({ kind: 'edit', employee: e })} />
                        <IconButton icon="remove" label={`Supprimer ${e.name}`} danger onClick={() => setOpen({ kind: 'remove', employee: e })} />
                      </td>
                    )}
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}
      {open?.kind === 'edit' && <EmployeeDialog employee={open.employee} devices={devices} refresh={refresh} onClose={close} />}
      {open?.kind === 'radio' && <RadioDialog employee={open.employee} devices={devices} refresh={refresh} onClose={close} />}
      {open?.kind === 'remove' && (
        <Dialog title={`Supprimer ${open.employee.name}`} submit="Supprimer l'employé" danger onClose={close}
          onSubmit={async () => { await api.removeEmployee(open.employee.id); await refresh() }}>
          <p>{radio.has(open.employee.id) ? `${radio.get(open.employee.id)!.label} ne sera plus affectée. ` : ''}Son nom reste dans l'historique.</p>
        </Dialog>
      )}
    </section>
  )
}

type Common = { devices: Device[]; refresh: () => Promise<void>; onClose: () => void }

function RadioSelect({ devices, employee, value, onChange }: { devices: Device[]; employee?: number; value: string; onChange: (id: string) => void }) {
  const sorted = [...devices].sort((a, b) => a.label.localeCompare(b.label, 'fr', { numeric: true }))
  const free = sorted.filter(d => !d.holder || d.employee === employee), taken = sorted.filter(d => !free.includes(d))
  return (
    <select value={value} onChange={e => onChange(e.target.value)}>
      <option value="">Aucune</option>
      {free.length > 0 && <optgroup label="Non affectées">{free.map(d => <option key={d.id} value={d.id}>{d.label}</option>)}</optgroup>}
      {taken.length > 0 && <optgroup label="Déjà affectées">{taken.map(d => <option key={d.id} value={d.id}>{d.label}, {d.holder}</option>)}</optgroup>}
    </select>
  )
}

const Taken = ({ device, employee }: { device?: Device; employee?: number }) =>
  device?.holder && device.employee !== employee ? <p className="note">{nameOf(device)} : cette affectation sera remplacée.</p> : null

/** Donne la radio choisie à l'employé, ou lui retire la sienne. */
async function giveRadio(employee: number, before: string, after: string) {
  if (after === before) return
  if (after) await api.assign(after, { employee })
  else await api.assign(before, {})
}

function RadioDialog({ employee, devices, refresh, onClose }: Common & { employee: Employee }) {
  const [before] = useState(() => devices.find(d => d.employee === employee.id)?.id ?? '')
  const [radio, setRadio] = useState(before)
  return (
    <Dialog title={`Radio de ${employee.name}`} submit="Enregistrer" onClose={onClose}
      onSubmit={async () => { await giveRadio(employee.id, before, radio); await refresh() }}>
      <label>Radio<RadioSelect devices={devices} employee={employee.id} value={radio} onChange={setRadio} /></label>
      <Taken device={devices.find(d => d.id === radio)} employee={employee.id} />
    </Dialog>
  )
}

function EmployeeDialog({ employee, devices, refresh, onClose }: Common & { employee?: Employee }) {
  const [form, setForm] = useState<Omit<Employee, 'id'>>(() => ({
    name: employee?.name ?? '', role: employee?.role ?? '', phone: employee?.phone ?? '', number: employee?.number ?? '',
  }))
  const [before] = useState(() => (employee && devices.find(d => d.employee === employee.id)?.id) ?? '')
  const [radio, setRadio] = useState(before)
  const id = useRef(employee?.id) // gardé si l'ajout réussit mais pas l'affectation : un nouvel essai ne crée pas de double
  const set = (change: Partial<typeof form>) => setForm(f => ({ ...f, ...change }))
  const save = async () => {
    if (id.current) await api.setEmployee({ ...form, id: id.current })
    else id.current = (await api.addEmployee(form)).id
    await giveRadio(id.current, before, radio)
    await refresh()
  }
  return (
    <Dialog title={employee ? employee.name : 'Ajouter un employé'} submit={employee ? 'Enregistrer' : 'Ajouter'} onSubmit={save} onClose={onClose}>
      <label>Nom complet<input value={form.name} onChange={e => set({ name: e.target.value })} required maxLength={60} autoFocus autoComplete="off" /></label>
      <label>Fonction (facultatif)<input value={form.role} onChange={e => set({ role: e.target.value })} maxLength={40} autoComplete="off" /></label>
      <label>Téléphone (facultatif)<input type="tel" value={form.phone} onChange={e => set({ phone: e.target.value })} maxLength={30} autoComplete="off" /></label>
      <label>Matricule (facultatif)<input value={form.number} onChange={e => set({ number: e.target.value })} maxLength={30} autoComplete="off" /></label>
      <label>Radio (facultatif)<RadioSelect devices={devices} employee={employee?.id} value={radio} onChange={setRadio} /></label>
      <Taken device={devices.find(d => d.id === radio)} employee={employee?.id} />
    </Dialog>
  )
}

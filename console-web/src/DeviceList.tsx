import { useEffect, useRef, useState } from 'react'
import { PRIVATE_CALL, type Device, type Employee, type Group } from './api'
import { BatteryLevel } from './Batteries'
import { Avatar, holderDetail } from './Holder'
import { Icon, IconButton, type IconName } from './Icons'

/** Ce qu'on peut faire d'une radio. Les actions absentes ne sont pas permises. */
export type DeviceActions = {
  onCall: (d: Device) => void
  onWrite: (d: Device) => void
  onLocate: (d: Device) => void
  onAssign?: (d: Device) => void
  onEdit?: (d: Device) => void
  onToken?: (d: Device) => void
  onRemove?: (d: Device) => void
}

type Props = DeviceActions & {
  devices: Device[]
  employees: Employee[]
  groups: Group[]
  /** Seuil de batterie faible, 0 : aucun. */
  low: number
  /** Un appel est déjà ouvert. */
  busy: boolean
}

type Filter = 'all' | 'employee' | 'place' | 'none'
const kindOf = (d: Device): Filter => (d.place ? 'place' : d.holder ? 'employee' : 'none')
const FILTERS: [Filter, string][] = [['all', 'Toutes'], ['employee', 'Employés'], ['place', 'Emplacements fixes'], ['none', 'Non affectées']]

const NARROW = matchMedia('(max-width: 50rem)') // comme dans style.css
function useNarrow() {
  const [narrow, setNarrow] = useState(NARROW.matches)
  useEffect(() => {
    const change = () => setNarrow(NARROW.matches)
    NARROW.addEventListener('change', change)
    return () => NARROW.removeEventListener('change', change)
  }, [])
  return narrow
}

/** Radios et leur affectation : trois cartes par ligne, ou trois tuiles qui ouvrent leurs actions sur un téléphone. */
export function DeviceList({ devices, ...props }: Props) {
  const [filter, setFilter] = useState<Filter>('all')
  const [opened, setOpened] = useState('')
  const narrow = useNarrow()
  const shown = devices.filter(d => filter === 'all' || kindOf(d) === filter)
  const device = devices.find(d => d.id === opened)
  return (
    <>
      <div className="chips" role="group" aria-label="Radios à afficher">
        {FILTERS.map(([f, name]) => (
          <button key={f} className="chip" aria-pressed={filter === f} onClick={() => setFilter(f)}>
            {name} <b>{f === 'all' ? devices.length : devices.filter(d => kindOf(d) === f).length}</b>
          </button>
        ))}
      </div>
      {shown.length === 0 && <p className="empty">Aucune radio dans ce cas.</p>}
      <div className={narrow ? 'tiles-3' : 'cards'}>
        {shown.map(d => narrow
          ? <Tile key={d.id} device={d} low={props.low} onOpen={() => setOpened(d.id)} />
          : <Card key={d.id} device={d} {...props} />)}
      </div>
      {narrow && device && <Sheet device={device} {...props} onClose={() => setOpened('')} />}
    </>
  )
}

type One = Omit<Props, 'devices'> & { device: Device }

const groupNames = (d: Device, groups: Group[]) => groups.filter(g => d.groups.includes(g.id)).map(g => g.name).join(', ') || 'Aucun groupe'

function Card({ device: d, employees, groups, low, busy, ...on }: One) {
  return (
    <article className={['card', !d.holder && 'nobody', d.disabled && 'disabled'].filter(Boolean).join(' ')}>
      <div className="who">
        <Holder device={d} onAssign={on.onAssign} />
        <span><b>{d.holder ?? 'Non affectée'}</b><small>{d.holder ? holderDetail(d, employees) : "En attente d'affectation"}</small></span>
        <Status device={d} groups={groups} />
      </div>
      <div className="radio">
        <span><b>{d.label}</b> <small title={`Groupes autorisés. Priorité ${d.priority}.`}>{groupNames(d, groups)}</small></span>
        <BatteryLevel device={d} low={low} />
      </div>
      <div className="foot">
        <IconButton icon="call" label={d.online ? `Appeler ${d.label}` : `${d.label} est hors ligne`} disabled={!d.online || busy} onClick={() => on.onCall(d)} />
        <IconButton icon="write" label={`Écrire à ${d.label}`} onClick={() => on.onWrite(d)} />
        {d.position && <IconButton icon="locate" label={`Voir ${d.label} sur la carte`} onClick={() => on.onLocate(d)} />}
        {d.holder && on.onAssign && <IconButton icon="assign" label={`Changer l'affectation de ${d.label}`} onClick={() => on.onAssign!(d)} />}
        {on.onEdit && (
          <details className="more">
            <summary aria-label={`Autres actions pour ${d.label}`}><Icon name="more" /></summary>
            <div onClick={e => (e.currentTarget.parentElement as HTMLDetailsElement).open = false}><Manage device={d} {...on} /></div>
          </details>
        )}
      </div>
    </article>
  )
}

/** Image de l'employé ou du lieu. Sans affectation, c'est un bouton (+) pour ceux qui peuvent affecter. */
function Holder({ device: d, onAssign }: { device: Device; onAssign?: (d: Device) => void }) {
  if (d.holder || !onAssign) return <Avatar name={d.holder} place={!!d.place} />
  return (
    <button type="button" className="avatar nobody" aria-label={`Affecter ${d.label}`} data-tip="Affecter" onClick={() => onAssign(d)}>
      <Icon name="add" />
    </button>
  )
}

/** Actions réservées aux administrateurs. */
function Manage({ device: d, ...on }: Pick<DeviceActions, 'onAssign' | 'onEdit' | 'onToken' | 'onRemove'> & { device: Device }) {
  const item = (icon: IconName, name: string, act?: (d: Device) => void, danger = false) => act && (
    <button type="button" className={danger ? 'danger-text' : undefined} onClick={() => act(d)}><Icon name={icon} />{name}</button>
  )
  return (
    <>
      {item('assign', d.holder ? "Changer l'affectation" : 'Affecter la radio', on.onAssign)}
      {item('edit', 'Modifier la radio', on.onEdit)}
      {item('key', 'Nouveau jeton de connexion', on.onToken)}
      {item('remove', 'Supprimer la radio', on.onRemove, true)}
    </>
  )
}

function Tile({ device: d, low, onOpen }: { device: Device; low: number; onOpen: () => void }) {
  const state = d.disabled ? 'Désactivée' : !d.online ? 'Hors ligne' : d.talking ? 'Parle' : 'En ligne'
  const b = d.battery
  return (
    <button className={['tile', !d.holder && 'nobody', d.disabled && 'disabled'].filter(Boolean).join(' ')} onClick={onOpen}>
      <i className={`state ${d.disabled || !d.online ? '' : d.talking ? 'talking' : 'online'}`} aria-hidden="true" />
      <Avatar name={d.holder} place={!!d.place} />
      <b>{d.holder ?? 'Non affectée'}</b>
      <small>{d.label}</small>
      <small className={b && b.level <= low && !b.charging ? 'low' : undefined}>{b ? `${b.level} %` : 'Batterie ?'}</small>
      <span className="hidden">{state}</span>
    </button>
  )
}

/** Panneau du bas de l'écran avec le détail et les actions d'une radio. */
function Sheet({ device: d, employees, groups, low, busy, onClose, ...on }: One & { onClose: () => void }) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => ref.current?.showModal(), [])
  const act = (f?: (d: Device) => void) => f && ((x: Device) => { onClose(); f(x) })
  const phone = d.place?.contact || employees.find(e => e.id === d.employee)?.phone
  return (
    <dialog className="sheet" ref={ref} aria-label={d.holder ?? d.label} onCancel={e => { e.preventDefault(); onClose() }}
      onClick={e => { if (e.target === e.currentTarget) onClose() }}>
      <div className="sheet-body">
        <div className="who">
          <Holder device={d} onAssign={act(on.onAssign)} />
          <span><b>{d.holder ?? 'Non affectée'}</b><small>{d.holder ? holderDetail(d, employees) : "En attente d'affectation"}</small></span>
          <Status device={d} groups={groups} />
        </div>
        <dl>
          <dt>Radio</dt><dd>{d.label}</dd>
          <dt>Batterie</dt><dd><BatteryLevel device={d} low={low} /></dd>
          <dt>Groupes</dt><dd>{groupNames(d, groups)}</dd>
          {phone && <><dt>{d.place ? 'Contact' : 'Téléphone'}</dt><dd>{phone}</dd></>}
        </dl>
        <div className="main-actions">
          <button className="primary" disabled={!d.online || busy} onClick={() => act(on.onCall)!(d)}><Icon name="call" />Appeler</button>
          <button onClick={() => act(on.onWrite)!(d)}><Icon name="write" />Écrire</button>
          <button disabled={!d.position} onClick={() => act(on.onLocate)!(d)}><Icon name="locate" />Localiser</button>
        </div>
        <div className="manage">
          <Manage device={d} onAssign={act(on.onAssign)} onEdit={act(on.onEdit)} onToken={act(on.onToken)} onRemove={act(on.onRemove)} />
          <button type="button" onClick={onClose}>Fermer</button>
        </div>
      </div>
    </dialog>
  )
}

export function Status({ device, groups = [] }: { device: Device; groups?: Group[] }) {
  const where = device.group >= PRIVATE_CALL ? 'Appel privé' : groups.find(g => g.id === device.group)?.name
  if (device.disabled) return <span className="status">Désactivée</span>
  if (!device.online) return <span className="status">Hors ligne{device.off_duty && <small>Hors service</small>}</span>
  return (
    <span className={device.talking ? 'status talking' : 'status online'}>
      {device.talking ? 'Parle' : device.off_duty ? 'Hors service' : 'En ligne'}{where && <small>{where}</small>}
    </span>
  )
}

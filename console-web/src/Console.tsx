import { useEffect, useMemo, useRef, useState } from 'react'
import { api, PRIVATE_CALL, type Brand, type Device, type Group, type Message, type State } from './api'
import { Alarms } from './Alarms'
import { AppUpdates } from './AppUpdates'
import { Access } from './Access'
import { AutoAlerts, RulesDialog } from './AutoAlerts'
import { BatteryLevel } from './Batteries'
import { logoUrl } from './brand'
import { NearbyDialog } from './NearbyDialog'
import { BrandDialog } from './BrandDialog'
import { ConsoleDialog } from './ConsoleDialog'
import { Dashboard } from './Dashboard'
import { DeviceDialog, RemoveDeviceDialog, RenewTokenDialog, TokenDialog } from './DeviceDialogs'
import { GroupDialog, RemoveGroupDialog } from './GroupDialogs'
import { History } from './History'
import { Logs } from './Logs'
import { Map } from './Map'
import { Messages } from './Messages'
import { PasswordDialog } from './PasswordDialog'
import { BackgroundDialog } from './BackgroundDialog'
import { app, appVersion } from './app'
import { SecondFactorDialog, SecondFactorOffer } from './SecondFactorDialog'
import { Replay } from './Replay'
import { addPoint, ZoneDrawBar, ZoneSide, type ZoneDraft } from './Zones'
import { Clock } from './Clock'
import { MapSide, POIDialog } from './MapSide'
import { IconButton } from './Icons'
import { Reports } from './Reports'
import { RecordingDialog } from './RecordingDialog'
import { ServerStatus, type Pulse } from './ServerStatus'
import { TextsDialog } from './TextsDialog'
import { Users } from './Users'
import { VoiceBar } from './VoiceBar'

/** Fenêtre ouverte par-dessus la console. */
type Open =
  | { kind: 'device'; device?: Device }
  | { kind: 'remove-device' | 'renew-token'; device: Device }
  | { kind: 'token'; id: string; token: string }
  | { kind: 'group'; group?: Group }
  | { kind: 'remove-group'; group: Group }
  | { kind: 'password' | 'console' | 'texts' | 'recording' | 'brand' | 'rules' | 'nearby' | 'background' | 'second-factor' | 'second-factor-offer' }

const SEEN = 'messages-vus' // dernier message vu, gardé par le navigateur

type Props = { brand: Brand; onBrand: (b: Brand) => void; state: State; offline: boolean; pulse: Pulse; refresh: () => Promise<void>; logout: () => Promise<void> }

export function Console({ brand, onBrand, state, offline, pulse, refresh, logout }: Props) {
  const [selected, setSelected] = useState(0) // groupe choisi, 0 : toutes les radios
  const [search, setSearch] = useState('')
  const [open, setOpen] = useState<Open | null>(() => state.ask_second_factor ? { kind: 'second-factor-offer' } : null)
  const [view, setView] = useState<'list' | 'map' | 'reports' | 'messages' | 'history' | 'users' | 'logs' | 'access' | 'dashboard' | 'app'>('list')
  const [listening, setListening] = useState(0) // groupe écouté, 0 : aucun
  const [announcing, setAnnouncing] = useState(false) // annonce générale ouverte
  const admin = !state.operator
  const shownView = !admin && ['users', 'logs', 'access', 'dashboard', 'app'].includes(view) ? 'list' : view // les droits peuvent changer en cours de route
  useEffect(() => setMenu(false), [view])
  const select = (id: number) => {
    setSelected(id)
    setMenu(false)
    if (view === 'users' || view === 'logs' || view === 'access' || view === 'app' || view === 'map') setView('list') // ces vues ne dépendent pas d'un groupe
  }
  const heard = state.groups.find(g => g.id === listening)
  const [called, setCalled] = useState<Device | null>(null) // radio appelée en privé
  useEffect(() => { if (listening || called) setAnnouncing(false) }, [listening, called]) // une seule voix à la fois
  // App superviseur sans écoute en arrière-plan : la voix se coupe dès qu'on quitte l'app ou qu'on verrouille le
  // téléphone (sinon Android la laisse parfois tourner). L'écoute du groupe reprend au retour ; un appel ou une annonce non.
  const [away, setAway] = useState(false)
  useEffect(() => {
    if (!app) return
    const check = () => {
      const off = document.hidden && !app?.backgroundListening()
      setAway(off)
      if (off) { setCalled(null); setAnnouncing(false) }
    }
    document.addEventListener('visibilitychange', check)
    return () => document.removeEventListener('visibilitychange', check)
  }, [])
  const [messages, setMessages] = useState<Message[]>([])
  const [writeTo, setWriteTo] = useState('') // radio à qui écrire
  const [seen, setSeen] = useState(() => Number(localStorage.getItem(SEEN)))
  const unseen = messages.filter(m => m.from && m.id > seen).length
  useEffect(() => {
    let current = true
    api.messages().then(m => { if (current) setMessages(m) }, () => {})
    return () => { current = false }
  }, [state.messages, offline])
  useEffect(() => {
    const last = messages.at(-1)?.id ?? 0
    if (view !== 'messages' || selected !== 0 || last <= seen) return // un groupe en cache une partie
    localStorage.setItem(SEEN, String(last))
    setSeen(last)
  }, [view, selected, messages, seen])
  const [focus, setFocus] = useState<{ id: string } | null>(null)
  const [replay, setReplay] = useState<string | false>(false) // rejeu des trajets à la place des positions : la radio choisie, '' pour aucune
  const [hidden, setHidden] = useState<Set<string>>(() => new Set()) // radios cachées sur la carte
  const [hiddenPois, setHiddenPois] = useState<Set<number>>(() => new Set())
  const [hiddenZones, setHiddenZones] = useState<Set<number>>(() => new Set())
  const [addingPoi, setAddingPoi] = useState(false)
  const [zoneDraft, setZoneDraft] = useState<ZoneDraft | null>(null) // zone en cours de dessin sur la carte
  const [zoneFrame, setZoneFrame] = useState<{ points: [number, number][] } | null>(null)
  const drawZone = (d: ZoneDraft) => { setReplay(false); setAddingPoi(false); setZoneDraft(d) }
  const [newPoi, setNewPoi] = useState<{ lat: number; lon: number } | null>(null)
  // Hauteur de la bannière, pour que la barre de voix se colle dessous quand on fait défiler (téléphone)
  const banner = useRef<HTMLElement>(null)
  useEffect(() => {
    const top = banner.current
    if (!top) return
    const watch = new ResizeObserver(() => document.documentElement.style.setProperty('--top-height', `${top.offsetHeight}px`))
    watch.observe(top)
    return () => watch.disconnect()
  }, [])
  const [menu, setMenu] = useState(false) // menu de gauche déplié, sur un téléphone
  const sos = useMemo(() => new Set(state.alarms.map(a => a.device)), [state.alarms])
  const close = () => setOpen(null)
  useEffect(() => { // le menu du compte se ferme d'un clic ailleurs
    const shut = (e: MouseEvent) => {
      const menu = document.querySelector<HTMLDetailsElement>('.menu')
      if (menu?.open && !menu.contains(e.target as Node)) menu.open = false
    }
    document.addEventListener('click', shut)
    return () => document.removeEventListener('click', shut)
  }, [])
  const locate = (id: string) => {
    setSelected(0) // sinon un filtre pourrait cacher la radio
    setSearch('')
    setFocus({ id })
    setReplay(false)
    setZoneFrame(null)
    setHidden(h => { const next = new Set(h); next.delete(id); return next })
    setView('map')
  }

  const group = state.groups.find(g => g.id === selected)
  const mapDevices = state.devices.filter(d => !hidden.has(d.id)).filter(d => (d.label + ' ' + d.id).toLowerCase().includes(search.trim().toLowerCase()))
  const text = search.trim().toLowerCase()
  const devices = state.devices
    .filter(d => !group || d.groups.includes(group.id))
    .filter(d => (d.label + ' ' + d.id).toLowerCase().includes(text))
    .sort((a, b) => Number(b.online) - Number(a.online) || a.label.localeCompare(b.label, 'fr', { numeric: true }))

  return (
    <>
      <header className="top" ref={banner}>
        <div className="org">
          {logoUrl(brand) && <img src={logoUrl(brand)} alt="" />}
          <span><strong>{brand.name || 'PoC Pro'}</strong><small>Console radio</small></span>
        </div>
        <ServerStatus pulse={pulse} offline={offline} />
        <Clock />
        <details className="menu" onToggle={e => { if (e.currentTarget.open) e.currentTarget.querySelector('button')?.focus() }}>
          <summary>{state.user}<small>{admin ? 'Administrateur' : 'Opérateur'}</small></summary>
          <div onClick={e => (e.currentTarget.parentElement as HTMLDetailsElement).open = false}>
            {admin && <button onClick={() => setOpen({ kind: 'brand' })}>Personnalisation</button>}
            {admin && <button onClick={() => setOpen({ kind: 'console' })}>Voix de la console</button>}
            {admin && <button onClick={() => setOpen({ kind: 'rules' })}>Alertes automatiques</button>}
            {admin && <button onClick={() => setOpen({ kind: 'nearby' })}>Localisation sans GPS</button>}
            {app && <button onClick={() => setOpen({ kind: 'background' })}>Écoute en arrière-plan</button>}
            <button onClick={() => setOpen({ kind: 'password' })}>Mot de passe</button>
            <button onClick={() => setOpen({ kind: 'second-factor' })}>Double authentification<small>{state.second_factor ? 'Active' : 'Désactivée'}</small></button>
            <button onClick={logout}>Se déconnecter</button>
            <small className="version">Console {__CONSOLE_VERSION__}{appVersion && <><br />App superviseur {appVersion}</>}</small>
          </div>
        </details>
      </header>

      <Alarms alarms={state.alarms} groups={state.groups} devices={state.devices} refresh={refresh} onLocate={locate}
        listening={listening} onListen={setListening} />
      <AutoAlerts alerts={state.alerts} devices={state.devices} refresh={refresh} onLocate={locate} />
      {away ? null : called ? (
        <VoiceBar key={called.id} name={called.label} target={{ call: called.id }} console={state.console} onStop={() => setCalled(null)} />
      ) : announcing ? (
        <VoiceBar key="annonce" name="Annonce générale" target={{ all: 1 }} console={state.console} onStop={() => setAnnouncing(false)} />
      ) : heard ? (
        <VoiceBar key="groupe" name={heard.name} target={{ group: heard.id }} console={state.console} onStop={() => setListening(0)} />
      ) : (
        // Console ouverte : une radio peut l'appeler depuis son menu Contacts, même sans groupe écouté.
        <VoiceBar key="attente" name={state.console.label} target={{ desk: 1 }} console={state.console} onStop={() => {}} />
      )}

      <div className="layout">
        <aside>
          {!announcing && !called && <button className="announce" onClick={() => { setListening(0); setAnnouncing(true); setMenu(false) }}>Annonce générale</button>}
          {/* Sur un téléphone, le menu se replie sous un bouton qui dit ce qui est choisi */}
          <button className="side-toggle" aria-expanded={menu} onClick={() => setMenu(!menu)}>
            {shownView === 'map' ? 'Radios, zones et points d\'intérêt' : `Groupe : ${group?.name ?? 'Toutes les radios'}`}
            <span aria-hidden="true">{menu ? '▴' : '▾'}</span>
          </button>
          <div className={menu ? 'side-body open' : 'side-body'}>
          {shownView === 'map' ? (
            <>
            <MapSide devices={state.devices} hidden={hidden} onHidden={setHidden} onLocate={locate}
              pois={state.pois} hiddenPois={hiddenPois} onHiddenPois={setHiddenPois} admin={admin} refresh={refresh}
              adding={addingPoi} onAdding={on => { setAddingPoi(on); if (on) { setReplay(false); setZoneDraft(null) } }}
              onReplay={id => { setAddingPoi(false); setZoneDraft(null); setZoneFrame(null); setReplay(id) }} />
            <ZoneSide zones={state.zones} groups={state.groups} admin={admin} refresh={refresh} hidden={hiddenZones} onHidden={setHiddenZones}
              drawing={zoneDraft !== null} onDraw={drawZone} onShow={z => { setReplay(false); setZoneFrame({ points: z.points }) }} />
            </>
          ) : (
          <>
          <div className="heading">
            <h2>Groupes</h2>
            {admin && <button onClick={() => setOpen({ kind: 'group' })}>Ajouter</button>}
          </div>
          <ul className="groups">
            <GroupRow name="Toutes les radios" devices={state.devices} online={state.devices.filter(d => d.online)}
              active={!group} onSelect={() => select(0)} />
            {state.groups.map(g => (
              <GroupRow key={g.id} name={g.name}
                devices={state.devices.filter(d => d.groups.includes(g.id))}
                online={state.devices.filter(d => d.online && d.group === g.id)}
                active={g === group} onSelect={() => select(g.id)} />
            ))}
          </ul>
          </>
          )}
          </div>
        </aside>

        <main>
          <nav className="tabs" aria-label="Affichage">
            <button aria-pressed={view === 'list'} onClick={() => setView('list')}>Liste</button>
            <button aria-pressed={view === 'map'} onClick={() => { setFocus(null); setSelected(0); setView('map') }}>Carte et zones</button>
            <button aria-pressed={view === 'messages'} onClick={() => {
              if (unseen > 0) setSelected(0)
              setView('messages')
            }}>
              Messages{unseen > 0 && <b className="badge">{unseen}<span className="hidden"> non vus</span></b>}
            </button>
            <button aria-pressed={view === 'history'} onClick={() => setView('history')}>Historique</button>
            <button aria-pressed={view === 'reports'} onClick={() => setView('reports')}>Rapports</button>
            {admin && <button aria-pressed={view === 'dashboard'} onClick={() => setView('dashboard')}>Tableau de bord</button>}
            {admin && <button aria-pressed={view === 'users'} onClick={() => { setSelected(0); setView('users') }}>Comptes</button>}
            {admin && <button aria-pressed={view === 'app'} onClick={() => { setSelected(0); setView('app') }}>Application</button>}
            {admin && <button aria-pressed={view === 'logs'} onClick={() => { setSelected(0); setView('logs') }}>Journal</button>}
            {admin && <button aria-pressed={view === 'access'} onClick={() => { setSelected(0); setView('access') }}>Accès</button>}
          </nav>
          <div className="heading">
            <h1>{shownView === 'users' ? 'Comptes de la console' : shownView === 'logs' ? 'Journal du serveur' : shownView === 'access' ? 'Journal des accès' : shownView === 'app' ? 'Application des radios' : shownView === 'map' ? 'Carte des radios et des zones' : shownView === 'reports' ? 'Rapports' : group?.name ?? 'Toutes les radios'}</h1>
            {group && shownView === 'list' && (
              <>
                {listening !== group.id && <button className="primary" onClick={() => setListening(group.id)}>Écouter</button>}
                {admin && <button onClick={() => setOpen({ kind: 'group', group })}>Renommer</button>}
                {admin && <button onClick={() => setOpen({ kind: 'remove-group', group })}>Supprimer</button>}
              </>
            )}
            {(shownView === 'list' || shownView === 'map') && (
              <>
                <input type="search" placeholder="Nom ou numéro de série" aria-label="Chercher une radio"
                  value={search} onChange={e => setSearch(e.target.value)} />
                {admin && <button className="primary" onClick={() => setOpen({ kind: 'device' })}>Ajouter une radio</button>}
              </>
            )}
          </div>
          {shownView === 'map' ? (
            replay !== false ? <Replay googleKey={state.google_map} devices={state.devices} device={replay || undefined} onClose={() => setReplay(false)} /> : (
              <>
                {zoneDraft && <ZoneDrawBar draft={zoneDraft} groups={state.groups} refresh={refresh} onDraft={setZoneDraft} />}
                <Map googleKey={state.google_map} google={state.devices.some(d => d.position?.source === 'google')} devices={mapDevices} zones={state.zones.filter(z => !hiddenZones.has(z.id) && z.id !== zoneDraft?.zone?.id)}
                  pois={state.pois.filter(p => !hiddenPois.has(p.id))} sos={sos} focus={focus} onReplay={() => { setZoneFrame(null); setReplay('') }}
                  draft={zoneDraft?.points} frame={zoneFrame}
                  onPick={zoneDraft ? (lat, lon) => setZoneDraft(d => d && addPoint(d, lat, lon))
                    : addingPoi ? (lat, lon) => { setAddingPoi(false); setNewPoi({ lat, lon }) } : undefined} />
              </>
            )
          ) : shownView === 'reports' ? (
            <Reports brand={brand} group={group} />
          ) : shownView === 'messages' ? (
            <Messages messages={messages} groups={state.groups} devices={state.devices} group={group}
              to={writeTo} onTo={setWriteTo} onTexts={admin ? () => setOpen({ kind: 'texts' }) : undefined} />
          ) : shownView === 'users' ? (
            <Users me={state.user} refresh={refresh} />
          ) : shownView === 'dashboard' ? (
            <Dashboard groups={state.groups} devices={state.devices} group={group} />
          ) : shownView === 'app' ? (
            <AppUpdates devices={state.devices} />
          ) : shownView === 'access' ? (
            <Access />
          ) : shownView === 'logs' ? (
            <Logs devices={state.devices} />
          ) : shownView === 'history' ? (
            <History groups={state.groups} alarms={state.alarms} devices={state.devices} group={group} recording={state.recording}
              revision={state.history} onSettings={admin ? () => setOpen({ kind: 'recording' }) : undefined} />
          ) : devices.length === 0 ? (
            <p className="empty">{text ? 'Aucune radio ne correspond à cette recherche.' : 'Aucune radio ici pour le moment.'}</p>
          ) : (
            <div className="scroll">
              <table className="devices">
                <thead>
                  <tr><th>Radio</th><th>État</th><th>Batterie</th><th>Groupes autorisés</th><th>Priorité</th><th /></tr>
                </thead>
                <tbody>
                  {devices.map(d => (
                    <tr key={d.id} className={d.disabled ? 'disabled' : undefined}>
                      <td><b>{d.label}</b><small>{d.id}</small></td>
                      <td><Status device={d} groups={state.groups} /></td>
                      <td><BatteryLevel device={d} low={state.rules.battery} /></td>
                      <td>{state.groups.filter(g => d.groups.includes(g.id)).map(g => g.name).join(', ') || 'Aucun'}</td>
                      <td>{d.priority}</td>
                      <td className="actions">
                        <IconButton icon="call" label={d.online ? `Appeler ${d.label}` : `${d.label} est hors ligne`} disabled={!d.online || !!called} onClick={() => setCalled(d)} />
                        <IconButton icon="write" label={`Écrire à ${d.label}`} onClick={() => { setWriteTo(d.id); setView('messages') }} />
                        {d.position && <IconButton icon="locate" label={`Voir ${d.label} sur la carte`} onClick={() => locate(d.id)} />}
                        {admin && (
                          <>
                            <IconButton icon="edit" label={`Modifier ${d.label}`} onClick={() => setOpen({ kind: 'device', device: d })} />
                            <IconButton icon="key" label={`Nouveau jeton de connexion pour ${d.label}`} onClick={() => setOpen({ kind: 'renew-token', device: d })} />
                            <IconButton icon="remove" label={`Supprimer ${d.label}`} danger onClick={() => setOpen({ kind: 'remove-device', device: d })} />
                          </>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </main>
      </div>

      {open?.kind === 'device' && (
        <DeviceDialog device={open.device} groups={state.groups} defaultGroup={group?.id ?? state.groups[0]?.id}
          refresh={refresh} onClose={() => setOpen(o => (o === open ? null : o))}
          onToken={(id, token) => setOpen({ kind: 'token', id, token })} />
      )}
      {open?.kind === 'renew-token' && (
        <RenewTokenDialog device={open.device} refresh={refresh} onClose={() => setOpen(o => (o === open ? null : o))}
          onToken={(id, token) => setOpen({ kind: 'token', id, token })} />
      )}
      {open?.kind === 'token' && <TokenDialog id={open.id} token={open.token} onClose={close} />}
      {open?.kind === 'remove-device' && <RemoveDeviceDialog device={open.device} refresh={refresh} onClose={close} />}
      {open?.kind === 'group' && <GroupDialog group={open.group} refresh={refresh} onClose={close} />}
      {open?.kind === 'remove-group' && (
        <RemoveGroupDialog group={open.group} refresh={refresh} onClose={close}
          count={state.devices.filter(d => d.groups.includes(open.group.id)).length} />
      )}
      {open?.kind === 'console' && <ConsoleDialog console={state.console} refresh={refresh} onClose={close} />}
      {newPoi && <POIDialog poi={{ name: '', ...newPoi }} refresh={refresh} onClose={() => setNewPoi(null)} />}
      {open?.kind === 'rules' && <RulesDialog rules={state.rules} refresh={refresh} onClose={close} />}
      {open?.kind === 'nearby' && <NearbyDialog devices={state.devices} refresh={refresh} onClose={close} />}
      {open?.kind === 'recording' && <RecordingDialog recording={state.recording} refresh={refresh} onClose={close} />}
      {open?.kind === 'texts' && <TextsDialog console={state.console} refresh={refresh} onClose={close} />}
      {open?.kind === 'password' && <PasswordDialog onClose={close} />}
      {open?.kind === 'second-factor-offer' && <SecondFactorOffer onAccept={() => setOpen({ kind: 'second-factor' })} onClose={close} />}
      {open?.kind === 'second-factor' && (
        <SecondFactorDialog active={!!state.second_factor} left={state.recovery_left} refresh={refresh} onClose={close} />
      )}
      {open?.kind === 'background' && <BackgroundDialog onClose={close} />}
      {open?.kind === 'brand' && <BrandDialog brand={brand} onSaved={onBrand} onClose={close} />}
    </>
  )
}

type GroupRowProps = { name: string; devices: Device[]; online: Device[]; active: boolean; onSelect: () => void }

function GroupRow({ name, devices, online, active, onSelect }: GroupRowProps) {
  const speakers = online.filter(d => d.talking).map(d => d.label)
  return (
    <li>
      <button aria-pressed={active} onClick={onSelect}>
        <span>{name}</span>
        <span className="count">{online.length} en ligne sur {devices.length}</span>
        {speakers.length > 0 && <span className="talking">{speakers.join(', ')} {speakers.length > 1 ? 'parlent' : 'parle'}</span>}
      </button>
    </li>
  )
}

function Status({ device, groups }: { device: Device; groups: Group[] }) {
  const where = device.group >= PRIVATE_CALL ? 'Appel privé' : groups.find(g => g.id === device.group)?.name
  if (device.disabled) return <span className="status">Désactivée</span>
  if (!device.online) return <span className="status">Hors ligne{device.off_duty && <small>Hors service</small>}</span>
  return (
    <span className={device.talking ? 'status talking' : 'status online'}>
      {device.talking ? 'Parle' : device.off_duty ? 'Hors service' : 'En ligne'}{where && <small>{where}</small>}
    </span>
  )
}

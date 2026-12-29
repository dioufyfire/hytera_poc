// Appels à l'API de ptt-server, décrite dans docs/API_CONSOLE.md.

export type Group = { id: number; name: string }

/** Réglages d'une radio, modifiables par l'administrateur. */
export type DeviceSettings = {
  id: string
  label: string
  priority: number
  groups: number[]
  disabled: boolean
  /** Suivi de position coupé. */
  no_location: boolean
  /** Travailleur isolé : minutes entre deux appuis demandés, 0 : non. */
  lone_worker: number
  /** Icône sur la carte, voir Usage.tsx ; vide : agent à pied. */
  usage: string
}

export const PRIVATE_CALL = 0x8000

/**
 * Dernière position connue d'une radio ; accuracy est un rayon en mètres. source : absente pour le GPS, wifi pour
 * des Wi-Fi situés par nos radios, google pour l'API Geolocation, à ne montrer que sur une carte Google.
 * seen : dernière fois où la radio était encore au même endroit, d'après ce qu'elle capte.
 * backup : avec google seulement, la dernière position d'une autre source, à montrer sans carte Google.
 */
export type Position = { lat: number; lon: number; accuracy: number; at: string; source?: 'wifi' | 'google'; seen?: string; backup?: Position }

/** Point d'un trajet ; speed en km/h quand la radio la connaît. */
export type TrackPoint = Position & { speed?: number }

/** Dernier niveau annoncé par une radio, en pourcentage. */
export type Battery = { level: number; charging: boolean; at: string }

export type Device = DeviceSettings & {
  online: boolean
  /** Groupe écouté en ce moment, 0 si aucun, PRIVATE_CALL ou plus pendant un appel privé. */
  group: number
  talking: boolean
  /** L'agent s'est mis hors service sur sa radio : plus localisé, sauf en SOS. */
  off_duty: boolean
  /** Localisation active en ce moment (faux : coupée pour la radio, hors service ou hors des heures de service). */
  locating: boolean
  position?: Position
  battery?: Battery
  /** Affectation : un employé, un emplacement fixe, ou aucun des deux. */
  employee?: number
  place?: Place
  /** Nom de cet employé ou de ce lieu, ajouté par la console, voir Holder.tsx. */
  holder?: string
}

/** Personne qui utilise une radio. Seul le nom est toujours rempli. */
export type Employee = { id: number; name: string; role: string; phone: string; number: string }

/** Emplacement fixe d'une radio. poi : point d'intérêt de la carte. */
export type Place = { name: string; client: string; contact: string; poi?: number }

/** Alerte SOS, en cours tant que acked_at est absent. */
export type Alarm = {
  id: number
  device: string
  label: string
  /** Employé ou lieu à qui la radio était affectée. */
  holder?: string
  /** Groupe prévenu, 0 si aucun. */
  group: number
  /** lone_worker : le travailleur isolé n'a pas répondu. */
  reason?: string
  raised_at: string
  acked_by?: string
  acked_at?: string
}

/** Alerte automatique, levée et finie par le serveur. value : pourcentage, minutes ou km/h selon kind. */
export type AutoAlert = { id: number; device: string; label: string; kind: 'battery' | 'offline' | 'stop' | 'speed' | 'zone_in' | 'zone_out'; value: number; zone?: string; since: string; seen_by?: string }

/** Point d'intérêt placé sur la carte. */
export type POI = { id: number; name: string; lat: number; lon: number }

/** Zone dessinée sur la carte : [latitude, longitude] de chaque coin. all, ou les radios de groups. */
export type Zone = { id: number; name: string; kind: 'forbidden' | 'site'; points: [number, number][]; all: boolean; groups: number[] }

/** Seuils des alertes automatiques, 0 : coupée. Heures de service au format 07:30, vides : toujours. */
export type Rules = { battery: number; offline: number; stop: number; speed: number; start: string; end: string; locate_on_duty?: boolean }

/** Activité d'une radio sur la période d'un rapport. */
export type DeviceReport = { id: string; label: string; talks: number; talk_ms: number; calls: number; sos: number; alerts: number; meters: number }

/** Rapport d'activité, du jour from au jour to compris. Les alertes portent ended et seen_at une fois finies ou vues. */
export type ActivityReport = { from: string; to: string; devices: DeviceReport[]; alarms: Alarm[]; alerts: (AutoAlert & { ended?: string; seen_at?: string })[] }

/** La console dans les groupes, et les réponses rapides des radios. */
export type Console = { label: string; priority: number; texts: string[] }

/** Message écrit. Sans group ni to, il est pour la console. */
export type Message = {
  id: number
  /** Radio qui l'a envoyé ; absent : la console, au nom de by. */
  from?: string
  by?: string
  label: string
  /** Employé ou lieu à qui la radio était affectée. */
  from_holder?: string
  group?: number
  to?: string
  text: string
  at: string
  /** Par radio destinataire : 0 en attente, 1 reçu, 2 lu. */
  status: Record<string, number>
}

export type Party = { device: string; user?: string; label: string }

/** Prise de parole, ou appel privé terminé si call est vrai. */
export type Entry = {
  /** Heure de début, en millisecondes. */
  id: number
  from: Party
  group?: number
  to?: Party
  /** Employés ou lieux à qui les radios étaient affectées à ce moment-là. */
  from_holder?: string
  to_holder?: string
  ms: number
  audio?: boolean
  call?: boolean
  answered?: boolean
}

/** Un champ vide ne filtre pas. before est une heure en millisecondes. */
export type HistoryFilter = { group?: number; device?: string; before?: number }

/** Ce qui est enregistré, et la durée de conservation en jours. */
export type Recording = { days: number; groups: boolean; private: boolean }

/** Activité : up et down sont des octets envoyés et reçus par les radios. */
export type Count = { talks: number; ms: number; calls: number; up: number; down: number }

/** rows : total de la période par radio et par groupe. Le groupe 0 est la liaison, PRIVATE_CALL les appels privés. */
export type Report = { rows: (Count & { device: string; group: number })[]; days: (Count & { day: string })[] }

/** Version de l'application publiée pour les radios. devices vide : toutes. */
export type Release = { version: number; name: string; size: number; sha256: string; devices: string[]; at: string; by: string }

/** Application d'une radio depuis sa dernière connexion. version 0 : trop ancienne pour le dire. */
export type AppRadio = { device: string; version: number; name: string; state: string; reason?: string; at: string }

export type AppStatus = { release: Release | null; radios: AppRadio[] }

/** Apparence choisie par le client. logo : version de l'image, vide s'il n'y en a pas. */
export type Brand = { name: string; color: string; logo: string }

/** Ligne du journal du serveur. */
export type LogLine = { id: number; at: string; level: string; text: string; fields: { name: string; value: string }[] }

/** Compte de la console. Un opérateur a des droits réduits. */
export type User = { user: string; operator: boolean; /** Double authentification active. */ second_factor?: boolean }
export type AuditEntry = { at: string; user: string; action: string; target?: string; addr?: string }

export type State = User & { /** Double authentification jamais proposée à ce compte. */ ask_second_factor: boolean; /** Codes de secours restants. */ recovery_left: number; console: Console; groups: Group[]; devices: Device[]; /** En cours seulement. */ alarms: Alarm[]; alerts: AutoAlert[]; rules: Rules; zones: Zone[]; pois: POI[]; employees: Employee[]; messages: number; history: number; recording: Recording; /** Clé de la carte Google, si la localisation sans GPS est activée. */ google_map?: string }

/** Localisation sans GPS. Les clés ne reviennent jamais du serveur ; vides à l'envoi, elles ne changent pas. */
export type Nearby = { enabled: boolean; monthly: number; reserve: number }
export type NearbyStatus = Nearby & {
  has_key: boolean
  has_map_key: boolean
  /** use : demandes payantes du mois par radio, dont sos. places : Wi-Fi appris grâce au GPS. */
  status: { month: string; use: Record<string, { calls: number; sos?: number }>; places: number; last?: string; error?: string }
}

export class ApiError extends Error {
  constructor(readonly status: number, message: string) {
    super(message)
  }
}

async function call<T = void>(method: string, path: string, body?: unknown): Promise<T> {
  let response: Response
  try {
    response = await fetch('/api' + path, {
      method,
      headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
      signal: AbortSignal.timeout(15_000),
    })
  } catch {
    throw new ApiError(0, 'Le serveur ne répond pas.')
  }
  if (!response.ok) {
    const reply = await response.json().catch(() => null)
    throw new ApiError(response.status, sentence(reply?.error ?? `erreur ${response.status}`))
  }
  return response.status === 204 ? (undefined as T) : response.json()
}

/** Envoie un fichier tel quel. */
async function upload<T>(path: string, file: File): Promise<T> {
  const response = await fetch('/api' + path, { method: 'PUT', body: file, signal: AbortSignal.timeout(300_000) })
    .catch(() => { throw new ApiError(0, 'Le serveur ne répond pas.') })
  if (!response.ok) {
    const reply = await response.json().catch(() => null)
    throw new ApiError(response.status, sentence(reply?.error ?? `erreur ${response.status}`))
  }
  return response.json()
}

const sentence = (text: string) => text.charAt(0).toUpperCase() + text.slice(1) + '.'
const account = (name: string) => '/users/' + encodeURIComponent(name)
const at = (id: string) => '/devices/' + encodeURIComponent(id)

export const api = {
  /** Répond second_factor si le mot de passe est bon mais qu'il manque le code. */
  login: (user: string, password: string, code: string) => call<{ second_factor: true } | undefined>('POST', '/login', { user, password, code }),
  setupSecondFactor: () => call<{ secret: string; uri: string }>('POST', '/second-factor/setup'),
  enableSecondFactor: (password: string, code: string) => call<{ recovery: string[] }>('POST', '/second-factor', { password, code }),
  disableSecondFactor: (password: string, code: string) => call('POST', '/second-factor/disable', { password, code }),
  skipSecondFactor: () => call('POST', '/second-factor/later'),
  logout: () => call('POST', '/logout'),
  changePassword: (current: string, next: string) => call('POST', '/password', { current, new: next }),
  state: () => call<State>('GET', '/state'),

  addDevice: (device: DeviceSettings) => call<{ token: string }>('POST', '/devices', device),
  setDevice: (device: DeviceSettings) => call('PUT', at(device.id), device),
  removeDevice: (id: string) => call('DELETE', at(id)),
  renewToken: (id: string) => call<{ token: string }>('POST', at(id) + '/token'),

  assign: (id: string, to: { employee?: number; place?: Place }) => call('PUT', at(id) + '/holder', to),
  addEmployee: (e: Omit<Employee, 'id'>) => call<Employee>('POST', '/employees', e),
  setEmployee: (e: Employee) => call('PUT', `/employees/${e.id}`, e),
  removeEmployee: (id: number) => call('DELETE', `/employees/${id}`),

  addGroup: (name: string) => call<Group>('POST', '/groups', { name }),
  renameGroup: (id: number, name: string) => call('PUT', `/groups/${id}`, { name }),
  removeGroup: (id: number) => call('DELETE', `/groups/${id}`),

  setConsole: (console: Console) => call('PUT', '/console', console),

  messages: () => call<Message[]>('GET', '/messages'),
  sendMessage: (message: { text: string } & ({ group: number } | { to: string })) => call('POST', '/messages', message),

  track: (device: string, from: Date, to: Date) =>
    call<TrackPoint[]>('GET', `/devices/${encodeURIComponent(device)}/track?from=${from.toISOString().slice(0, 19)}Z&to=${to.toISOString().slice(0, 19)}Z`),
  history: (filter: HistoryFilter) => {
    const query = new URLSearchParams()
    for (const [key, value] of Object.entries(filter)) if (value) query.set(key, String(value))
    return call<Entry[]>('GET', `/history?${query}`)
  },
  recording: (id: number) => `/api/history/${id}/audio`,
  setRecording: (recording: Recording) => call('PUT', '/recording', recording),

  brand: () => call<Brand>('GET', '/brand'),
  setBrand: (b: Pick<Brand, 'name' | 'color'>) => call('PUT', '/brand', b),
  setLogo: (file: File) => upload<Brand>('/brand/logo', file),
  removeLogo: () => call('DELETE', '/brand/logo'),
  app: () => call<AppStatus>('GET', '/app'),
  seeAlert: (id: number) => call('POST', `/alerts/${id}/seen`),
  nearby: () => call<NearbyStatus>('GET', '/nearby'),
  setNearby: (n: Nearby & { key: string; map_key: string }) => call('PUT', '/nearby', n),
  setRules: (r: Rules) => call('PUT', '/rules', r),
  report: (from: string, to: string, group: number) => call<ActivityReport>('GET', `/report?from=${from}&to=${to}${group ? `&group=${group}` : ''}`),
  addPOI: (p: Omit<POI, 'id'>) => call<POI>('POST', '/pois', p),
  setPOI: (p: POI) => call('PUT', `/pois/${p.id}`, p),
  removePOI: (id: number) => call('DELETE', `/pois/${id}`),
  addZone: (z: Omit<Zone, 'id'>) => call<Zone>('POST', '/zones', z),
  setZone: (z: Zone) => call('PUT', `/zones/${z.id}`, z),
  removeZone: (id: number) => call('DELETE', `/zones/${id}`),
  publishApp: (file: File, devices: string[]) => upload<AppStatus>('/app' + (devices.length ? '?devices=' + devices.map(encodeURIComponent).join(',') : ''), file),
  withdrawApp: () => call('DELETE', '/app'),
  stats: (from: string, to: string, group?: number) => call<Report>('GET', `/stats?from=${from}&to=${to}${group ? `&group=${group}` : ''}`),
  logs: (after: number) => call<LogLine[]>('GET', `/logs?after=${after}`),
  audit: (from: Date, to: Date, user: string, q: string) =>
    call<{ entries: AuditEntry[]; more: boolean }>('GET', `/audit?from=${from.toISOString().slice(0, 19)}Z&to=${to.toISOString().slice(0, 19)}Z&user=${encodeURIComponent(user)}&q=${encodeURIComponent(q)}`),
  users: () => call<User[]>('GET', '/users'),
  addUser: (user: User) => call<{ password: string }>('POST', '/users', user),
  setUser: (user: User) => call('PUT', account(user.user), user),
  removeUser: (name: string) => call('DELETE', account(name)),
  removeSecondFactor: (name: string) => call('DELETE', account(name) + '/second-factor'),
  resetPassword: (name: string) => call<{ password: string }>('POST', account(name) + '/password'),

  alarms: () => call<Alarm[]>('GET', '/alarms'),
  ackAlarm: (id: number) => call('POST', `/alarms/${id}/ack`),
}

const RETRY_MS = 5000

/** Appelle onChange à chaque changement d'alerte ou de message annoncé par le serveur. Renvoie de quoi arrêter. */
export function watchAlarms(onChange: () => void): () => void {
  let source: EventSource
  let timer = 0
  const open = () => {
    source = new EventSource('/api/events')
    source.onmessage = onChange
    source.onerror = () => {
      // Le navigateur se reconnecte seul, sauf après une réponse d'erreur du proxy.
      if (source.readyState === EventSource.CLOSED) timer = window.setTimeout(open, RETRY_MS)
    }
  }
  open()
  return () => {
    clearTimeout(timer)
    source.close()
  }
}

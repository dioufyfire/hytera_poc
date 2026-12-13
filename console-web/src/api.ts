// Appels à l'API de ptt-server, décrite dans docs/API_CONSOLE.md.

export type Group = { id: number; name: string }

/** Réglages d'une radio, modifiables par l'administrateur. */
export type DeviceSettings = {
  id: string
  label: string
  priority: number
  groups: number[]
  disabled: boolean
}

export type Device = DeviceSettings & {
  online: boolean
  /** Groupe écouté en ce moment, 0 si aucun. */
  group: number
  talking: boolean
}

export type State = { user: string; groups: Group[]; devices: Device[] }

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

const sentence = (text: string) => text.charAt(0).toUpperCase() + text.slice(1) + '.'
const at = (id: string) => '/devices/' + encodeURIComponent(id)

export const api = {
  login: (user: string, password: string) => call('POST', '/login', { user, password }),
  logout: () => call('POST', '/logout'),
  changePassword: (current: string, next: string) => call('POST', '/password', { current, new: next }),
  state: () => call<State>('GET', '/state'),

  addDevice: (device: DeviceSettings) => call<{ token: string }>('POST', '/devices', device),
  setDevice: (device: DeviceSettings) => call('PUT', at(device.id), device),
  removeDevice: (id: string) => call('DELETE', at(id)),
  renewToken: (id: string) => call<{ token: string }>('POST', at(id) + '/token'),

  addGroup: (name: string) => call<Group>('POST', '/groups', { name }),
  renameGroup: (id: number, name: string) => call('PUT', `/groups/${id}`, { name }),
  removeGroup: (id: number) => call('DELETE', `/groups/${id}`),
}

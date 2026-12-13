import { useCallback, useEffect, useRef, useState } from 'react'
import { api, ApiError, watchAlarms, type State } from './api'
import { Console } from './Console'
import { Login } from './Login'

const REFRESH_MS = 2000

/** Choisit entre la page de connexion et la console, et tient l'état à jour. */
export function App() {
  const [state, setState] = useState<State | null>(null)
  const [signedOut, setSignedOut] = useState(false)
  const [offline, setOffline] = useState(false)
  const [expired, setExpired] = useState(false)
  const opened = useRef(false)
  const leaving = useRef(false) // déconnexion demandée, et non subie

  const refresh = useCallback(async () => {
    try {
      setState(await api.state())
      opened.current = true
      leaving.current = false
      setExpired(false)
      setSignedOut(false)
      setOffline(false)
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) {
        if (opened.current && !leaving.current) setExpired(true)
        opened.current = false
        setState(null)
        setSignedOut(true)
        setOffline(false)
      } else setOffline(true)
    }
  }, [])

  useEffect(() => {
    if (signedOut) return
    let timer = 0
    let stopped = false
    const loop = async () => {
      await refresh() // aussi en arrière-plan : une alerte SOS doit sonner
      if (!stopped) timer = window.setTimeout(loop, REFRESH_MS)
    }
    loop()
    const unwatch = watchAlarms(refresh)
    return () => {
      stopped = true
      unwatch()
      clearTimeout(timer)
    }
  }, [refresh, signedOut])

  const logout = async () => {
    leaving.current = true
    await api.logout().catch(() => {})
    await refresh()
  }

  if (signedOut) return <Login expired={expired} onDone={refresh} />
  if (!state) return <p className="loading">{offline ? 'Le serveur ne répond pas. Nouvel essai en cours.' : 'Chargement'}</p>
  return <Console state={state} offline={offline} refresh={refresh} logout={logout} />
}

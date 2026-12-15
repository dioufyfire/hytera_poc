import { useCallback, useEffect, useRef, useState } from 'react'
import { api, ApiError, watchAlarms, type Brand, type State } from './api'
import { loadBrand } from './brand'
import { Console } from './Console'
import { Login } from './Login'
import type { Pulse } from './ServerStatus'

const REFRESH_MS = 2000
const EXPIRED = 'connexion-perdue' // gardé pendant le rechargement de la page

/** Choisit entre la page de connexion et la console, et tient l'état à jour. */
export function App() {
  const [state, setState] = useState<State | null>(null)
  const [signedOut, setSignedOut] = useState(false)
  const [pulse, setPulse] = useState<Pulse>({ at: 0, ms: 0 })
  const [offline, setOffline] = useState(false)
  const [expired, setExpired] = useState(() => sessionStorage.getItem(EXPIRED) !== null)
  const opened = useRef(false)
  const leaving = useRef(false) // déconnexion demandée, et non subie
  const [brand, setBrand] = useState<Brand | null>(null)
  useEffect(() => { loadBrand().then(setBrand) }, [])

  const refresh = useCallback(async () => {
    const asked = Date.now()
    try {
      setState(await api.state())
      setPulse({ at: Date.now(), ms: Date.now() - asked })
      opened.current = true
      leaving.current = false
      sessionStorage.removeItem(EXPIRED)
      setExpired(false)
      setSignedOut(false)
      setOffline(false)
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) {
        if (opened.current && !leaving.current) {
          // Souvent une mise à jour du serveur : la page rechargée est la nouvelle version.
          sessionStorage.setItem(EXPIRED, '1')
          location.reload()
          return
        }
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

  if (!brand) return null // évite d'afficher un instant les couleurs par défaut
  if (signedOut) return <Login brand={brand} expired={expired} onDone={refresh} />
  if (!state) return <p className="loading">{offline ? 'Le serveur ne répond pas. Nouvel essai en cours.' : 'Chargement'}</p>
  return <Console brand={brand} onBrand={setBrand} state={state} offline={offline} pulse={pulse} refresh={refresh} logout={logout} />
}

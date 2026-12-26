// Fond des cartes : OpenStreetMap, ou Google quand il faut montrer une position donnée par Google.
import { useEffect, useRef, useState, type RefObject } from 'react'
import L from 'leaflet'
import 'leaflet/dist/leaflet.css'
import type { Position } from './api'

// Les images de la carte viennent des serveurs d'OpenStreetMap, prévus pour un usage modéré. Avec beaucoup
// d'utilisateurs, prendre un autre fournisseur ici et dans la politique de sécurité de static.go.
const TILES = 'https://tile.openstreetmap.org/{z}/{x}/{y}.png'
const CREDIT = '&copy; <a href="https://www.openstreetmap.org/copyright" target="_blank" rel="noreferrer">OpenStreetMap</a>'
const START: L.LatLngTuple = [14.7, -17.3] // Dakar, tant qu'aucune position n'est connue
const GOOGLE = 'https://tile.googleapis.com'

/** Fond affiché ; wait : Google n'a pas encore répondu. */
export type Ground = 'osm' | 'google' | 'wait'

type Session = { session: string; expiry: number }
const sessions: Record<string, Promise<Session> | undefined> = {} // par clé, commune à toutes les cartes de la page

// La session (deux semaines environ) fait partie de l'adresse des images, qui sont payantes. Le navigateur la garde
// d'une visite à l'autre : il retrouve ainsi les images que Google lui permet de garder.
const SAVED = 'carte-google'
const sharp = () => devicePixelRatio > 1
function savedSession(): Session | null {
  try {
    const s = JSON.parse(localStorage.getItem(SAVED) ?? 'null')
    return s && s.sharp === sharp() && typeof s.session === 'string' && s.expiry - Date.now() > 60_000 ? { session: s.session, expiry: s.expiry } : null
  } catch { return null }
}
function save(s: Session) {
  try { localStorage.setItem(SAVED, JSON.stringify({ ...s, sharp: sharp() })) } catch { /* navigation privée */ }
}

// La clé est limitée au site de la console : Google doit savoir quel site demande. Seul le domaine est transmis.
const site: RequestInit = { referrerPolicy: 'strict-origin-when-cross-origin' }

async function createSession(key: string): Promise<Session> {
  const response = await fetch(`${GOOGLE}/v1/createSession?key=${encodeURIComponent(key)}`, {
    ...site, method: 'POST', headers: { 'Content-Type': 'application/json' }, signal: AbortSignal.timeout(10_000),
    body: JSON.stringify({ mapType: 'roadmap', language: 'fr-FR', region: 'SN', ...(sharp() && { scale: 'scaleFactor2x', highDpi: true }) }),
  })
  if (!response.ok) throw new Error(`carte Google : ${response.status}`)
  const reply = await response.json()
  const session = { session: reply.session, expiry: Number(reply.expiry) * 1000 }
  save(session)
  return session
}

/** fresh : ne pas reprendre la session gardée, que Google a refusée. */
async function openSession(key: string, fresh = false): Promise<Session> {
  const known = fresh ? null : await sessions[key]?.catch(() => null) ?? savedSession()
  if (known && known.expiry - Date.now() > 60_000) return known
  const next = createSession(key)
  sessions[key] = next
  return next
}

/** Pose le fond Google et tient à jour les mentions qu'il exige. Échoue si Google refuse la clé. */
async function googleLayer(m: L.Map, key: string, stopped: () => boolean, failed: () => void) {
  const query = (s: Session) => `session=${encodeURIComponent(s.session)}&key=${encodeURIComponent(key)}`
  let session = await openSession(key)
  if (stopped()) return
  const address = () => `${GOOGLE}/v1/2dtiles/{z}/{x}/{y}?${query(session)}`
  const tiles = L.tileLayer(address(), { maxZoom: 20, referrerPolicy: 'strict-origin-when-cross-origin' }).addTo(m)
  let loaded = false, renewing = false, retried = false
  tiles.on('tileload', () => { loaded = true })
  tiles.on('tileerror', async () => {
    if (stopped() || renewing) return
    const over = session.expiry - Date.now() <= 60_000
    if (!over && loaded) return // une image manquée, ou le quota atteint
    const giveUp = () => { if (!stopped()) { tiles.remove(); credits.remove(); failed() } }
    if (!over && retried) return giveUp() // clé retirée ou quota atteint
    renewing = true
    try {
      if (!over) retried = true // la session gardée ne vaut peut-être plus rien : clé changée
      session = await openSession(key, !over)
      if (!stopped()) tiles.setUrl(address())
    } catch {
      if (!over) giveUp() // sinon, nouvel essai à la prochaine image
    }
    renewing = false
  })

  const credits = new L.Control({ position: 'bottomleft' })
  const box = L.DomUtil.create('div', 'google-credit')
  const name = document.createElement('b')
  name.textContent = 'Google Maps'
  const sources = document.createElement('span')
  box.append(name, sources)
  credits.onAdd = () => box
  credits.addTo(m)
  let timer = 0
  const update = () => {
    clearTimeout(timer)
    timer = window.setTimeout(async () => {
      if (stopped()) return
      const b = m.getBounds()
      const view = `zoom=${Math.round(m.getZoom())}&north=${Math.min(b.getNorth(), 85)}&south=${Math.max(b.getSouth(), -85)}&east=${Math.min(b.getEast(), 180)}&west=${Math.max(b.getWest(), -180)}`
      const reply = await fetch(`${GOOGLE}/tile/v1/viewport?${query(session)}&${view}`, site).then(r => r.ok ? r.json() : null).catch(() => null)
      if (reply?.copyright && !stopped()) sources.textContent = reply.copyright
    }, 400)
  }
  m.on('moveend', update)
  update()
}

/**
 * La clé Google, seulement s'il y a une position de Google à montrer : le reste du temps, la carte est celle
 * d'OpenStreetMap, gratuite. Une fois chargée, la carte Google reste jusqu'à la fermeture de l'onglet : en changer à
 * chaque position gênerait la lecture.
 */
export function useGoogleKey(key: string | undefined, needed: boolean) {
  const [used, setUsed] = useState(needed)
  if (needed && !used) setUsed(true)
  return used || needed ? key : undefined
}

/**
 * Prépare une carte vide dans box, avec son fond. googleKey vide : OpenStreetMap. Si Google ne répond pas, la carte
 * revient à OpenStreetMap ; les positions données par Google doivent alors être cachées : voir shown et visible.
 */
export function useMap(box: RefObject<HTMLDivElement | null>, googleKey = '') {
  const map = useRef<L.Map | null>(null)
  const layer = useRef<L.LayerGroup | null>(null)
  const view = useRef<{ center: L.LatLng; zoom: number } | null>(null) // gardée quand le fond change
  const [ground, setGround] = useState<Ground>(googleKey ? 'wait' : 'osm')
  useEffect(() => {
    let over = false
    const m = L.map(box.current!).setView(view.current?.center ?? START, view.current?.zoom ?? 11)
    m.attributionControl.setPrefix(false)
    m.createPane('names').style.zIndex = '590' // noms des lieux, sous les icônes des radios (600)
    map.current = m
    layer.current = L.layerGroup().addTo(m)
    const osm = () => {
      if (over) return
      // OpenStreetMap exige de savoir quel site affiche ses images : seul le domaine est transmis.
      L.tileLayer(TILES, { maxZoom: 19, attribution: CREDIT, referrerPolicy: 'strict-origin-when-cross-origin' }).addTo(m)
      setGround('osm')
    }
    if (googleKey) {
      setGround('wait')
      googleLayer(m, googleKey, () => over, osm).then(() => { if (!over) setGround(g => g === 'wait' ? 'google' : g) }, osm)
    } else osm()
    return () => {
      over = true
      view.current = { center: m.getCenter(), zoom: m.getZoom() }
      m.remove()
    }
  }, [googleKey])
  return { map, layer, ground }
}

/** Une position donnée par Google ne se montre que sur une carte Google : ce sont ses conditions. */
export const shown = (p: { source?: string } | undefined, ground: Ground) => !!p && (p.source !== 'google' || ground === 'google')

/** La position à montrer sur ce fond : la dernière, ou celle de secours si la dernière vient de Google. */
export const visible = (p: Position | undefined, ground: Ground) => shown(p, ground) ? p : p?.backup

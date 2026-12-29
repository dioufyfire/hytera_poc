import { nameOf } from './Holder'
import { useEffect, useRef, useState } from 'react'
import L from 'leaflet'
import type { Device, POI, Position, Zone } from './api'
import { fanOut, gather } from './gather'
import { shown, useGoogleKey, useMap, visible } from './ground'
import { usageSvg } from './Usage'

const STALE_MS = 5 * 60_000

/** Âge d'une position, en mots. */
export function ago(at: string) {
  const minutes = Math.floor((Date.now() - Date.parse(at)) / 60_000)
  if (minutes < 2) return "à l'instant"
  if (minutes < 60) return `il y a ${minutes} min`
  if (minutes < 48 * 60) return `il y a ${Math.floor(minutes / 60)} h`
  return `il y a ${Math.floor(minutes / 1440)} jours`
}

/** Dernière heure à laquelle la radio était à cette position. */
export const lastAt = (p: Position) => p.seen ?? p.at

/** D'où vient une position, si ce n'est pas du GPS. */
export const origin = (p: Position) => p.source === 'google' ? ', d\'après Google Maps' : p.source === 'wifi' ? ', d\'après les Wi-Fi' : ''

/** Dessine les zones sur une carte, avec leur nom. */
export function drawZones(layer: L.LayerGroup, zones: Zone[]) {
  for (const z of zones) {
    const name = document.createElement('span') // un élément, pas du HTML : le nom est saisi à la main
    name.textContent = z.name
    L.polygon(z.points, { className: `area ${z.kind}`, interactive: false }).addTo(layer)
      .bindTooltip(name, { permanent: true, pane: 'names', direction: 'center', className: `area-name ${z.kind}` })
  }
}

type Props = {
  /** Clé de la carte Google ; absente : OpenStreetMap. */
  googleKey?: string
  /** Une radio, même cachée, a une position donnée par Google : sans cela, la carte Google ne sert pas. */
  google: boolean
  devices: Device[]
  zones: Zone[]
  pois: POI[]
  /** Ajout d'un point d'intérêt : le prochain clic sur la carte le place. */
  onPick?: (lat: number, lon: number) => void
  /** Ouvre le rejeu des trajets. */
  onReplay: () => void
  /** Radios en détresse. */
  sos: Set<string>
  /** Radio à montrer ; un nouvel objet recentre la carte. */
  focus: { id: string } | null
  /** Coins de la zone en cours de dessin. */
  draft?: [number, number][]
  /** Zone à cadrer ; un nouvel objet recadre la carte. */
  frame?: { points: [number, number][] } | null
}

/** Points d'intérêt : un losange et leur nom. */
export function drawPOIs(layer: L.LayerGroup, pois: POI[]) {
  for (const p of pois) {
    const name = document.createElement('span')
    name.textContent = p.name
    L.marker([p.lat, p.lon], { icon: L.divIcon({ className: 'poi-marker', html: '<i class="poi-pin"></i>', iconSize: [14, 14] }), interactive: false, keyboard: false })
      .bindTooltip(name, { permanent: true, pane: 'names', direction: 'right', offset: [8, 0], className: 'poi-name' }).addTo(layer)
  }
}

type Placed = Device & { position: Position }
/** Icône posée sur la carte : une radio, ou un groupe de radios superposées. */
type Pin = { marker: L.Marker; look: string; members: Placed[] }

const SLOT = 34 // pixels entre deux icônes au même endroit
const LISTED = 12 // radios nommées dans la bulle d'un groupe

const kindOf = (d: Placed, sos: Set<string>) =>
  sos.has(d.id) ? 'sos' : d.online && Date.now() - Date.parse(lastAt(d.position)) < STALE_MS ? 'fresh' : 'stale'

const describe = (d: Placed) => `${nameOf(d)}, ${ago(lastAt(d.position))}${origin(d.position)}`

/** Rond qui prend la couleur de l'état, avec l'usage de la radio ou le nombre de radios. */
const pinIcon = (kind: string, inside: string, group: boolean, slot: number) => {
  const size = kind === 'sos' ? 38 : group ? 36 : 30
  return L.divIcon({
    className: `radio-pin ${kind}${group ? ' group' : ''}`, html: inside,
    iconSize: [size, size], iconAnchor: [size / 2 - SLOT * slot, size / 2],
  })
}

/** Texte de la bulle : des éléments, pas du HTML, car les noms sont saisis à la main. */
function bubble(members: Placed[], sos: Set<string>) {
  const box = document.createElement('div')
  if (members.length === 1) {
    box.textContent = describe(members[0]!)
    return box
  }
  const title = document.createElement('b')
  title.textContent = `${members.length} radios`
  const list = document.createElement('ul')
  for (const d of members.slice(0, LISTED)) {
    const line = document.createElement('li')
    line.className = kindOf(d, sos)
    line.textContent = describe(d)
    list.append(line)
  }
  box.append(title, list)
  if (members.length > LISTED) box.append(`et ${members.length - LISTED} de plus`)
  return box
}

/** Carte des dernières positions connues. */
export function Map({ googleKey: mapKey, google, devices, zones, pois, onPick, sos, focus, onReplay, draft, frame }: Props) {
  const box = useRef<HTMLDivElement>(null)
  const googleKey = useGoogleKey(mapKey, google)
  const { map, layer, ground } = useMap(box, googleKey)
  const framed = useRef(false)
  const centered = useRef<{ focus: Props['focus']; google: boolean } | null>(null)
  // Les radios gardent leur point d'une mise à jour à l'autre, sinon la bulle ouverte au survol se fermerait.
  const pins = useRef<Record<string, Pin>>({})
  // Icône dont la bulle reste ouverte sans survol, jusqu'à un appui ailleurs : il n'y a pas de survol sur un écran tactile.
  const [held, setHeld] = useState('')
  const [fan, setFan] = useState<string[]>([]) // radios d'un groupe écartées en éventail
  const holding = useRef(held)
  holding.current = held
  const [zoom, setZoom] = useState(0) // les groupes dépendent du zoom
  const placed: Placed[] = devices.flatMap(d => {
    const position = visible(d.position, ground)
    return position ? [{ ...d, position }] : []
  })

  const showAll = () => fit(placed.map(d => d.position))
  const fit = (list: Position[], animate = true) => {
    if (list.length > 0) map.current?.fitBounds(L.latLngBounds(list.map(p => [p.lat, p.lon])).pad(0.2), { maxZoom: 16, animate })
  }

  useEffect(() => {
    pins.current = {} // la carte vient d'être refaite
    map.current!.on('click', e => { if (!(e.originalEvent.target as Element).closest('.radio-pin')) { setHeld(''); setFan([]) } })
    map.current!.on('zoomend', () => {
      setZoom(map.current!.getZoom())
      setFan([]) // les groupes ont changé
    })
    map.current!.on('click', e => pick.current?.(e.latlng.lat, e.latlng.lng))
  }, [googleKey])
  const pick = useRef(onPick)
  pick.current = onPick
  useEffect(() => { box.current!.classList.toggle('drawing', !!onPick) }, [onPick])

  useEffect(() => {
    layer.current!.clearLayers()
    drawZones(layer.current!, zones)
    drawPOIs(layer.current!, pois)
    const m = map.current!
    const pixel = (z: number) => (d: Placed) => m.project([d.position.lat, d.position.lon], z)
    const spots = gather(placed, pixel(m.getZoom()), [d => sos.has(d.id), d => d.id === held && !fan.includes(d.id)])
    const keyOf = (members: Placed[]) => (members.length > 1 ? '+' : '') + members[0]!.id
    // Ce qui se dessine : les radios seules, les groupes, et les radios du groupe ouvert en éventail autour de lui.
    const drawn = spots.flatMap(({ members, slot }) => {
      const p = members[0]!.position
      const spot = { members, slot, at: L.latLng(p.lat, p.lon), open: false, from: null as L.LatLng | null }
      if (members.length === 1 || !members.some(d => d.id === fan[0])) return [spot]
      const center = m.project(spot.at).add([SLOT * slot, 0])
      const around = fanOut(members.length, slot > 0).map(o => m.unproject(center.add([o.x, o.y])))
      return [{ ...spot, open: true }, ...members.map((d, i) => ({ members: [d], slot: 0, at: around[i]!, open: false, from: m.unproject(center) }))]
    })
    const keys = new Set(drawn.map(s => keyOf(s.members)))
    for (const [key, { marker }] of Object.entries(pins.current)) {
      if (keys.has(key)) continue
      marker.remove()
      delete pins.current[key]
    }
    for (const { members, slot, at, open, from } of drawn) {
      const d = members[0]!, key = keyOf(members), group = members.length > 1
      const kinds = members.map(d => kindOf(d, sos))
      const kind = kinds.find(k => k !== 'stale') ?? 'stale' // un groupe est vert dès qu'une de ses radios l'est
      // Dans un groupe, seul le plus grand cercle : superposés, ils cacheraient la carte.
      const vague = members.reduce((a, b) => b.position.accuracy > a.position.accuracy ? b : a).position
      if (from) { // relie la radio écartée à son groupe
        L.polyline([from, at], { className: 'fan', interactive: false }).addTo(layer.current!)
      } else if (kind === 'sos' || vague.accuracy > 30) {
        L.circle([vague.lat, vague.lon], { radius: vague.accuracy, className: `zone ${kind}`, interactive: false }).addTo(layer.current!)
      }
      const inside = group ? String(members.length) : usageSvg(d.usage)
      const look = `${kind} ${slot} ${open} ${!!from} ${inside}`
      let pin = pins.current[key]
      if (!pin) {
        // bubblingMouseEvents : pendant le dessin d'une zone, un clic sur une radio place aussi un coin.
        const marker = L.marker(at, { icon: pinIcon(kind, inside, group, slot), riseOnHover: true, bubblingMouseEvents: true }).addTo(m)
        marker.on('click', () => {
          const inGroup = pins.current[key]!.members
          if (inGroup.length === 1) return setHeld(key)
          if (pick.current) return
          const deepest = Math.min(m.getMaxZoom(), 20) // sans fond, la carte n'a pas de limite
          if (gather(inGroup, pixel(deepest)).length > 1) {
            m.fitBounds(L.latLngBounds(inGroup.map(d => [d.position.lat, d.position.lon])).pad(0.3), { maxZoom: deepest })
          } else { // au même endroit, le zoom ne les séparera pas
            setHeld('')
            setFan(f => inGroup.some(d => d.id === f[0]) ? [] : inGroup.map(d => d.id))
          }
        })
        // Un appui peut être suivi d'un mouseout, qui ferme la bulle.
        marker.on('mouseout', () => setTimeout(() => { if (holding.current === key) marker.openTooltip() }))
        pin = pins.current[key] = { marker, look: '', members }
      }
      pin.members = members
      const { marker } = pin
      const label = bubble(members, sos)
      marker.setLatLng(at)
      if (pin.look !== look) {
        pin.look = look
        const wasOpen = marker.getTooltip()?.isOpen()
        marker.unbindTooltip().setIcon(pinIcon(kind, inside, group, slot)).setZIndexOffset(kind === 'sos' ? 20_000 : open || from ? 10_000 : 1000)
        // Le texte d'une radio en détresse reste affiché ; les autres se lisent au survol, au clavier ou d'un appui.
        // La bulle d'un groupe ouvert est cachée : elle couvrirait l'éventail.
        // Deux détresses au même endroit : un texte au-dessus, l'autre en dessous.
        const below = kind === 'sos' && slot % 2 === 1
        const away = kind === 'sos' ? 18 : group ? 17 : 14
        marker.bindTooltip(label, { permanent: kind === 'sos', direction: below ? 'bottom' : 'top', offset: [SLOT * slot, below ? away : -away], className: open ? 'folded' : kind })
        if (wasOpen) marker.openTooltip()
      } else marker.setTooltipContent(label)
      marker.getElement()?.setAttribute('aria-label', group ? `${members.length} radios : ${members.map(nameOf).join(', ')}` : describe(d))
    }
    if (draft && draft.length > 0) {
      L.polygon(draft, { className: 'area draft', interactive: false }).addTo(layer.current!)
      for (const p of draft) L.circleMarker(p, { radius: 4, className: 'vertex', interactive: false }).addTo(layer.current!)
    }
    // Cadrée avant de charger le fond Google, positions de Google comprises : ses images sont payantes.
    const known = ground === 'wait' ? devices.flatMap(d => d.position ?? []) : placed.map(d => d.position)
    if (!framed.current && known.length > 0) {
      framed.current = true
      if (!focus) fit(known, false) // sans animation : elle chargerait aussi les images du départ
    }
  }, [devices, zones, pois, sos, draft, ground, googleKey, zoom, held, fan])

  useEffect(() => { // après le dessin : la radio choisie vient peut-être de sortir d'un groupe
    for (const [key, { marker }] of Object.entries(pins.current)) {
      if (key === held) marker.openTooltip()
      else if (!marker.getTooltip()?.options.permanent) marker.closeTooltip()
    }
  }, [held])

  useEffect(() => {
    if (frame && frame.points.length > 0) map.current!.fitBounds(L.latLngBounds(frame.points).pad(0.3), { maxZoom: 18 })
  }, [frame])

  useEffect(() => {
    const last = focus && devices.find(d => d.id === focus.id)?.position
    const p = last && (ground === 'wait' ? last : visible(last, ground))
    if (!p) return
    // Si seul le fond a changé, la vue reste, sauf si elle montrait une position de Google désormais cachée.
    if (centered.current?.focus === focus && !(centered.current?.google && ground === 'osm')) return
    centered.current = { focus, google: p.source === 'google' }
    map.current!.setView([p.lat, p.lon], p.accuracy > 200 ? 14 : 17, ground === 'wait' ? { animate: false } : {})
    setFan([])
    setHeld(focus!.id)
  }, [focus, ground])

  const secret = ground === 'osm' ? devices.filter(d => d.position && !shown(d.position, ground)) : []
  const older = secret.filter(d => d.position!.backup), absent = secret.filter(d => !d.position!.backup)
  const names = (list: Device[]) => list.map(nameOf).join(', ')
  const missing = devices.filter(d => !d.position).length
  return (
    <>
      <div className="map" ref={box} aria-label="Carte des radios" />
      <p className="note map-note">
        <button onClick={showAll} disabled={placed.length === 0}>Tout voir</button>
        <button onClick={onReplay}>Rejouer un trajet</button>
        {missing > 0 && `${missing} ${missing > 1 ? 'radios sans position connue' : 'radio sans position connue'}.`}
        {googleKey && ground === 'osm' && ' Carte Google indisponible.'}
        {secret.length > 0 && ' La dernière position donnée par Google ne peut être montrée que sur sa carte.'}
        {older.length > 0 && ` À leur position précédente : ${names(older)}.`}
        {absent.length > 0 && ` Sans point : ${names(absent)}.`}
      </p>
    </>
  )
}

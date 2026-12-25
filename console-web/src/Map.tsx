import { useEffect, useRef } from 'react'
import L from 'leaflet'
import type { Device, POI, Position, Zone } from './api'
import { shown, useMap, visible } from './ground'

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
      .bindTooltip(name, { permanent: true, direction: 'center', className: `area-name ${z.kind}` })
  }
}

type Props = {
  /** Clé de la carte Google ; absente : OpenStreetMap. */
  googleKey?: string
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
      .bindTooltip(name, { permanent: true, direction: 'right', offset: [8, 0], className: 'poi-name' }).addTo(layer)
  }
}

/** Carte des dernières positions connues. */
export function Map({ googleKey, devices, zones, pois, onPick, sos, focus, onReplay, draft, frame }: Props) {
  const box = useRef<HTMLDivElement>(null)
  const { map, layer, ground } = useMap(box, googleKey)
  const framed = useRef(false)
  const placed = devices.flatMap(d => {
    const position = visible(d.position, ground)
    return position ? [{ ...d, position }] : []
  })

  const showAll = () => {
    if (placed.length === 0) return
    map.current?.fitBounds(L.latLngBounds(placed.map(d => [d.position.lat, d.position.lon])).pad(0.2), { maxZoom: 16 })
  }

  useEffect(() => {
    framed.current = false
    map.current!.on('click', e => pick.current?.(e.latlng.lat, e.latlng.lng))
  }, [googleKey])
  const pick = useRef(onPick)
  pick.current = onPick
  useEffect(() => { box.current!.classList.toggle('drawing', !!onPick) }, [onPick])

  useEffect(() => {
    layer.current!.clearLayers()
    drawZones(layer.current!, zones)
    drawPOIs(layer.current!, pois)
    for (const d of placed) {
      const p = d.position
      const kind = sos.has(d.id) ? 'sos' : d.online && Date.now() - Date.parse(lastAt(p)) < STALE_MS ? 'fresh' : 'stale'
      const label = document.createElement('span') // un élément, pas du HTML : le nom est saisi à la main
      label.textContent = `${d.label}, ${ago(lastAt(p))}${origin(p)}`
      if (kind === 'sos' || p.accuracy > 30) {
        L.circle([p.lat, p.lon], { radius: p.accuracy, className: `zone ${kind}`, interactive: false }).addTo(layer.current!)
      }
      L.circleMarker([p.lat, p.lon], { radius: kind === 'sos' ? 11 : 8, className: `point ${kind}` })
        .bindTooltip(label, { permanent: true, direction: 'top', offset: [0, -8], className: kind })
        .addTo(layer.current!)
    }
    if (draft && draft.length > 0) {
      L.polygon(draft, { className: 'area draft', interactive: false }).addTo(layer.current!)
      for (const p of draft) L.circleMarker(p, { radius: 4, className: 'vertex', interactive: false }).addTo(layer.current!)
    }
    if (!framed.current && placed.length > 0 && ground !== 'wait') { // sinon, les positions de Google resteraient hors du cadre
      framed.current = true
      if (!focus) showAll()
    }
  }, [devices, zones, pois, sos, draft, ground, googleKey])

  useEffect(() => {
    if (frame && frame.points.length > 0) map.current!.fitBounds(L.latLngBounds(frame.points).pad(0.3), { maxZoom: 18 })
  }, [frame])

  useEffect(() => {
    const p = focus && visible(devices.find(d => d.id === focus.id)?.position, ground)
    if (p) map.current!.setView([p.lat, p.lon], p.accuracy > 200 ? 14 : 17)
  }, [focus, ground])

  const secret = ground === 'osm' ? devices.filter(d => d.position && !shown(d.position, ground)) : []
  const older = secret.filter(d => d.position!.backup), absent = secret.filter(d => !d.position!.backup)
  const names = (list: Device[]) => list.map(d => d.label).join(', ')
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

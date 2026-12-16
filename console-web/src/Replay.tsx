import { useEffect, useMemo, useRef, useState } from 'react'
import L from 'leaflet'
import { api, type Device, type TrackPoint } from './api'
import { baseMap } from './Map'
import { useAction } from './ui'

const SPEEDS = [10, 60, 300, 1800] // fois plus vite que la réalité
const TICK_MS = 100
const PRECISE = 100 // mètres : au-delà, le point ne dessine pas le trajet

const today = () => new Date().toLocaleDateString('sv') // AAAA-MM-JJ, à l'heure locale
const clock = (at: string | number) => new Date(at).toLocaleTimeString('fr-FR')

function meters(a: TrackPoint, b: TrackPoint) {
  const rad = Math.PI / 180
  const h = Math.sin((b.lat - a.lat) * rad / 2) ** 2 + Math.cos(a.lat * rad) * Math.cos(b.lat * rad) * Math.sin((b.lon - a.lon) * rad / 2) ** 2
  return 2 * 6371e3 * Math.asin(Math.sqrt(h))
}

function summary(points: TrackPoint[]) {
  const precise = points.filter(p => p.accuracy <= PRECISE)
  let distance = 0
  for (let i = 1; i < precise.length; i++) distance += meters(precise[i - 1]!, precise[i]!)
  const minutes = points.length > 1 ? Math.round((Date.parse(points.at(-1)!.at) - Date.parse(points[0]!.at)) / 60_000) : 0
  const fastest = Math.max(0, ...points.map(p => p.speed ?? 0))
  return { distance, minutes, fastest }
}

type Props = { devices: Device[]; /** Radio choisie à l'ouverture. */ device?: string; onClose: () => void }

/** Rejeu du trajet d'une radio sur une journée, avec la carte et une lecture accélérée. */
export function Replay({ devices, device: chosen, onClose }: Props) {
  const sorted = useMemo(() => [...devices].sort((a, b) => a.label.localeCompare(b.label, 'fr', { numeric: true })), [devices])
  const [device, setDevice] = useState(chosen ?? sorted[0]?.id ?? '')
  const [day, setDay] = useState(today)
  const [from, setFrom] = useState('00:00')
  const [to, setTo] = useState('23:59')
  const [points, setPoints] = useState<TrackPoint[] | null>(null)
  const [index, setIndex] = useState(0)
  const [speed, setSpeed] = useState(60)
  const [playing, setPlaying] = useState(false)
  const { busy, error, run } = useAction()

  const box = useRef<HTMLDivElement>(null)
  const map = useRef<L.Map | null>(null)
  const layer = useRef<L.LayerGroup | null>(null)
  const cursor = useRef<L.CircleMarker | null>(null)

  useEffect(() => {
    const m = baseMap(box.current!)
    map.current = m
    layer.current = L.layerGroup().addTo(m)
    return () => { m.remove() }
  }, [])

  const load = () => run(async () => {
    setPlaying(false)
    const found = await api.track(device, new Date(`${day}T${from}:00`), new Date(`${day}T${to}:59`))
    setPoints(found)
    setIndex(0)
  })

  useEffect(() => { // le trajet entier
    const group = layer.current!
    group.clearLayers()
    cursor.current = null
    if (!points || points.length === 0) return
    const line = points.filter(p => p.accuracy <= PRECISE).map(p => [p.lat, p.lon] as L.LatLngTuple)
    if (line.length > 1) L.polyline(line, { className: 'track', interactive: false }).addTo(group)
    const first = points[0]!, last = points.at(-1)!
    L.circleMarker([first.lat, first.lon], { radius: 7, className: 'point start' }).bindTooltip(`Départ, ${clock(first.at)}`).addTo(group)
    L.circleMarker([last.lat, last.lon], { radius: 7, className: 'point end' }).bindTooltip(`Arrivée, ${clock(last.at)}`).addTo(group)
    cursor.current = L.circleMarker([first.lat, first.lon], { radius: 9, className: 'point now' })
      .bindTooltip('', { permanent: true, direction: 'top', offset: [0, -8] }).addTo(group)
    map.current!.fitBounds(L.latLngBounds(points.map(p => [p.lat, p.lon])).pad(0.15), { maxZoom: 17 })
  }, [points])

  useEffect(() => { // la position lue
    const p = points?.[index]
    if (!p || !cursor.current) return
    cursor.current.setLatLng([p.lat, p.lon])
    cursor.current.setTooltipContent(`${clock(p.at)}${p.speed ? `, ${p.speed} km/h` : ''}`)
  }, [points, index])

  useEffect(() => { // lecture : l'horloge du rejeu avance de speed secondes par seconde
    if (!playing || !points) return
    let now = Date.parse(points[index]!.at)
    const timer = window.setInterval(() => {
      now += speed * TICK_MS
      setIndex(i => {
        let next = i
        while (next < points.length - 1 && Date.parse(points[next + 1]!.at) <= now) next++
        if (next === points.length - 1) setPlaying(false)
        return next
      })
    }, TICK_MS)
    return () => window.clearInterval(timer)
  }, [playing, speed, points]) // eslint-disable-line react-hooks/exhaustive-deps

  const facts = points && points.length > 0 ? summary(points) : null
  return (
    <section className="replay" aria-label="Rejeu d'un trajet">
      <form className="replay-form" onSubmit={e => { e.preventDefault(); load() }}>
        <label>Radio
          <select value={device} onChange={e => setDevice(e.target.value)} required>
            {sorted.map(d => <option key={d.id} value={d.id}>{d.label}</option>)}
          </select>
        </label>
        <label>Jour<input type="date" value={day} max={today()} required onChange={e => setDay(e.target.value)} /></label>
        <label>De<input type="time" value={from} required onChange={e => setFrom(e.target.value)} /></label>
        <label>À<input type="time" value={to} required onChange={e => setTo(e.target.value)} /></label>
        <button className="primary" disabled={busy || !device}>Afficher</button>
        <button type="button" onClick={onClose}>Revenir aux positions</button>
      </form>
      {error && <p className="error" role="alert">{error}</p>}
      {points && points.length === 0 && <p className="note">Aucune position enregistrée pour cette radio sur cette période.</p>}
      {facts && points && (
        <div className="replay-controls">
          <button className="primary" onClick={() => {
            if (index >= points.length - 1) setIndex(0)
            setPlaying(!playing)
          }}>{playing ? 'Pause' : 'Lecture'}</button>
          <input type="range" min={0} max={points.length - 1} value={index} aria-label="Moment du trajet"
            onChange={e => { setPlaying(false); setIndex(e.target.valueAsNumber) }} />
          <span className="replay-time">{clock(points[index]!.at)}</span>
          <label>Vitesse
            <select value={speed} onChange={e => setSpeed(Number(e.target.value))}>
              {SPEEDS.map(s => <option key={s} value={s}>× {s}</option>)}
            </select>
          </label>
          <span className="note">
            {(facts.distance / 1000).toLocaleString('fr-FR', { maximumFractionDigits: 1 })} km en {Math.floor(facts.minutes / 60)} h {String(facts.minutes % 60).padStart(2, '0')}
            {facts.fastest > 0 && `, ${facts.fastest} km/h au plus`}, {points.length} positions
          </span>
        </div>
      )}
      <div className="map" ref={box} aria-label="Carte du trajet" />
    </section>
  )
}

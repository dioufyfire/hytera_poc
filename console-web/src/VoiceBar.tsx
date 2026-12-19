import { useEffect, useRef, useState } from 'react'
import { Icon } from './Icons'
import type { Console } from './api'
import { app } from './app'
import { hushSiren } from './siren'
import { GroupVoice, IDLE, voiceSupported, type Target, type VoiceState } from './voice'

const END_MS = 3000 // le temps de lire pourquoi l'appel est fini
const FIELDS = 'input, textarea, select, summary, a, button, dialog'

type Props = { name: string; target: Target; console: Console; onStop: () => void }

/**
 * Écoute un groupe ou appelle une radio, et permet d'y parler, en tenant le bouton ou la barre d'espace.
 * Avec desk, attend sans rien montrer qu'une radio appelle la console, puis s'affiche le temps de l'appel.
 */
export function VoiceBar({ name, target, console: settings, onStop }: Props) {
  const [state, setState] = useState(IDLE)
  const voice = useRef<GroupVoice | null>(null)
  const supported = voiceSupported()
  const key = JSON.stringify(target)
  const desk = 'desk' in target
  const shown = !desk || state.call !== null

  useEffect(() => {
    if (!supported) return
    setState(IDLE)
    const v = new GroupVoice(JSON.parse(key) as Target, setState)
    voice.current = v
    return () => v.close()
  }, [key, settings.label, settings.priority, supported]) // le nom et la priorité sont lus à la connexion

  useEffect(() => { // l'app superviseur garde la voix hors de l'écran si l'utilisateur l'a choisi
    if (!shown) return
    app?.voice(true)
    return () => app?.voice(false)
  }, [shown])

  useEffect(() => { // ouverte sans clic, la console en attente ne pourrait pas sonner
    if (!desk) return
    const resume = () => voice.current?.resume()
    addEventListener('click', resume)
    addEventListener('keydown', resume)
    return () => {
      removeEventListener('click', resume)
      removeEventListener('keydown', resume)
    }
  }, [desk])

  const active = useRef(shown)
  active.current = shown

  const stop = useRef(onStop)
  stop.current = onStop
  useEffect(() => {
    if (!state.ended) return
    const timer = setTimeout(() => stop.current(), END_MS)
    return () => clearTimeout(timer)
  }, [state.ended])

  useEffect(() => {
    const press = (e: KeyboardEvent) => {
      const target = e.target as Element
      if (e.code !== 'Space' || document.querySelector('dialog[open]')) return
      if (target.closest(FIELDS) && !target.closest('.talk')) return
      if (!active.current) return
      e.preventDefault()
      if (!e.repeat) voice.current?.press()
    }
    const release = (e: KeyboardEvent) => {
      if (e.code === 'Space') voice.current?.release()
    }
    const leave = () => { voice.current?.release() } // le relâchement ne serait pas vu par la page
    addEventListener('keydown', press)
    addEventListener('keyup', release)
    addEventListener('blur', leave)
    return () => {
      removeEventListener('keydown', press)
      removeEventListener('keyup', release)
      removeEventListener('blur', leave)
    }
  }, [])

  // La sirène d'un SOS se tait pendant qu'on parle ou qu'on écoute quelqu'un.
  const busy = state.talk !== 'none' || state.speaker !== null
  useEffect(() => {
    hushSiren(busy)
    return () => hushSiren(false)
  }, [busy])

  if (!shown) return null
  return (
    <section className={`voice ${state.talk === 'talking' ? 'on-air' : ''}`} aria-label="Voix">
      <div>
        <b>{state.call ? `Appel privé avec ${state.call}` : 'call' in target ? `Appel de ${name}` : name}</b>
        <span role="status">{status(state, supported, 'call' in target, 'all' in target)}</span>
      </div>
      {/* Bouton rond : son texte ne change pas, il ne bouge donc pas sous le doigt. L'état se lit à sa bordure et au-dessus. */}
      <button className={`talk ${state.talk}`} disabled={!state.connected} aria-label="Tenir pour parler" data-tip="Tenir pour parler"
        onPointerDown={e => {
          if (e.button !== 0) return
          e.currentTarget.setPointerCapture(e.pointerId)
          voice.current?.press()
        }}
        onPointerUp={() => voice.current?.release()}
        onPointerCancel={() => voice.current?.release()}
        onContextMenu={e => e.preventDefault()}
        onSelect={e => e.preventDefault()}
        onTouchStart={() => getSelection()?.removeAllRanges()}>
        <Icon name="mic" />
      </button>
      {state.call ? <button onClick={() => voice.current?.hangUp()}>Raccrocher</button>
        : <button onClick={onStop}>{'call' in target || 'all' in target ? 'Fermer' : "Arrêter l'écoute"}</button>}
    </section>
  )
}

function status(s: VoiceState, supported: boolean, calling: boolean, all: boolean) {
  if (!supported) return 'Ce navigateur ne gère pas la voix. Utilisez Chrome ou Edge à jour.'
  if (s.ended) return s.problem
  if (!s.connected) return calling ? 'Appel en cours' : 'Connexion'
  if (s.talk === 'talking') return s.call ? `${s.call} vous entend` : all ? 'Toutes les radios vous entendent' : 'Le groupe vous entend'
  if (all) return s.problem || "Tenez le bouton ou la barre d'espace pour parler à toutes les radios, sauf en appel privé ou en SOS."
  if (s.speaker) return `${s.speaker} parle`
  if (s.call) return s.problem || "Tenez le bouton ou la barre d'espace pour parler."
  return s.problem || "À l'écoute. Tenez le bouton ou la barre d'espace pour parler."
}

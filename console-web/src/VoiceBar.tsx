import { useEffect, useRef, useState } from 'react'
import type { Console, Group } from './api'
import { hushSiren } from './siren'
import { GroupVoice, voiceSupported, type VoiceState } from './voice'

const IDLE: VoiceState = { connected: false, speaker: null, talk: 'none', problem: '' }
const FIELDS = 'input, textarea, select, summary, a, button, dialog'

type Props = { group: Group; console: Console; onStop: () => void }

/** Écoute un groupe et permet d'y parler, en tenant le bouton ou la barre d'espace. */
export function VoiceBar({ group, console: settings, onStop }: Props) {
  const [state, setState] = useState(IDLE)
  const voice = useRef<GroupVoice | null>(null)
  const supported = voiceSupported()

  useEffect(() => {
    if (!supported) return
    setState(IDLE)
    const v = new GroupVoice(group.id, setState)
    voice.current = v
    return () => v.close()
  }, [group.id, settings.label, settings.priority, supported]) // le nom et la priorité sont lus à la connexion

  useEffect(() => {
    const press = (e: KeyboardEvent) => {
      const target = e.target as Element
      if (e.code !== 'Space' || document.querySelector('dialog[open]')) return
      if (target.closest(FIELDS) && !target.closest('.talk')) return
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

  return (
    <section className={`voice ${state.talk === 'talking' ? 'on-air' : ''}`} aria-label="Voix">
      <div>
        <b>{group.name}</b>
        <span role="status">{status(state, supported)}</span>
      </div>
      <button className="talk" disabled={!state.connected}
        onPointerDown={e => {
          if (e.button !== 0) return
          e.currentTarget.setPointerCapture(e.pointerId)
          voice.current?.press()
        }}
        onPointerUp={() => voice.current?.release()}
        onPointerCancel={() => voice.current?.release()}
        onContextMenu={e => e.preventDefault()}>
        {state.talk === 'none' ? 'Tenir pour parler' : state.talk === 'waiting' ? 'Attendez le bip' : 'Parlez'}
      </button>
      <button onClick={onStop}>Arrêter l'écoute</button>
    </section>
  )
}

function status(s: VoiceState, supported: boolean) {
  if (!supported) return 'Ce navigateur ne gère pas la voix. Utilisez Chrome ou Edge à jour.'
  if (!s.connected) return 'Connexion'
  if (s.talk === 'talking') return 'Le groupe vous entend'
  if (s.speaker) return `${s.speaker} parle`
  return s.problem || "À l'écoute. Tenez le bouton ou la barre d'espace pour parler."
}

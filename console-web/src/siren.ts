// Sirène des alertes SOS, fabriquée par le navigateur : aucun fichier son, et elle continue quand
// l'onglet est en arrière-plan.

let context: AudioContext | null = null
let siren: { stop: () => void; volume: GainNode } | null = null
let hushed = false
const VOLUME = 0.15

/** Le navigateur n'autorise le son qu'après un clic ou une touche dans la page. */
export const soundReady = () => context?.state === 'running'

export async function unlockSound() {
  context ??= new AudioContext()
  if (context.state !== 'running') await context.resume()
}

/** Coupe le son de la sirène sans l'arrêter, le temps d'une conversation. */
export function hushSiren(on: boolean) {
  hushed = on
  if (siren) siren.volume.gain.value = on ? 0 : VOLUME
}

/** Deux notes courtes, pour une alerte automatique : moins pressant que la sirène. */
export function chime() {
  if (!context || context.state !== 'running') return
  const start = context.currentTime
  for (const [i, frequency] of [660, 880].entries()) {
    const tone = new OscillatorNode(context, { type: 'sine', frequency })
    const volume = new GainNode(context, { gain: VOLUME })
    tone.connect(volume).connect(context.destination)
    tone.start(start + i * 0.18)
    tone.stop(start + i * 0.18 + 0.15)
  }
}

export function setSiren(on: boolean) {
  if (!on) {
    siren?.stop()
    siren = null
    return
  }
  if (siren || !context) return
  const tone = new OscillatorNode(context, { type: 'square', frequency: 900 })
  const sweep = new OscillatorNode(context, { type: 'square', frequency: 2 })
  const depth = new GainNode(context, { gain: 250 })
  const volume = new GainNode(context, { gain: hushed ? 0 : VOLUME })
  sweep.connect(depth).connect(tone.frequency) // alterne entre 650 et 1150 Hz
  tone.connect(volume).connect(context.destination)
  tone.start()
  sweep.start()
  siren = {
    volume,
    stop: () => {
      tone.stop()
      sweep.stop()
      volume.disconnect()
    },
  }
}

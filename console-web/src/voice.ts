// Voix d'un groupe ou d'un appel privé dans le navigateur : écoute, et prise de parole avec les règles des radios.
// Le protocole est décrit dans docs/PROTOCOLE.md ; ici tout passe par la WebSocket.
import capture from './capture.worklet.js?url&no-inline'

const RATE = 48000
const FRAME_US = 60_000 // comme les radios
const BITRATE = 24_000
const HEADER = 11 // octets avant l'Opus dans une trame
const RESERVE_S = 0.2 // réserve contre les irrégularités du réseau
const MAX_DELAY_S = 1
const RETRY_MS = 2000
const RING_MS = 5000

/** Ce que l'écran montre. */
export type VoiceState = {
  connected: boolean
  speaker: string | null
  /** Correspondant de l'appel privé en cours. */
  call: string | null
  /** L'appel demandé par la console est fini, ou n'a pas abouti. */
  ended: boolean
  talk: 'none' | 'waiting' | 'talking'
  /** Dernier refus ou problème, à afficher. */
  problem: string
}

/** Ce qu'on rejoint : un groupe, ou une radio à appeler. */
/** all : annonce générale, la parole est donnée dans tous les groupes à la fois. */
/** desk : console ouverte, qui attend qu'une radio l'appelle. */
export type Target = { group: number } | { call: string } | { all: 1 } | { desk: 1 }

type Message = { type: string; group?: number; caller?: boolean; speaker?: { label: string }; reason?: string }

export const IDLE: VoiceState = { connected: false, speaker: null, call: null, ended: false, talk: 'none', problem: '' }

export const voiceSupported = () =>
  'AudioDecoder' in window && 'AudioEncoder' in window && 'AudioWorkletNode' in window && !!navigator.mediaDevices

/** Liaison avec un groupe ou une radio, jusqu'à close(). À créer pendant un clic, sinon le son reste bloqué. */
export class GroupVoice {
  private state: VoiceState = { ...IDLE }
  private channel = 0
  private context = new AudioContext({ sampleRate: RATE, latencyHint: 'interactive' })
  private worklet = this.context.audioWorklet.addModule(capture)
  private socket!: WebSocket
  private timer = 0
  private ringing = 0
  private closed = false
  private talker: Talker | null = null
  private decoder: AudioDecoder | null = null
  private playAt = 0

  constructor(private target: Target, private onChange: (state: VoiceState) => void) {
    this.worklet.catch(() => {}) // signalé au moment de parler
    this.context.resume().catch(() => {})
    this.connect()
  }

  close() {
    this.closed = true
    if (this.context.state === 'closed') return
    clearTimeout(this.timer)
    clearInterval(this.ringing)
    this.talker?.cancel()
    this.talker = null
    this.socket.close()
    if (this.decoder && this.decoder.state !== 'closed') this.decoder.close()
    this.context.close()
  }

  /** Débloque le son, après un clic ou une touche, pour une liaison ouverte sans clic. */
  resume() {
    if (!this.closed && this.context.state === 'suspended') this.context.resume().catch(() => {})
  }

  /** Ouvre le micro, puis demande la parole : le groupe n'est pas bloqué si le micro est refusé. */
  press() {
    if (this.talker || !this.state.connected) return
    clearInterval(this.ringing)
    const talker = new Talker(this.context, this.worklet, this.channel, {
      opened: () => this.send('floor_request'),
      packet: data => { if (this.socket.readyState === WebSocket.OPEN) this.socket.send(data) },
    })
    this.talker = talker
    this.set({ talk: 'waiting', problem: '' })
    talker.ready.then(
      () => { if (this.talker === talker) this.set({ talk: 'talking' }) },
      (e: unknown) => {
        if (this.talker !== talker) return
        this.drop(e instanceof DOMException && e.name === 'NotAllowedError'
          ? 'Le navigateur bloque le micro. Autorisez-le pour ce site.'
          : 'Micro indisponible.')
        this.send('floor_release')
      },
    )
  }

  /** Rend la parole, après avoir envoyé la fin du dernier mot. */
  async release() {
    const talker = this.talker
    if (!talker) return
    this.talker = null
    this.set({ talk: 'none' })
    await talker.finish()
    if (!this.talker) this.send('floor_release') // sinon : déjà redemandée
  }

  hangUp() {
    this.send('call_end')
  }

  private connect() {
    const url = new URL('/api/voice', location.href)
    for (const [key, value] of Object.entries(this.target)) url.searchParams.set(key, String(value))
    url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:'
    const socket = new WebSocket(url)
    socket.binaryType = 'arraybuffer'
    if ('all' in this.target || 'desk' in this.target) socket.onopen = () => this.set({ connected: true }) // aucun groupe à rejoindre
    socket.onmessage = e => {
      if (typeof e.data === 'string') this.control(JSON.parse(e.data))
      else this.hear(e.data)
    }
    socket.onclose = () => {
      if (this.closed) return
      this.talker?.cancel()
      this.talker = null
      clearInterval(this.ringing)
      if ('call' in this.target) return this.end('Appel interrompu.') // on ne rappelle pas tout seul
      this.set({ connected: false, speaker: null, call: null, talk: 'none' })
      this.timer = window.setTimeout(() => this.connect(), RETRY_MS)
    }
    this.socket = socket
  }

  private control(m: Message) {
    switch (m.type) {
      case 'joined':
        this.channel = m.group ?? 0
        this.set({ connected: true, speaker: m.speaker?.label ?? null, call: null })
        break
      case 'call_started':
        this.talker?.cancel()
        this.talker = null
        this.channel = m.group ?? 0
        this.set({ connected: true, speaker: null, call: m.speaker?.label ?? 'Inconnu', talk: 'none', problem: '' })
        this.ring()
        if (!m.caller) this.ringing = window.setInterval(() => this.ring(), RING_MS) // jusqu'à la réponse
        break
      case 'call_ended':
        clearInterval(this.ringing)
        this.talker?.cancel()
        this.talker = null
        this.set({ speaker: null, call: null, talk: 'none', problem: 'Appel terminé.' })
        if ('call' in this.target) this.end('Appel terminé.')
        break
      case 'call_failed':
        this.end(m.reason === 'busy' ? 'Cette radio est occupée.' : 'Cette radio est hors ligne.')
        break
      case 'floor_granted':
        this.talker?.grant()
        break
      case 'floor_denied':
        this.drop(`${m.speaker?.label ?? 'Une radio'} parle déjà.`)
        break
      case 'floor_revoked':
        this.drop(m.reason === 'priority' ? 'Parole reprise par une radio prioritaire.' : 'Parole retirée : message trop long, ou micro muet.')
        break
      case 'floor_taken':
        this.playAt = 0
        this.set({ speaker: m.speaker?.label ?? 'Inconnu' })
        break
      case 'floor_idle':
        this.set({ speaker: null })
        break
    }
  }

  private ring() {
    if (this.state.speaker === null) beep(this.context, 900).then(() => beep(this.context, 1300))
  }

  private end(problem: string) {
    this.set({ connected: false, speaker: null, call: null, talk: 'none', ended: true, problem })
    this.closed = true
    this.socket.close()
  }

  private drop(problem: string) {
    if (!this.talker) return
    this.talker.cancel()
    this.talker = null
    this.set({ talk: 'none', problem })
  }

  private hear(data: ArrayBuffer) {
    if (data.byteLength <= HEADER) return
    if (!this.decoder || this.decoder.state === 'closed') {
      this.decoder = new AudioDecoder({ output: pcm => this.play(pcm), error: e => console.error('décodage', e) })
      this.decoder.configure({ codec: 'opus', sampleRate: RATE, numberOfChannels: 1 })
    }
    this.decoder.decode(new EncodedAudioChunk({ type: 'key', timestamp: 0, data: new Uint8Array(data, HEADER) }))
  }

  private play(pcm: AudioData) {
    const buffer = this.context.createBuffer(1, pcm.numberOfFrames, pcm.sampleRate)
    pcm.copyTo(buffer.getChannelData(0), { planeIndex: 0, format: 'f32-planar' })
    pcm.close()
    const now = this.context.currentTime
    if (this.playAt < now) this.playAt = now + RESERVE_S // début du message, ou réserve vide
    if (this.playAt > now + MAX_DELAY_S) return // trop de retard accumulé : on en saute un peu
    const node = new AudioBufferSourceNode(this.context, { buffer })
    node.connect(this.context.destination)
    node.start(this.playAt)
    this.playAt += buffer.duration
  }

  private send(type: string) {
    if (this.socket.readyState === WebSocket.OPEN) this.socket.send(JSON.stringify({ type }))
  }

  private set(change: Partial<VoiceState>) {
    this.state = { ...this.state, ...change }
    if (!this.closed) this.onChange(this.state)
  }
}

/** Une prise de parole : micro, bip quand la parole est accordée, puis encodage. */
class Talker {
  /** Tenue quand on peut parler ; échoue si le micro ne s'ouvre pas. */
  readonly ready: Promise<void>
  private grant_!: () => void
  private granted = new Promise<void>(resolve => { this.grant_ = resolve })
  private over = false
  private stream: MediaStream | null = null
  private nodes: AudioNode[] = []
  private encoder: AudioEncoder | null = null
  private seq = 0
  private time = 0

  constructor(
    private context: AudioContext, private worklet: Promise<void>, private group: number,
    private on: { opened: () => void; packet: (data: ArrayBuffer) => void },
  ) {
    this.ready = this.open()
  }

  grant() {
    this.grant_()
  }

  /** Arrête tout de suite, sans envoyer la suite. */
  cancel() {
    this.over = true
    this.stream?.getTracks().forEach(t => t.stop())
    this.nodes.forEach(n => n.disconnect())
    if (this.encoder && this.encoder.state !== 'closed') this.encoder.close()
  }

  /** Arrête après avoir envoyé ce qui est déjà enregistré. */
  async finish() {
    this.over = true
    this.nodes.forEach(n => n.disconnect())
    if (this.encoder?.state === 'configured') await this.encoder.flush().catch(() => {})
    this.cancel()
  }

  private async open() {
    const stream = await navigator.mediaDevices.getUserMedia({
      audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true, autoGainControl: true },
    })
    this.stream = stream
    if (this.over) return this.cancel() // relâché pendant l'ouverture du micro
    await this.worklet
    if (this.over) return this.cancel()
    this.on.opened()
    await this.granted
    await beep(this.context, 1200)
    if (this.over) return this.cancel()

    const encoder = new AudioEncoder({ output: chunk => this.packet(chunk), error: e => console.error('encodage', e) })
    encoder.configure({
      codec: 'opus', sampleRate: RATE, numberOfChannels: 1, bitrate: BITRATE,
      bitrateMode: 'constant', // 180 octets par trame : les radios en refusent plus de 400
      opus: { frameDuration: FRAME_US, application: 'voip', signal: 'voice', useinbandfec: true, packetlossperc: 5 },
    } as AudioEncoderConfig)
    this.encoder = encoder
    const source = new MediaStreamAudioSourceNode(this.context, { mediaStream: stream })
    const node = new AudioWorkletNode(this.context, 'capture', { numberOfOutputs: 0, channelCount: 1, channelCountMode: 'explicit' })
    node.port.onmessage = e => this.encode(e.data as Float32Array<ArrayBuffer>)
    source.connect(node)
    this.nodes = [source, node]
  }

  private encode(samples: Float32Array<ArrayBuffer>) {
    if (this.over || this.encoder?.state !== 'configured') return
    const pcm = new AudioData({
      format: 'f32-planar', sampleRate: RATE, numberOfChannels: 1, numberOfFrames: samples.length, timestamp: this.time, data: samples,
    })
    this.time += (samples.length / RATE) * 1e6
    this.encoder.encode(pcm)
    pcm.close()
  }

  private packet(chunk: EncodedAudioChunk) {
    const frame = new ArrayBuffer(HEADER + chunk.byteLength)
    const head = new DataView(frame)
    head.setUint8(0, 1) // voix
    head.setUint16(1, this.group)
    head.setUint32(7, this.seq++) // l'orateur, octets 3 à 6, est rempli par le serveur
    chunk.copyTo(new Uint8Array(frame, HEADER))
    this.on.packet(frame)
  }
}

/** Joue un bip court ; la promesse est tenue à la fin du son. */
function beep(context: AudioContext, frequency: number) {
  const at = context.currentTime
  const tone = new OscillatorNode(context, { frequency })
  const volume = new GainNode(context, { gain: 0 })
  volume.gain.linearRampToValueAtTime(0.2, at + 0.005)
  volume.gain.setValueAtTime(0.2, at + 0.085)
  volume.gain.linearRampToValueAtTime(0, at + 0.09)
  tone.connect(volume).connect(context.destination)
  tone.start(at)
  tone.stop(at + 0.09)
  return new Promise<void>(resolve => { tone.onended = () => resolve() })
}

import { useEffect, useRef, useState } from 'react'
import { api, type Device, type LogLine } from './api'
import { useAction } from './ui'

const REFRESH_MS = 2000
const KEPT = 5000 // comme le serveur
const SHOWN = 500
const LEVELS: Record<string, string> = { INFO: 'Info', WARN: 'Attention', ERROR: 'Erreur' }
const when = (at: string) => new Date(at).toLocaleString('fr', { dateStyle: 'short', timeStyle: 'medium' })
const fields = (l: LogLine) => l.fields.map(f => `${f.name}=${f.value}`).join('  ')

/** Journal du serveur en direct. Réservé aux administrateurs. */
export function Logs({ devices }: { devices: Device[] }) {
  const [lines, setLines] = useState<LogLine[] | null>(null)
  const [level, setLevel] = useState('')
  const [device, setDevice] = useState('')
  const [search, setSearch] = useState('')
  const [paused, setPaused] = useState(false)
  const last = useRef(0)
  const { error, run } = useAction()

  useEffect(() => {
    if (paused) return
    let timer = 0
    let current = true
    const loop = async () => {
      await run(async () => {
        const fresh = await api.logs(last.current)
        if (!current) return
        const restarted = fresh.length > 0 && fresh[0]!.id <= last.current
        if (fresh.length > 0) last.current = fresh.at(-1)!.id
        setLines(old => [...(restarted ? [] : old ?? []), ...fresh].slice(-KEPT))
      })
      if (current) timer = window.setTimeout(loop, REFRESH_MS)
    }
    loop()
    return () => { current = false; clearTimeout(timer) }
  }, [paused])

  const text = search.trim().toLowerCase()
  const found = (lines ?? []).filter(l =>
    (!level || (level === 'ERROR' ? l.level === 'ERROR' : l.level !== 'INFO')) &&
    (!device || l.fields.some(f => f.value === device)) &&
    (l.text + ' ' + fields(l)).toLowerCase().includes(text))

  const download = () => {
    const url = URL.createObjectURL(new Blob(found.map(l => `${l.at} ${l.level} ${l.text}  ${fields(l)}\n`), { type: 'text/plain' }))
    const link = document.createElement('a')
    link.href = url
    link.download = `pocpro-journal-${new Date().toISOString().slice(0, 16).replace(':', 'h')}.txt`
    link.click()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  }

  return (
    <section>
      <div className="filters">
        <label>
          Niveau
          <select value={level} onChange={e => setLevel(e.target.value)}>
            <option value="">Tout</option>
            <option value="WARN">Attention et erreurs</option>
            <option value="ERROR">Erreurs</option>
          </select>
        </label>
        <label>
          Radio
          <select value={device} onChange={e => setDevice(e.target.value)}>
            <option value="">Toutes</option>
            {devices.map(d => <option key={d.id} value={d.id}>{d.label}</option>)}
          </select>
        </label>
        <label>
          Contient
          <input type="search" value={search} onChange={e => setSearch(e.target.value)} />
        </label>
        <button aria-pressed={paused} onClick={() => setPaused(p => !p)}>{paused ? 'Reprendre' : 'Mettre en pause'}</button>
        <button onClick={download} disabled={found.length === 0}>Télécharger</button>
      </div>
      <p className="note">
        {paused ? 'En pause.' : 'En direct.'} Les {KEPT} dernières lignes depuis le démarrage du serveur
        {found.length > SHOWN && `, dont ${SHOWN} affichées sur ${found.length}`}.
        {' '}Fonctionnement technique seulement : les connexions, écoutes et modifications sont dans l'onglet Accès.
      </p>
      {error && <p className="error" role="alert">{error}</p>}
      {!lines ? !error && <p className="empty">Chargement</p> : found.length === 0 ? <p className="empty">Aucune ligne ne correspond.</p> : (
        <div className="scroll">
          <table className="logs">
            <thead><tr><th>Date</th><th>Niveau</th><th>Événement</th><th>Détails</th></tr></thead>
            <tbody>
              {found.slice(-SHOWN).reverse().map(l => (
                <tr key={l.id}>
                  <td>{when(l.at)}</td>
                  <td className={l.level === 'INFO' ? undefined : 'warning'}>{LEVELS[l.level] ?? l.level}</td>
                  <td>{l.text}</td>
                  <td>{fields(l)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}

import { useEffect, useState } from 'react'
import { api, type AppStatus, type Device } from './api'
import { useAction } from './ui'

const REFRESH_MS = 5000
const STATES: Record<string, string> = {
  download: 'Téléchargement',
  install: 'Installation',
  confirm: 'À confirmer sur la radio',
  failed: 'Échec',
}
const when = (at: string) => new Date(at).toLocaleString('fr', { dateStyle: 'short', timeStyle: 'short' })
const megabytes = (n: number) => `${(n / 1e6).toLocaleString('fr', { maximumFractionDigits: 1 })} Mo`

/** Version de l'application des radios : publication et suivi. Réservé aux administrateurs. */
export function AppUpdates({ devices }: { devices: Device[] }) {
  const [status, setStatus] = useState<AppStatus | null>(null)
  const [file, setFile] = useState<File | null>(null)
  const [only, setOnly] = useState<string[] | null>(null) // null : toutes les radios
  const { busy, error, run } = useAction()

  useEffect(() => {
    let current = true
    const load = () => api.app().then(s => { if (current) setStatus(s) }, () => {})
    load()
    const timer = setInterval(load, REFRESH_MS)
    return () => { current = false; clearInterval(timer) }
  }, [])

  const release = status?.release
  const radio = (id: string) => status?.radios.find(r => r.device === id)
  const publish = () => run(async () => {
    if (!file) return
    setStatus(await api.publishApp(file, only ?? []))
    setFile(null)
  })
  const withdraw = () => run(async () => {
    await api.withdrawApp()
    setStatus(await api.app())
  })
  const targeted = (id: string) => !release || release.devices.length === 0 || release.devices.includes(id)

  return (
    <section className="app-updates">
      <div className="release">
        {release ? (
          <>
            <div>
              <small>Version publiée</small>
              <strong>{release.name}</strong>
              <small>
                {megabytes(release.size)}, le {when(release.at)} par {release.by}
                {release.devices.length > 0 && `, pour ${release.devices.length} radio${release.devices.length > 1 ? 's' : ''}`}
              </small>
            </div>
            <button onClick={withdraw} disabled={busy}>Retirer</button>
          </>
        ) : (
          <p className="note">Aucune version publiée : les radios gardent celle qu'elles ont.</p>
        )}
      </div>

      <form className="publish" onSubmit={e => { e.preventDefault(); publish() }}>
        <h2>Publier une version</h2>
        <label className="file">
          {file ? file.name : 'Choisir le fichier APK'}
          <input type="file" accept=".apk,application/vnd.android.package-archive" onChange={e => setFile(e.target.files?.[0] ?? null)} />
        </label>
        <fieldset>
          <legend>Radios</legend>
          <label className="check"><input type="radio" checked={only === null} onChange={() => setOnly(null)} />Toutes</label>
          <label className="check"><input type="radio" checked={only !== null} onChange={() => setOnly([])} />Seulement celles-ci, pour essayer d'abord</label>
          {only !== null && devices.map(d => (
            <label className="check pick" key={d.id}>
              <input type="checkbox" checked={only.includes(d.id)}
                onChange={e => setOnly(e.target.checked ? [...only, d.id] : only.filter(id => id !== d.id))} />
              {d.label}
            </label>
          ))}
        </fieldset>
        <p className="note">
          Le fichier se trouve dans android/app/build/outputs/apk/debug après la compilation. Les radios le téléchargent tout de suite
          et l'installent dès qu'elles ne sont pas en communication. Android refuse une version signée par une autre clé.
        </p>
        {error && <p className="error" role="alert">{error}</p>}
        <footer>
          <button className="primary" disabled={busy || !file || (only !== null && only.length === 0)}>{busy ? 'Envoi' : 'Publier'}</button>
        </footer>
      </form>

      <h2>Radios</h2>
      <div className="scroll">
        <table>
          <thead><tr><th>Radio</th><th>Version installée</th><th>Mise à jour</th></tr></thead>
          <tbody>
            {devices.map(d => {
              const r = radio(d.id)
              const upToDate = release && r && r.version >= release.version
              return (
                <tr key={d.id}>
                  <td><b>{d.label}</b><small>{d.id}</small></td>
                  <td>{r ? (r.version ? r.name : 'Ancienne, sans mise à jour à distance') : <span className="note">Pas connectée depuis le démarrage du serveur</span>}</td>
                  <td className={r?.state === 'failed' ? 'warning' : undefined}>
                    {!release || !targeted(d.id) ? '' : upToDate ? 'À jour' : r?.state ? <>{STATES[r.state] ?? r.state}{r.reason && <small>{r.reason}</small>}<small>{when(r.at)}</small></> : 'En attente de connexion'}
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
    </section>
  )
}

import { useState } from 'react'
import { api, type Console } from './api'
import { Dialog } from './ui'

/** Nom et priorité de parole de la console dans les groupes. */
export function ConsoleDialog({ console: current, refresh, onClose }: { console: Console; refresh: () => Promise<void>; onClose: () => void }) {
  const [form, setForm] = useState(current)
  const save = async () => {
    await api.setConsole(form)
    await refresh()
  }
  return (
    <Dialog title="Voix de la console" submit="Enregistrer" onSubmit={save} onClose={onClose}>
      <label>
        Nom affiché sur les radios
        <input value={form.label} onChange={e => setForm({ ...form, label: e.target.value })} required maxLength={40} autoComplete="off" />
      </label>
      <label>
        Priorité de parole, de 0 à 10
        <input type="number" min={0} max={10} required value={Number.isNaN(form.priority) ? '' : form.priority}
          onChange={e => setForm({ ...form, priority: e.target.valueAsNumber })} />
        <small>La console peut couper les radios moins prioritaires. Une radio en SOS passe toujours avant elle.</small>
      </label>
    </Dialog>
  )
}

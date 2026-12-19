import { useState } from 'react'
import { api, type Recording } from './api'
import { Dialog } from './ui'

/** Ce qui est enregistré, et pendant combien de temps. */
export function RecordingDialog({ recording, refresh, onClose }: { recording: Recording; refresh: () => Promise<void>; onClose: () => void }) {
  const [form, setForm] = useState(recording)
  const save = async () => {
    await api.setRecording(form)
    await refresh()
  }
  return (
    <Dialog title="Enregistrement des appels" submit="Enregistrer" onSubmit={save} onClose={onClose}>
      <label className="check">
        <input type="checkbox" checked={form.groups} onChange={e => setForm({ ...form, groups: e.target.checked })} />
        Enregistrer la voix des groupes
      </label>
      <label className="check">
        <input type="checkbox" checked={form.private} onChange={e => setForm({ ...form, private: e.target.checked })} />
        Enregistrer la voix des appels privés
      </label>
      <label>
        Durée de conservation de l'historique, des trajets et des messages, en jours
        <input type="number" min={1} max={365} required value={Number.isNaN(form.days) ? '' : form.days}
          onChange={e => setForm({ ...form, days: e.target.valueAsNumber })} />
      </label>
      {form.days < recording.days && <p className="warning">L'historique, les trajets et les messages de plus de {form.days} jours seront effacés tout de suite, sans retour possible.</p>}
      <p className="note">Prévenez les utilisateurs qu'ils sont enregistrés.</p>
    </Dialog>
  )
}

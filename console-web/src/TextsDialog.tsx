import { useState } from 'react'
import { api, type Console } from './api'
import { Dialog } from './ui'

/** Messages tout prêts que les radios peuvent envoyer. */
export function TextsDialog({ console: current, refresh, onClose }: { console: Console; refresh: () => Promise<void>; onClose: () => void }) {
  const [text, setText] = useState(current.texts.join('\n'))
  const save = async () => {
    const texts = text.split('\n').map(t => t.trim()).filter(Boolean)
    await api.setConsole({ ...current, texts })
    await refresh()
  }
  return (
    <Dialog title="Réponses rapides des radios" submit="Enregistrer" onSubmit={save} onClose={onClose}>
      <label>
        Une réponse par ligne
        <textarea rows={8} value={text} onChange={e => setText(e.target.value)} />
        <small>10 au plus, de 40 caractères chacune. Les radios n'ont pas de clavier : elles choisissent dans cette liste.</small>
      </label>
      <p className="note">Après un changement, les radios se reconnectent une seconde.</p>
    </Dialog>
  )
}

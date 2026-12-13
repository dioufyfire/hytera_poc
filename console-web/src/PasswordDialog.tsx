import { useState } from 'react'
import { api } from './api'
import { Dialog } from './ui'

export function PasswordDialog({ onClose }: { onClose: () => void }) {
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [again, setAgain] = useState('')
  const save = async () => {
    if (next !== again) throw new Error('Les deux nouveaux mots de passe sont différents.')
    await api.changePassword(current, next)
  }
  return (
    <Dialog title="Changer le mot de passe" submit="Changer" onSubmit={save} onClose={onClose}>
      <label>
        Mot de passe actuel
        <input type="password" autoComplete="current-password" required value={current} onChange={e => setCurrent(e.target.value)} />
      </label>
      <label>
        Nouveau mot de passe
        <input type="password" autoComplete="new-password" required minLength={12} value={next} onChange={e => setNext(e.target.value)} />
        <small>12 caractères au moins.</small>
      </label>
      <label>
        Nouveau mot de passe, encore une fois
        <input type="password" autoComplete="new-password" required value={again} onChange={e => setAgain(e.target.value)} />
      </label>
    </Dialog>
  )
}

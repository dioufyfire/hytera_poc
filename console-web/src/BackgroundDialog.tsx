import { useState } from 'react'
import { app } from './app'
import { Dialog } from './ui'

/** App superviseur seulement : garder l'écoute quand l'app n'est plus à l'écran. */
export function BackgroundDialog({ onClose }: { onClose: () => void }) {
  const [was] = useState(() => app?.backgroundListening() ?? false)
  const [on, setOn] = useState(was)
  const save = async () => { app?.setBackgroundListening(on) }
  return (
    <Dialog title="Écoute en arrière-plan" submit={on && !was ? 'Activer' : 'Enregistrer'} onSubmit={save} onClose={onClose}>
      <label className="check">
        <input type="checkbox" checked={on} onChange={e => setOn(e.target.checked)} />
        Continuer d'écouter le groupe quand l'app n'est plus à l'écran
      </label>
      <p className="note">
        Désactivé, l'écoute s'arrête dès qu'on quitte l'app. La veille des SOS continue dans les deux cas.
      </p>
      {on && (
        <p className="warning" role="alert">
          Attention à la batterie du téléphone : tant qu'un groupe ou un appel est ouvert, l'app garde la connexion
          et le téléphone éveillés, écran éteint, comme pendant un appel WhatsApp. Pensez à arrêter l'écoute ou à
          brancher le téléphone. L'écoute s'arrête si on ferme l'app depuis les apps récentes.
        </p>
      )}
    </Dialog>
  )
}

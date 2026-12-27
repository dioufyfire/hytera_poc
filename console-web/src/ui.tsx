// Petits éléments partagés par les écrans.
import { useEffect, useRef, useState, type ReactNode } from 'react'

/** Lance une action en gardant son état : en cours, ou erreur à afficher. */
export function useAction() {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const run = async (action: () => Promise<unknown>) => {
    setBusy(true)
    setError('')
    try {
      await action()
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
    } finally {
      setBusy(false)
    }
  }
  return { busy, error, run }
}

type DialogProps = {
  title: string
  onClose: () => void
  /** Sans onSubmit, la fenêtre n'a qu'un bouton de fermeture. */
  onSubmit?: () => Promise<unknown>
  submit?: string
  /** Texte du bouton qui ferme sans rien faire. */
  cancel?: string
  danger?: boolean
  children: ReactNode
}

/** Fenêtre avec un formulaire. Se ferme quand onSubmit réussit, sinon montre l'erreur. */
export function Dialog({ title, onClose, onSubmit, submit, cancel, danger, children }: DialogProps) {
  const ref = useRef<HTMLDialogElement>(null)
  const { busy, error, run } = useAction()
  useEffect(() => ref.current?.showModal(), [])

  return (
    <dialog ref={ref} aria-label={title} onCancel={e => { e.preventDefault(); onClose() }}>
      <form
        onSubmit={e => {
          e.preventDefault()
          if (onSubmit) run(async () => { await onSubmit(); onClose() })
          else onClose()
        }}
      >
        <h2>{title}</h2>
        {children}
        {error && <p className="error" role="alert">{error}</p>}
        <footer>
          {onSubmit && <button type="button" onClick={onClose}>{cancel ?? 'Annuler'}</button>}
          <button className={danger ? 'danger' : 'primary'} disabled={busy}>{submit ?? 'Fermer'}</button>
        </footer>
      </form>
    </dialog>
  )
}

import { useEffect, useState } from 'react'
import { api, type User } from './api'
import { Dialog, useAction } from './ui'

const ROLES = { admin: 'Administrateur', operator: 'Opérateur' }
const role = (u: User) => (u.operator ? 'operator' : 'admin')

type Open = { kind: 'add' } | { kind: 'reset' | 'remove' | 'second-factor'; user: User } | { kind: 'password'; name: string; password: string }

/** Comptes de la console et leurs droits. Réservé aux administrateurs. */
export function Users({ me, refresh }: { me: string; refresh: () => Promise<void> }) {
  const [users, setUsers] = useState<User[] | null>(null)
  const [open, setOpen] = useState<Open | null>(null)
  const { busy, error, run } = useAction()
  const load = async () => setUsers(await api.users())
  useEffect(() => { run(load) }, [])
  const close = () => setOpen(null)
  // Après le mot de passe d'un compte, la fenêtre qui l'a demandé ne doit pas fermer celle qui le montre.
  const closeIf = (o: Open) => setOpen(now => (now === o ? null : now))

  return (
    <section>
      <p className="note">
        Un opérateur écoute, parle, écrit, voit la carte et l'historique, et prend en charge les alertes SOS.
        Un administrateur règle aussi les radios, les groupes, l'enregistrement et les comptes.
      </p>
      <p><button className="primary" onClick={() => setOpen({ kind: 'add' })}>Ajouter un compte</button></p>
      {error && <p className="error" role="alert">{error}</p>}
      {users && (
        <div className="scroll">
          <table>
            <thead><tr><th>Compte</th><th>Droits</th><th /></tr></thead>
            <tbody>
              {users.map(u => (
                <tr key={u.user}>
                  <td><b>{u.user}</b>{u.second_factor && <small>Double authentification active</small>}</td>
                  <td>
                    {u.user === me ? <>{ROLES[role(u)]}<small>Votre compte</small></> : (
                      <select value={role(u)} disabled={busy} aria-label={`Droits de ${u.user}`}
                        onChange={e => run(async () => {
                          await api.setUser({ ...u, operator: e.target.value === 'operator' })
                          await load()
                        })}>
                        {Object.entries(ROLES).map(([id, name]) => <option key={id} value={id}>{name}</option>)}
                      </select>
                    )}
                  </td>
                  <td className="actions">
                    {u.user !== me && (
                      <>
                        <button onClick={() => setOpen({ kind: 'reset', user: u })} aria-label={`Nouveau mot de passe pour ${u.user}`}>Mot de passe</button>
                        {u.second_factor && <button onClick={() => setOpen({ kind: 'second-factor', user: u })} aria-label={`Retirer la double authentification de ${u.user}`}>Retirer le code</button>}
                        <button onClick={() => setOpen({ kind: 'remove', user: u })} aria-label={`Supprimer ${u.user}`}>Supprimer</button>
                      </>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {open?.kind === 'add' && (
        <AddDialog onClose={() => closeIf(open)} onAdded={async (name, password) => {
          setOpen({ kind: 'password', name, password })
          await load()
        }} />
      )}
      {open?.kind === 'reset' && (
        <Dialog title={`Nouveau mot de passe pour ${open.user.user}`} submit="Créer le mot de passe" danger onClose={() => closeIf(open)}
          onSubmit={async () => setOpen({ kind: 'password', name: open.user.user, password: (await api.resetPassword(open.user.user)).password })}>
          <p>L'ancien mot de passe cesse de marcher, et ce compte est déconnecté tout de suite.</p>
        </Dialog>
      )}
      {open?.kind === 'second-factor' && (
        <Dialog title={`Retirer la double authentification de ${open.user.user}`} submit="Retirer" danger onClose={close}
          onSubmit={async () => { await api.removeSecondFactor(open.user.user); await load() }}>
          <p>
            À faire si cette personne a perdu son téléphone et ses codes de secours. Vérifiez d'abord que la demande vient bien d'elle.
            Son mot de passe suffira pour entrer, et la console lui proposera d'activer la double authentification de nouveau.
          </p>
        </Dialog>
      )}
      {open?.kind === 'remove' && (
        <Dialog title={`Supprimer ${open.user.user}`} submit="Supprimer le compte" danger onClose={close}
          onSubmit={async () => { await api.removeUser(open.user.user); await load(); await refresh() }}>
          <p>Cette personne ne pourra plus ouvrir la console. Son nom reste dans l'historique.</p>
        </Dialog>
      )}
      {open?.kind === 'password' && <PasswordOnce name={open.name} password={open.password} onClose={close} />}
    </section>
  )
}

function AddDialog({ onClose, onAdded }: { onClose: () => void; onAdded: (name: string, password: string) => Promise<void> }) {
  const [form, setForm] = useState<User>({ user: '', operator: true })
  const save = async () => {
    const user = form.user.trim()
    await onAdded(user, (await api.addUser({ ...form, user })).password)
  }
  return (
    <Dialog title="Ajouter un compte" submit="Ajouter" onSubmit={save} onClose={onClose}>
      <label>
        Nom d'utilisateur
        <input value={form.user} onChange={e => setForm({ ...form, user: e.target.value })} required autoFocus maxLength={40} autoComplete="off" spellCheck={false} />
        <small>Un compte par personne : son nom apparaît dans les messages, l'historique et les alertes SOS.</small>
      </label>
      <label>
        Droits
        <select value={role(form)} onChange={e => setForm({ ...form, operator: e.target.value === 'operator' })}>
          <option value="operator">{ROLES.operator}</option>
          <option value="admin">{ROLES.admin}</option>
        </select>
      </label>
    </Dialog>
  )
}

/** Montre un mot de passe que le serveur ne pourra plus redonner. */
function PasswordOnce({ name, password, onClose }: { name: string; password: string; onClose: () => void }) {
  const [copied, setCopied] = useState<'' | 'oui' | 'non'>('')
  return (
    <Dialog title={`Mot de passe de ${name}`} onClose={onClose}>
      <p>Copiez-le maintenant : il ne sera plus jamais affiché. Demandez à {name} de le changer avec le bouton « Mot de passe » de la console.</p>
      <code>{password}</code>
      <button type="button" onClick={() => navigator.clipboard.writeText(password).then(() => setCopied('oui'), () => setCopied('non'))}>
        {copied === 'oui' ? 'Mot de passe copié' : 'Copier le mot de passe'}
      </button>
      {copied === 'non' && <p className="error" role="alert">Le navigateur a refusé la copie. Sélectionnez le texte à la main.</p>}
    </Dialog>
  )
}

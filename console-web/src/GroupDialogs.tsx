import { useState } from 'react'
import { api, type Group } from './api'
import { Dialog } from './ui'

type Common = { refresh: () => Promise<void>; onClose: () => void }

/** Ajoute un groupe, ou renomme celui qui est donné. */
export function GroupDialog({ group, refresh, onClose }: Common & { group?: Group }) {
  const [name, setName] = useState(group?.name ?? '')
  const save = async () => {
    if (group) await api.renameGroup(group.id, name)
    else await api.addGroup(name)
    await refresh()
  }
  return (
    <Dialog title={group ? `Renommer ${group.name}` : 'Ajouter un groupe'} submit={group ? 'Renommer' : 'Ajouter'} onSubmit={save} onClose={onClose}>
      <label>
        Nom du groupe
        <input value={name} onChange={e => setName(e.target.value)} required maxLength={30} autoFocus autoComplete="off" />
      </label>
      {group && <p className="note">Les radios de ce groupe se reconnecteront une seconde.</p>}
    </Dialog>
  )
}

export function RemoveGroupDialog({ group, count, refresh, onClose }: Common & { group: Group; count: number }) {
  return (
    <Dialog title={`Supprimer ${group.name}`} submit="Supprimer le groupe" danger onClose={onClose}
      onSubmit={async () => { await api.removeGroup(group.id); await refresh() }}>
      <p>
        {count === 0 ? 'Aucune radio n\'utilise ce groupe.'
          : `${count} ${count > 1 ? 'radios perdront' : 'radio perdra'} l'accès à ce groupe. Les radios elles-mêmes ne sont pas supprimées.`}
      </p>
    </Dialog>
  )
}

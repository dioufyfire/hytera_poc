import { useState } from 'react'
import { api, type Device, type DeviceSettings, type Group } from './api'
import { Dialog } from './ui'
import { USAGES, UsageIcon } from './Usage'

type Common = { refresh: () => Promise<void>; onClose: () => void }
type WithToken = Common & { onToken: (id: string, token: string) => void }

type DeviceProps = WithToken & { device?: Device; groups: Group[]; defaultGroup?: number }

/** Ajoute une radio, ou modifie celle qui est donnée. */
const LONE_WORKER = [0, 15, 30, 60, 120]

export function DeviceDialog({ device, groups, defaultGroup, refresh, onClose, onToken }: DeviceProps) {
  const [form, setForm] = useState<DeviceSettings>(() => ({
    id: device?.id ?? '',
    label: device?.label ?? '',
    priority: device?.priority ?? 0,
    groups: device?.groups ?? (defaultGroup ? [defaultGroup] : []),
    disabled: device?.disabled ?? false,
    no_location: device?.no_location ?? false,
    lone_worker: device?.lone_worker ?? 0,
    usage: device?.usage ?? '',
  }))
  const set = (change: Partial<DeviceSettings>) => setForm(f => ({ ...f, ...change }))

  const save = async () => {
    const clean = { ...form, id: form.id.trim(), groups: form.groups.filter(id => groups.some(g => g.id === id)) }
    if (device) await api.setDevice(clean)
    else onToken(clean.id, (await api.addDevice(clean)).token)
    await refresh()
  }

  return (
    <Dialog title={device ? device.label : 'Ajouter une radio'} submit={device ? 'Enregistrer' : 'Ajouter'} onSubmit={save} onClose={onClose}>
      {!device && (
        <label>
          Numéro de série
          <input value={form.id} onChange={e => set({ id: e.target.value })} required autoFocus autoComplete="off" spellCheck={false} />
          <small>Celui affiché par la commande « adb devices ».</small>
        </label>
      )}
      <label>
        Nom affiché
        <input value={form.label} onChange={e => set({ label: e.target.value })} required maxLength={40} autoComplete="off" />
      </label>
      {device && <label>Numéro de série<input value={device.id} readOnly /></label>}
      <fieldset>
        <legend>Icône sur la carte</legend>
        <div className="usages">
          {Object.entries(USAGES).map(([usage, { name }]) => (
            <label key={usage}>
              <input type="radio" name="usage" checked={form.usage === usage} onChange={() => set({ usage })} />
              <UsageIcon usage={usage} />
              {name}
            </label>
          ))}
        </div>
      </fieldset>
      <fieldset>
        <legend>Groupes autorisés</legend>
        {groups.map(g => (
          <label className="check" key={g.id}>
            <input type="checkbox" checked={form.groups.includes(g.id)}
              onChange={e => set({ groups: e.target.checked ? [...form.groups, g.id] : form.groups.filter(id => id !== g.id) })} />
            {g.name}
          </label>
        ))}
      </fieldset>
      <label>
        Priorité de parole, de 0 à 10
        <input type="number" min={0} max={10} required value={Number.isNaN(form.priority) ? '' : form.priority}
          onChange={e => set({ priority: e.target.valueAsNumber })} />
        <small>Une radio plus prioritaire peut couper celle qui parle.</small>
      </label>
      <label className="check">
        <input type="checkbox" checked={!form.disabled} onChange={e => set({ disabled: !e.target.checked })} />
        Radio active
      </label>
      <label className="check">
        <input type="checkbox" checked={!form.no_location} onChange={e => set({ no_location: !e.target.checked })} />
        Suivre sa position
      </label>
      {form.no_location && <p className="note">Sa dernière position est effacée, et la radio ne sera pas localisée même pendant un SOS.</p>}
      <label>
        Travailleur isolé
        <select value={form.lone_worker} onChange={e => set({ lone_worker: Number(e.target.value) })}>
          {LONE_WORKER.concat(LONE_WORKER.includes(form.lone_worker) ? [] : [form.lone_worker]).map(m => (
            <option key={m} value={m}>{m === 0 ? 'Non' : `Appui demandé toutes les ${m >= 60 ? `${m / 60} h` : `${m} min`}`}</option>
          ))}
        </select>
      </label>
      {form.lone_worker > 0 && <p className="note">Sans appui sur une touche pendant ce temps, la radio sonne. Sans réponse dans la minute, elle envoie un SOS.</p>}
      {device?.online && <p className="note">La radio se reconnectera une seconde pour recevoir ses réglages.</p>}
    </Dialog>
  )
}

export function RenewTokenDialog({ device, refresh, onClose, onToken }: WithToken & { device: Device }) {
  const renew = async () => {
    onToken(device.id, (await api.renewToken(device.id)).token)
    await refresh()
  }
  return (
    <Dialog title={`Nouveau jeton pour ${device.label}`} submit="Créer le jeton" danger onSubmit={renew} onClose={onClose}>
      <p>L'ancien jeton cesse de marcher tout de suite. La radio restera hors ligne jusqu'à ce que vous la configuriez avec le nouveau.</p>
    </Dialog>
  )
}

/** Montre le jeton, que le serveur ne pourra plus redonner. */
export function TokenDialog({ id, token, onClose }: { id: string; token: string; onClose: () => void }) {
  const [copied, setCopied] = useState('')
  // Ouverte sur la machine du serveur, la console ne connaît pas l'adresse que verront les radios.
  const local = ['localhost', '127.0.0.1'].includes(location.hostname)
  const host = local ? 'ADRESSE-DU-SERVEUR:8443' : location.host
  const command = `ANDROID_SERIAL=${id} PTT_TOKEN=${token} ./provision.sh wss://${host}/v1/radio`
  const copy = (name: string, text: string) =>
    navigator.clipboard.writeText(text).then(() => setCopied(name), () => setCopied('refus'))

  return (
    <Dialog title="Jeton de la radio" onClose={onClose}>
      <p>Copiez-le maintenant : il ne sera plus jamais affiché.</p>
      <code>{token}</code>
      <button type="button" onClick={() => copy('jeton', token)}>{copied === 'jeton' ? 'Jeton copié' : 'Copier le jeton'}</button>
      <p>Pour configurer la radio branchée en USB, depuis le dossier <b>android</b> :</p>
      <code>{command}</code>
      <button type="button" onClick={() => copy('commande', command)}>{copied === 'commande' ? 'Commande copiée' : 'Copier la commande'}</button>
      <p className="note">{local && 'Remplacez ADRESSE-DU-SERVEUR par celle que les radios peuvent joindre. '}Avec un certificat de test, ajoutez son chemin à la fin de la commande.</p>
      {copied === 'refus' && <p className="error" role="alert">Le navigateur a refusé la copie. Sélectionnez le texte à la main.</p>}
    </Dialog>
  )
}

export function RemoveDeviceDialog({ device, refresh, onClose }: Common & { device: Device }) {
  return (
    <Dialog title={`Supprimer ${device.label}`} submit="Supprimer la radio" danger onClose={onClose}
      onSubmit={async () => { await api.removeDevice(device.id); await refresh() }}>
      <p>La radio {device.id} sera déconnectée et devra être ajoutée puis configurée à nouveau. Pour la bloquer un moment, désactivez-la plutôt.</p>
    </Dialog>
  )
}

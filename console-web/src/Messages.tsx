import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react'
import { api, type Device, type Group, type Message } from './api'
import { named, nameOf } from './Holder'
import { useAction } from './ui'

const MAX_TEXT = 200 // comme le serveur
const when = (date: string) => new Date(date).toLocaleString('fr', { dateStyle: 'short', timeStyle: 'short' })

type Props = {
  messages: Message[]
  groups: Group[]
  devices: Device[]
  /** Groupe affiché, sinon tous. */
  group?: Group
  /** Radio à qui écrire, choisie dans la liste. */
  to: string
  onTo: (device: string) => void
  /** Absent : pas le droit de changer les réponses rapides. */
  onTexts?: () => void
}

/** Messages écrits : envoi à un groupe ou à une radio, et suivi de qui les a reçus et lus. */
export function Messages({ messages, groups, devices, group, to, onTo, onTexts }: Props) {
  const [target, setTarget] = useState('') // « g:numéro » ou « d:numéro de série »
  const [text, setText] = useState('')
  const { busy, error, run } = useAction()
  const list = useRef<HTMLOListElement>(null)

  const chosen = to ? 'd:' + to : target || 'g:' + (group?.id ?? groups[0]?.id ?? '')
  const names = useMemo(() => new Map(devices.map(d => [d.id, nameOf(d)])), [devices])
  const name = (id: string) => names.get(id) ?? id
  // Un message privé apparaît dans le groupe des radios concernées.
  const members = useMemo(() => new Set(devices.filter(d => group && d.groups.includes(group.id)).map(d => d.id)), [devices, group])
  const shown = messages.filter(m => !group || (m.group ? m.group === group.id : members.has(m.from ?? '') || members.has(m.to ?? '')))

  useEffect(() => { setTarget('') }, [group?.id])
  const last = shown.at(-1)?.id
  useEffect(() => { list.current?.scrollTo(0, list.current.scrollHeight) }, [last, group?.id])

  const send = (e: FormEvent) => {
    e.preventDefault()
    const id = chosen.slice(2)
    run(async () => {
      await api.sendMessage(chosen.startsWith('g:') ? { group: Number(id), text } : { to: id, text })
      setText('')
    })
  }

  return (
    <section className="messages">
      {shown.length === 0 ? <p className="empty">Aucun message pour le moment.</p> : (
        <ol ref={list} tabIndex={0} aria-label="Messages">
          {shown.map(m => (
            <li key={m.id} className={m.from ? undefined : 'ours'}>
              <small>
                <b>{named(m.label, m.from_holder)}</b>{m.by && ` (${m.by})`}
                {' à '}{m.group ? (groups.find(g => g.id === m.group)?.name ?? 'un groupe supprimé') : m.to ? name(m.to) : 'la console'}
                , le {when(m.at)}
              </small>
              <p>{m.text}</p>
              <Progress message={m} name={name} />
              {m.from && names.has(m.from) && (
                <button onClick={() => onTo(m.from!)} aria-label={`Répondre à ${named(m.label, m.from_holder)}`}>Répondre</button>
              )}
            </li>
          ))}
        </ol>
      )}
      <form onSubmit={send}>
        <label>
          Écrire à
          <select value={chosen} onChange={e => {
            setTarget(e.target.value)
            onTo('')
          }}>
            <optgroup label="Groupes">
              {groups.map(g => <option key={g.id} value={'g:' + g.id}>{g.name}</option>)}
            </optgroup>
            <optgroup label="Radios">
              {devices.map(d => <option key={d.id} value={'d:' + d.id}>{nameOf(d)}{d.online ? '' : ' (hors ligne)'}</option>)}
            </optgroup>
          </select>
        </label>
        <label>
          Message
          <input value={text} onChange={e => setText(e.target.value)} maxLength={MAX_TEXT} required autoComplete="off" />
        </label>
        <button className="primary" disabled={busy}>Envoyer</button>
        {onTexts && <button type="button" onClick={onTexts}>Réponses rapides</button>}
        {error && <p className="error" role="alert">{error}</p>}
      </form>
      <p className="note">Une radio hors ligne reçoit ses messages à son retour, pendant 7 jours.</p>
    </section>
  )
}

/** Qui a reçu et lu un message. */
function Progress({ message, name }: { message: Message; name: (id: string) => string }) {
  const entries = Object.entries(message.status)
  if (entries.length === 0) return message.group ? <small>Aucune radio dans ce groupe</small> : null
  const [waiting, received, read] = [0, 1, 2].map(s => entries.filter(e => e[1] === s).map(e => name(e[0])).sort())
  if (entries.length === 1) return <small>{read!.length ? 'Lu' : received!.length ? 'Reçu, pas encore lu' : 'Pas encore reçu'}</small>
  return (
    <details>
      <summary>Lu par {read!.length} sur {entries.length}</summary>
      {read!.length > 0 && <small>Lu : {read!.join(', ')}</small>}
      {received!.length > 0 && <small>Reçu, pas encore lu : {received!.join(', ')}</small>}
      {waiting!.length > 0 && <small>Pas encore reçu : {waiting!.join(', ')}</small>}
    </details>
  )
}

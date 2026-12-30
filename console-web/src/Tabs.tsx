import { useEffect } from 'react'
import { Icon, type IconName } from './Icons'

export type View = 'list' | 'staff' | 'map' | 'messages' | 'history' | 'reports' | 'dashboard' | 'users' | 'app' | 'logs' | 'access'

type Page = { view: View; name: string; /** Réservée aux administrateurs. */ admin?: boolean }
type Tab = { name: string; /** Nom sur un téléphone. */ short?: string; icon: IconName; pages: Page[] }

/** Onglets de la console. Pour ajouter une page, la mettre dans l'onglet qui lui correspond. */
const TABS: Tab[] = [
  { name: 'Radios', icon: 'radio', pages: [{ view: 'list', name: 'Liste' }, { view: 'staff', name: 'Employés' }] },
  { name: 'Carte', icon: 'locate', pages: [{ view: 'map', name: 'Carte' }] },
  { name: 'Messages', icon: 'write', pages: [{ view: 'messages', name: 'Messages' }] },
  { name: 'Suivi', icon: 'clock', pages: [{ view: 'history', name: 'Historique' }, { view: 'reports', name: 'Rapports' }, { view: 'dashboard', name: 'Tableau de bord', admin: true }] },
  {
    name: 'Administration', short: 'Admin', icon: 'settings', pages: [
      { view: 'users', name: 'Comptes', admin: true }, { view: 'app', name: 'Application', admin: true },
      { view: 'logs', name: 'Journal', admin: true }, { view: 'access', name: 'Accès', admin: true },
    ],
  },
]

export const adminOnly = (view: View) => TABS.some(t => t.pages.some(p => p.view === view && p.admin))

type Props = { view: View; admin: boolean; unseen: number; onView: (view: View) => void }

const TEXT = 'textarea, input:not([type=checkbox], [type=radio], [type=range], [type=file], [type=color], [type=date])'

/**
 * Marque la page « typing » quand le clavier du téléphone est ouvert : un champ de texte est choisi et l'écran a
 * perdu de la hauteur. Le champ seul ne suffit pas : il reste choisi quand on ferme le clavier avec Retour.
 */
function useKeyboard() {
  useEffect(() => {
    const screen = window.visualViewport
    if (!screen) return
    let width = 0, full = 0
    const check = () => {
      if (screen.width !== width) { width = screen.width; full = 0 } // téléphone tourné
      full = Math.max(full, screen.height)
      document.documentElement.classList.toggle('typing', full - screen.height > 120 && !!document.activeElement?.matches(TEXT))
    }
    check()
    screen.addEventListener('resize', check)
    document.addEventListener('focusin', check)
    document.addEventListener('focusout', check)
    return () => {
      screen.removeEventListener('resize', check)
      document.removeEventListener('focusin', check)
      document.removeEventListener('focusout', check)
      document.documentElement.classList.remove('typing')
    }
  }, [])
}

/** Onglets, en bas de l'écran sur un téléphone, puis les pages de l'onglet ouvert. */
export function Tabs({ view, admin, unseen, onView }: Props) {
  useKeyboard()
  const tabs = TABS.map(t => ({ ...t, pages: t.pages.filter(p => admin || !p.admin) })).filter(t => t.pages.length > 0)
  const open = tabs.find(t => t.pages.some(p => p.view === view))
  return (
    <>
      <nav className="tabs" aria-label="Affichage">
        {tabs.map(t => (
          <button key={t.name} aria-pressed={t === open} aria-label={t.short && t.name} onClick={() => onView(t.pages[0]!.view)}>
            <Icon name={t.icon} />
            <span className={t.short && 'long'}>{t.name}</span>{t.short && <span className="short">{t.short}</span>}
            {t.name === 'Messages' && unseen > 0 && <b className="badge">{unseen}<span className="hidden"> non vus</span></b>}
          </button>
        ))}
      </nav>
      {open && open.pages.length > 1 && (
        <nav className="pages" aria-label={open.name}>
          {open.pages.map(p => <button key={p.view} aria-pressed={p.view === view} onClick={() => onView(p.view)}>{p.name}</button>)}
        </nav>
      )}
    </>
  )
}

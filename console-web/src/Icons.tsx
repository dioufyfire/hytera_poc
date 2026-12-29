// Icônes des boutons, dessinées en traits : elles prennent la couleur du texte.
import type { ReactNode } from 'react'

const PATHS = {
  call: <path d="M5 4h3l2 5-2.5 1.5a11 11 0 0 0 6 6L15 14l5 2v3a2 2 0 0 1-2 2A16 16 0 0 1 3 6a2 2 0 0 1 2-2z" />,
  write: <><path d="M4 5h16v11H9l-5 4z" /><path d="M8 9h8M8 12h5" /></>,
  edit: <><path d="M4 20h4L19 9l-4-4L4 16z" /><path d="M13 7l4 4" /></>,
  key: <><circle cx="8" cy="15" r="4" /><path d="M11 12l8-8M16 7l3 3M14 9l2 2" /></>,
  remove: <><path d="M4 7h16M10 11v6M14 11v6" /><path d="M6 7l1 13h10l1-13M9 7V4h6v3" /></>,
  draw: <><path d="M4 18l5-12 6 8 5-6" /><circle cx="4" cy="18" r="1.5" /><circle cx="9" cy="6" r="1.5" /><circle cx="15" cy="14" r="1.5" /><circle cx="20" cy="8" r="1.5" /></>,
  mic: <><rect x="9" y="3" width="6" height="11" rx="3" /><path d="M5 11a7 7 0 0 0 14 0M12 18v3M8 21h8" /></>,
  route: <><circle cx="6" cy="19" r="2" /><circle cx="18" cy="5" r="2" /><path d="M8 19h7.5a3.5 3.5 0 0 0 0-7h-7a3.5 3.5 0 0 1 0-7H16" /></>,
  locate: <><path d="M12 21s-7-6.5-7-12a7 7 0 0 1 14 0c0 5.5-7 12-7 12z" /><circle cx="12" cy="9" r="2.5" /></>,
  more: <><circle cx="5" cy="12" r="1" /><circle cx="12" cy="12" r="1" /><circle cx="19" cy="12" r="1" /></>,
  assign: <path d="M4 8h14l-4-4M20 16H6l4 4" />,
  add: <path d="M12 6v12M6 12h12" />,
  radio: <><rect x="7" y="8" width="10" height="13" rx="2" /><path d="M9.5 8V3M10 12h4M10 15h4" /></>,
  clock: <><circle cx="12" cy="12" r="8.5" /><path d="M12 7.5V12l3 2" /></>,
  settings: <><path d="M4 7h9M17 7h3M4 17h3M11 17h9" /><circle cx="15" cy="7" r="2" /><circle cx="9" cy="17" r="2" /></>,
} satisfies Record<string, ReactNode>

export type IconName = keyof typeof PATHS

export function Icon({ name }: { name: IconName }) {
  return (
    <svg className="icon" viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" strokeWidth="2"
      strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      {PATHS[name]}
    </svg>
  )
}

type Props = { icon: IconName; label: string; onClick: () => void; danger?: boolean; disabled?: boolean }

/** Bouton réduit à son icône ; son nom s'affiche au survol et au clavier, et est lu par les lecteurs d'écran. */
export function IconButton({ icon, label, onClick, danger, disabled }: Props) {
  return (
    <button type="button" className={danger ? 'icon-button danger-icon' : 'icon-button'} aria-label={label} data-tip={label}
      onClick={onClick} disabled={disabled}>
      <Icon name={icon} />
    </button>
  )
}

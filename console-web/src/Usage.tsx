// Usages des radios, avec leur icône sur la carte. Les clés sont celles du serveur, voir usages dans store.go.

type Usage = { name: string; /** Dessin en traits, dans un carré de 24. */ path: string }

export const USAGES: Record<string, Usage> = {
  '': { name: 'Agent', path: 'M12 3a4 4 0 1 0 0 8a4 4 0 1 0 0-8zM4.5 21v-1.5a5 5 0 0 1 5-5h5a5 5 0 0 1 5 5V21' },
  car: { name: 'Voiture', path: 'M3 17v-4.5l2.5-1.5L7.5 6h9l2 5l2.5 1.5V17zM5.5 11h13M6 17v2.5M18 17v2.5M6.5 14h1.5M16 14h1.5' },
  moto: { name: 'Moto', path: 'M5.5 13a3.5 3.5 0 1 0 0 7a3.5 3.5 0 1 0 0-7zM18.5 13a3.5 3.5 0 1 0 0 7a3.5 3.5 0 1 0 0-7zM5.5 16.5l3.5-5.5h6l-3 5.5zM18.5 16.5L15 6h-3M4 10.5l5 .5M15 6h2.5' },
  truck: { name: 'Camion', path: 'M2 6h12v11H2zM14 10h4l4 4v3h-8M6.5 15.5a2 2 0 1 0 0 4a2 2 0 1 0 0-4zM17.5 15.5a2 2 0 1 0 0 4a2 2 0 1 0 0-4z' },
  bus: { name: 'Bus', path: 'M6 3h12a2 2 0 0 1 2 2v13H4V5a2 2 0 0 1 2-2zM4 12h16M7 18v2.5M17 18v2.5M7.5 15h1M15.5 15h1M9 6h6' },
  boat: { name: 'Bateau', path: 'M3 14h18l-2.5 5h-13zM6 14V9h9l3 5M10 9V4.5h3' },
  post: { name: 'Poste fixe', path: 'M4 21V10l8-6l8 6v11zM9.5 21v-6h5v6' },
}

const usageOf = (usage: string) => USAGES[usage] ?? USAGES['']! // usage ajouté par un serveur plus récent

/** L'icône en SVG, pour la carte qui n'est pas dessinée par React. */
export const usageSvg = (usage: string) =>
  `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="${usageOf(usage).path}"/></svg>`

export function UsageIcon({ usage }: { usage: string }) {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d={usageOf(usage).path} />
    </svg>
  )
}

// Regroupement des radios dont les icônes se recouvriraient sur la carte.

/** En dessous de cet écart, en pixels, deux icônes se recouvrent. */
const GAP = 26

type Point = { x: number; y: number }

export type Spot<T> = {
  /** Radios à cet endroit ; la première donne la position. */
  members: T[]
  /** Rang parmi les icônes au même endroit : au-delà de 0, l'icône est décalée pour ne rien cacher. */
  slot: number
}

/**
 * Répartit les radios : chacune rejoint le premier groupe assez proche. Celles d'alone (détresse, bulle ouverte)
 * restent seules, dans cet ordre de priorité, et décalent ce qui se trouve dessous.
 */
export function gather<T>(items: T[], at: (item: T) => Point, alone: ((item: T) => boolean)[] = []): Spot<T>[] {
  const near = (a: Point, b: Point) => Math.hypot(a.x - b.x, a.y - b.y) < GAP
  const spots: (Spot<T> & { at: Point })[] = []
  const add = (item: T) => {
    const p = at(item)
    spots.push({ members: [item], slot: spots.filter(s => near(s.at, p)).length, at: p })
  }
  let rest = items
  for (const test of alone) {
    rest.filter(test).forEach(add)
    rest = rest.filter(item => !test(item))
  }
  const kept = spots.length
  for (const item of rest) {
    const p = at(item)
    const group = spots.find((s, i) => i >= kept && near(s.at, p))
    if (group) group.members.push(item)
    else add(item)
  }
  return spots
}

const SPACING = 36 // pixels entre deux icônes de l'éventail

/**
 * Places de n icônes écartées autour d'un point, en pixels, sur un ou plusieurs cercles. beside : quelque chose se
 * trouve juste à gauche, l'éventail s'ouvre alors en bas à droite.
 */
export function fanOut(n: number, beside: boolean): Point[] {
  const out: Point[] = []
  const arc = beside ? Math.PI * 0.6 : 2 * Math.PI
  for (let radius = 48; out.length < n; radius += SPACING) {
    const room = Math.floor(arc * radius / SPACING) + (beside ? 1 : 0)
    const count = Math.min(room, n - out.length)
    for (let i = 0; i < count; i++) {
      const angle = beside ? arc * i / Math.max(count - 1, 1) : arc * i / count - Math.PI / 2
      out.push({ x: radius * Math.cos(angle), y: radius * Math.sin(angle) })
    }
  }
  return out
}

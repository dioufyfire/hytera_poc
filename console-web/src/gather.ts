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

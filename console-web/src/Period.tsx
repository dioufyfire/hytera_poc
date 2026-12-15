// Choix d'une période, le même pour le tableau de bord et les rapports.

export type Period = { from: string; to: string } // jours AAAA-MM-JJ compris

export const isoDay = (d: Date) => d.toISOString().slice(0, 10)
const daysAgo = (n: number) => isoDay(new Date(Date.now() - n * 86_400_000))
export const lastDays = (n: number): Period => ({ from: daysAgo(n - 1), to: isoDay(new Date()) })

function lastMonth(): Period {
  const now = new Date()
  return { from: isoDay(new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() - 1, 1))), to: isoDay(new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), 0))) }
}

const PRESETS: { name: string; period: () => Period }[] = [
  { name: "Aujourd'hui", period: () => lastDays(1) },
  { name: '7 jours', period: () => lastDays(7) },
  { name: '30 jours', period: () => lastDays(30) },
  { name: 'Mois dernier', period: lastMonth },
]

/** Deux dates et des raccourcis. Les jours sont en temps universel, comme au serveur. */
export function PeriodPicker({ value, onChange }: { value: Period; onChange: (p: Period) => void }) {
  return (
    <>
      <label>Du<input type="date" value={value.from} max={value.to} required onChange={e => e.target.value && onChange({ ...value, from: e.target.value })} /></label>
      <label>Au<input type="date" value={value.to} min={value.from} required onChange={e => e.target.value && onChange({ ...value, to: e.target.value })} /></label>
      {PRESETS.map(p => {
        const period = p.period()
        const active = period.from === value.from && period.to === value.to
        return <button key={p.name} type="button" aria-pressed={active} onClick={() => onChange(period)}>{p.name}</button>
      })}
    </>
  )
}

import { api, type Brand } from './api'

const DEFAULT_TITLE = 'PoC Pro'

/** Luminance relative d'une couleur #rrggbb, de 0 (noir) à 1 (blanc). */
export function luminance(hex: string) {
  const [r, g, b] = [1, 3, 5].map(i => {
    const c = parseInt(hex.slice(i, i + 2), 16) / 255
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  })
  return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!
}

/** Contraste entre la couleur et le blanc, de 1 à 21. Sous 3, un texte de cette couleur se lit mal. */
export const contrastWithWhite = (hex: string) => 1.05 / (luminance(hex) + 0.05)

export const logoUrl = (b: Brand) => (b.logo ? `/api/brand/logo?v=${b.logo}` : '')

/** Applique la couleur, le nom et le logo du client à toute la page. */
export function applyBrand(b: Brand) {
  const root = document.documentElement.style
  root.setProperty('--brand', b.color)
  root.setProperty('--on-brand', luminance(b.color) > 0.4 ? '#111' : '#fff')
  document.title = b.name ? `${b.name}, console radio` : `${DEFAULT_TITLE}, console radio`
  const icon = document.querySelector<HTMLLinkElement>('link[rel=icon]')
  if (icon) icon.href = logoUrl(b) || 'data:,'
}

export async function loadBrand(): Promise<Brand> {
  const b = await api.brand().catch(() => ({ name: '', color: '#0b6478', logo: '' }))
  applyBrand(b)
  return b
}

import { useEffect, useRef, useState } from 'react'
import { api, type Brand } from './api'
import { applyBrand, contrastWithWhite, logoUrl } from './brand'
import { Dialog } from './ui'

const MAX_LOGO = 512 * 1024

/** Nom, couleur et logo du client, montrés sur la console, la page de connexion et les rapports. */
export function BrandDialog({ brand, onSaved, onClose }: { brand: Brand; onSaved: (b: Brand) => void; onClose: () => void }) {
  const [name, setName] = useState(brand.name)
  const [color, setColor] = useState(brand.color)
  const [logo, setLogo] = useState<File | null | 'remove'>(null)
  const [preview, setPreview] = useState(logoUrl(brand))
  const [tooBig, setTooBig] = useState(false)

  useEffect(() => { applyBrand({ ...brand, name, color }) }, [name, color]) // aperçu en direct
  const saved = useRef(false)
  const cancel = () => { if (!saved.current) applyBrand(brand); onClose() } // aussi appelée après l'enregistrement

  const choose = (file: File | undefined) => {
    if (!file) return
    setTooBig(file.size > MAX_LOGO)
    setLogo(file)
    setPreview(URL.createObjectURL(file))
  }
  const save = async () => {
    await api.setBrand({ name: name.trim(), color })
    let result: Brand = { name: name.trim(), color, logo: brand.logo }
    if (logo === 'remove') {
      await api.removeLogo()
      result = { ...result, logo: '' }
    } else if (logo) result = await api.setLogo(logo)
    saved.current = true
    applyBrand(result)
    onSaved(result)
  }

  return (
    <Dialog title="Personnalisation" submit="Enregistrer" onSubmit={save} onClose={cancel}>
      <p className="note">Visibles sur la page de connexion, en haut de la console et sur les rapports.</p>
      <label>
        Nom de la société
        <input value={name} onChange={e => setName(e.target.value)} maxLength={60} autoComplete="organization" placeholder="PoC Pro" />
      </label>
      <label>
        Couleur principale
        <span className="color-field">
          <input type="color" value={color} onChange={e => setColor(e.target.value)} />
          <code>{color}</code>
        </span>
        {contrastWithWhite(color) < 3 && <small className="warning">Couleur claire : les liens et les boutons risquent de mal se lire. Une teinte plus foncée de votre charte conviendra mieux.</small>}
      </label>
      <div className="logo-field">
        <span className="logo-preview">{preview && logo !== 'remove' ? <img src={preview} alt="" /> : <span>Aucun logo</span>}</span>
        <div>
          <label className="file">
            Choisir un logo
            <input type="file" accept="image/png,image/jpeg,image/webp" onChange={e => choose(e.target.files?.[0])} />
          </label>
          {(brand.logo || logo) && logo !== 'remove' && <button type="button" onClick={() => { setLogo('remove'); setTooBig(false) }}>Retirer le logo</button>}
          <small>PNG, JPEG ou WebP, 512 Ko au plus. Un logo carré ou large sur fond transparent rend le mieux.</small>
          {tooBig && <small className="warning">Cette image dépasse 512 Ko : réduisez-la avant de l'envoyer.</small>}
        </div>
      </div>
    </Dialog>
  )
}

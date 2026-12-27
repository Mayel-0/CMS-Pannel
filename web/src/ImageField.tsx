import { createContext, useContext, useEffect, useId, useRef, useState } from 'react'
import { uploadImage, urlImage } from './api'
import { CsrfContext } from './csrf'
import { Icone } from './icones'
import type { Schema } from './schema'

// Sites en blocs : une photo peut être retirée. Ailleurs, le site attend toujours une image.
export const PhotoRetirable = createContext(false)

const MAX_BYTES = 5 << 20 // même limite que le serveur (5 Mo)
const TOO_BIG = "L'image est trop lourde (5 Mo maximum). Choisissez-en une plus légère."

type Props = { label: string; path?: string; schema: Schema; value: unknown; onChange: (v: unknown) => void }

export function ImageField({ label, path, schema, value, onChange }: Props) {
  const id = useId()
  const input = useRef<HTMLInputElement>(null)
  const csrf = useContext(CsrfContext)
  const [preview, setPreview] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const current = typeof value === 'string' ? value : ''
  const stored = current.startsWith('uploads/') ? urlImage(current) : null
  const src = preview ?? stored
  const retirable = useContext(PhotoRetirable)

  useEffect(() => () => { if (preview) URL.revokeObjectURL(preview) }, [preview])

  async function pick(file: File | undefined) {
    if (!file) return
    setError(null)
    if (file.size > MAX_BYTES) return setError(TOO_BIG)
    setBusy(true)
    try {
      const { path: uploaded } = await uploadImage(file, csrf)
      setPreview(URL.createObjectURL(file))
      onChange(uploaded)
    } catch (e) {
      setError(e instanceof Error ? e.message : "L'image n'a pas pu être envoyée.")
    } finally {
      setBusy(false)
    }
  }

  // Le vrai sélecteur de fichier reste dans la page (étiqueté par le libellé), le bouton visible l'ouvre.
  return (
    <div className="champ" data-path={path}>
      <label htmlFor={id} id={`${id}-libelle`} className="champ__libelle">{label}</label>
      <div className="photo">
        {src ? <img src={src} alt={`${preview ? 'Nouvelle image' : 'Image actuelle'} : ${label}`} /> : <span className="photo__vide"><Icone nom="photo" /></span>}
        <div>
          {current && <p className="photo__nom">{current.split('/').pop()}</p>}
          <button type="button" className="bouton-clair" aria-describedby={`${id}-libelle`} disabled={busy} onClick={() => input.current?.click()}>
            <Icone nom="photo" />{current ? 'Changer la photo' : 'Ajouter une photo'}
          </button>
          {current && retirable && <button type="button" className="lien" onClick={() => { setPreview(null); onChange('') }}>Retirer</button>}
        </div>
      </div>
      <input ref={input} id={id} className="sr-only" tabIndex={-1} type="file" accept="image/jpeg,image/png" disabled={busy}
        onChange={(e) => void pick(e.target.files?.[0])} />
      {schema.description && <p className="champ__aide">{schema.description}</p>}
      {busy && <p className="champ__aide" role="status">Envoi de l'image…</p>}
      {error && <p role="alert" className="erreur-champ"><Icone nom="alerte" />{error}</p>}
    </div>
  )
}

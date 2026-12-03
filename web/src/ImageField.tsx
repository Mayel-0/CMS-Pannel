import { useContext, useEffect, useId, useState } from 'react'
import { uploadImage } from './api'
import { CsrfContext } from './csrf'
import type { Schema } from './schema'

const MAX_BYTES = 5 << 20 // même limite que le serveur (5 Mo)
const TOO_BIG = "L'image est trop lourde (5 Mo maximum). Choisissez-en une plus légère."

type Props = { label: string; schema: Schema; value: unknown; onChange: (v: unknown) => void }

export function ImageField({ label, schema, value, onChange }: Props) {
  const id = useId()
  const csrf = useContext(CsrfContext)
  const [preview, setPreview] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const current = typeof value === 'string' ? value : ''
  const stored = current.startsWith('uploads/') ? `/api/${current}` : null

  useEffect(() => () => { if (preview) URL.revokeObjectURL(preview) }, [preview])

  async function pick(file: File | undefined) {
    if (!file) return
    setError(null)
    if (file.size > MAX_BYTES) return setError(TOO_BIG)
    setBusy(true)
    try {
      const { path } = await uploadImage(file, csrf)
      setPreview(URL.createObjectURL(file))
      onChange(path)
    } catch (e) {
      setError(e instanceof Error ? e.message : "L'image n'a pas pu être envoyée.")
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      {preview && <img src={preview} alt={`Aperçu : ${label}`} className="preview" />}
      {stored && !preview && <img src={stored} alt={`Image actuelle : ${label}`} className="preview" />}
      <input id={id} type="file" accept="image/jpeg,image/png" disabled={busy} onChange={(e) => void pick(e.target.files?.[0])} />
      {schema.description && <p className="hint">{schema.description}</p>}
      {busy && <p className="hint" role="status">Envoi de l'image…</p>}
      {error && <p role="alert" className="error">{error}</p>}
    </div>
  )
}

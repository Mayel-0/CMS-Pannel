import { createContext, useContext, useId } from 'react'
import type { ManifestPage } from './api'
import type { Schema } from './schema'

// Champs propres aux sites créés dans le panel : un lien (page du site ou adresse) et une couleur facultative.

type Props = { label: string; path?: string; schema: Schema; value: unknown; onChange: (v: unknown) => void }

// Pages proposées par les champs « lien ».
export const PagesDuSite = createContext<ManifestPage[]>([])

// Ce que la personne écrit → une adresse complète : « exemple.fr », « 05 57 … » ou un email suffisent.
export function normaliserLien(t: string): string {
  const s = t.trim()
  if (s === '' || /^(https?:\/\/|mailto:|tel:|\/|#)/i.test(s)) return s
  if (/^[^\s@/]+@[^\s@/]+\.[a-z]{2,}$/i.test(s)) return `mailto:${s}`
  if (/^\+?[0-9][0-9 .()-]{5,}$/.test(s)) return `tel:${s}`
  if (/^[a-z0-9-]+(\.[a-z0-9-]+)+(\/\S*)?$/i.test(s)) return `https://${s}`
  return s
}

export const LIEN_OK = /^(https?:\/\/\S+|mailto:\S+|tel:[+0-9 .()-]+|\/[A-Za-z0-9/_#-]*|#[A-Za-z0-9_-]+)?$/

export function LienField({ label, path, schema, value, onChange }: Props) {
  const id = useId()
  const pages = useContext(PagesDuSite).filter((p) => p.url)
  const v = typeof value === 'string' ? value : ''
  const faux = !LIEN_OK.test(normaliserLien(v))
  const page = pages.find((p) => p.url === v)
  return (
    <div className="champ" data-path={path}>
      <label htmlFor={id}>{label}</label>
      {pages.length > 0 && (
        <select id={id} value={page ? v : ''} onChange={(e) => onChange(e.target.value)} aria-describedby={`${id}-aide`}>
          <option value="">Une autre adresse</option>
          {pages.map((p) => <option key={p.id} value={p.url}>Page « {p.label} »</option>)}
        </select>
      )}
      {!page && (
        <input id={pages.length ? `${id}-adresse` : id} aria-label={pages.length ? `${label} : adresse` : undefined} type="text" inputMode="url" value={v} maxLength={schema.maxLength}
          placeholder="https://… ou un numéro, un email" aria-invalid={faux || undefined} aria-describedby={`${id}-aide`}
          onChange={(e) => onChange(e.target.value)} onBlur={() => { const n = normaliserLien(v); if (n !== v) onChange(n) }} />
      )}
      {faux
        ? <p id={`${id}-aide`} className="erreur-champ" role="alert">Écrivez une adresse complète, un email ou un numéro de téléphone.</p>
        : schema.description && <p id={`${id}-aide`} className="champ__aide">{schema.description}</p>}
    </div>
  )
}

const HEX = /^#[0-9a-fA-F]{6}$/

export function CouleurField({ label, path, schema, value, onChange }: Props) {
  const id = useId()
  const v = typeof value === 'string' && HEX.test(value) ? value : ''
  return (
    <div className="champ" data-path={path}>
      <label htmlFor={id}>{label}</label>
      <div className="couleur">
        <input id={id} type="color" value={v || '#1f5a41'} onChange={(e) => onChange(e.target.value)} aria-describedby={`${id}-aide`} />
        {v ? <button type="button" className="lien" onClick={() => onChange('')}>Revenir à la couleur de l’ambiance</button> : <span>Couleur de l’ambiance</span>}
      </div>
      <p id={`${id}-aide`} className="champ__aide">{schema.description}</p>
    </div>
  )
}

import { useEffect, useId, useState } from 'react'
import { getPage } from './api'
import { Icone } from './icones'
import { valueAt, type Choix, type Schema } from './schema'

// Liste de valeurs choisies dans une autre page (`x-choix` sur `items`) : une liste déroulante par place,
// nommée par l'élément (« La Landaise »), jamais par sa valeur technique (« landaise »).

type Option = { value: string; label: string }
type Options = { state: 'loading' } | { state: 'error' } | { state: 'ok'; pageLabel: string; options: Option[] }
type Props = { label: string; path: string; schema: Schema; value: unknown; onChange: (v: unknown) => void }

export const ordinal = (n: number, feminin = false) => (n === 1 ? (feminin ? '1re' : '1er') : `${n}e`)

// Options lues dans le contenu enregistré de l'autre page ; les éléments sans valeur sont ignorés.
export function optionsOf(content: unknown, choix: Choix): Option[] {
  const list = valueAt(content, choix.liste)
  if (!Array.isArray(list)) return []
  return list.flatMap((e) => {
    const value = typeof e === 'object' && e !== null ? (e as Record<string, unknown>)[choix.valeur] : undefined
    if (typeof value !== 'string' || value.trim() === '') return []
    const name = (e as Record<string, unknown>)[choix.nom]
    return [{ value, label: typeof name === 'string' && name.trim() ? name.trim() : value }]
  })
}

// Problème d'une place : valeur absente de l'autre page, ou déjà choisie à une place précédente.
export function problemOf(values: string[], i: number, known: Set<string>, pageLabel: string, feminin = false): string | null {
  const v = values[i]
  if (!v) return null
  if (!known.has(v)) return `« ${v} » n’est plus dans « ${pageLabel} ». Choisissez-en une autre ou laissez la place vide.`
  const first = values.indexOf(v)
  return first < i ? `Déjà ${feminin ? 'choisie' : 'choisi'} en ${ordinal(first + 1, true)} position. Choisissez-en une autre.` : null
}

export function ChoiceList({ label, path, schema, value, onChange }: Props) {
  const item = schema.items ?? {}
  const choix = item['x-choix']!
  const id = useId()
  const [opts, setOpts] = useState<Options>({ state: 'loading' })

  useEffect(() => {
    let alive = true
    getPage(choix.page)
      .then((d) => alive && setOpts({ state: 'ok', pageLabel: d.label, options: optionsOf(d.content, choix) }))
      .catch(() => alive && setOpts({ state: 'error' }))
    return () => { alive = false }
  }, [choix.page, choix.liste, choix.valeur, choix.nom])

  const values = (Array.isArray(value) ? value : []).map((v) => (typeof v === 'string' ? v : ''))
  const places = Math.max(schema.maxItems ?? values.length + 1, values.length, 1)
  const noun = (item.title ?? 'choix').toLowerCase()
  // Une place vidée est retirée : les suivantes remontent, la liste reste sans trou.
  const set = (i: number, v: string) => onChange(Array.from({ length: places }, (_, j) => (j === i ? v : values[j] ?? '')).filter(Boolean))
  const known = new Set(opts.state === 'ok' ? opts.options.map((o) => o.value) : values)

  return (
    <fieldset className="groupe">
      <legend>{label}</legend>
      {schema.description && <p className="champ__aide">{schema.description}</p>}
      {opts.state === 'error' && (
        <p className="champ__aide">La liste n’a pas pu être chargée : écrivez l’adresse technique, ou réessayez plus tard.</p>
      )}
      {Array.from({ length: places }, (_, i) => {
        const v = values[i] ?? ''
        const fieldId = `${id}-${i}`
        const problem = opts.state === 'ok' ? problemOf(values, i, known, opts.pageLabel, choix.feminin) : null
        const control = opts.state === 'error' ? (
          <input id={fieldId} type="text" value={v} onChange={(e) => set(i, e.target.value.trim())} />
        ) : (
          <select id={fieldId} value={v} onChange={(e) => set(i, e.target.value)} disabled={opts.state === 'loading'}
            aria-invalid={problem ? true : undefined} aria-describedby={problem ? `${fieldId}-pb` : undefined}>
            <option value="">— Aucun choix —</option>
            {opts.state === 'ok' && opts.options.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
            {v && !(opts.state === 'ok' && known.has(v)) && <option value={v}>{opts.state === 'ok' ? `${v} (introuvable)` : v}</option>}
          </select>
        )
        return (
          <div className="champ" data-path={`${path}.${i}`} key={i}>
            <label htmlFor={fieldId}>{ordinal(i + 1, choix.feminin)} {noun}</label>
            {control}
            {problem && <p id={`${fieldId}-pb`} className="erreur-champ"><Icone nom="alerte" />{problem}</p>}
          </div>
        )
      })}
    </fieldset>
  )
}

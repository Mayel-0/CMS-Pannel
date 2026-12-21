import { useEffect, useId, useState } from 'react'
import { getPage } from './api'
import { Icone } from './icones'
import { choosable } from './produits'
import { type Choix, type Schema } from './schema'

// Liste de valeurs choisies dans une autre page (`x-choix` sur `items`) : une liste déroulante par place,
// nommée par l'élément (« La Landaise »), jamais par sa valeur technique (« landaise »).

type Option = { value: string; label: string }
type Options = { state: 'loading' } | { state: 'error' } | { state: 'ok'; pageLabel: string; options: Option[] }
type Props = { label: string; path: string; schema: Schema; value: unknown; onChange: (v: unknown) => void }

export const ordinal = (n: number, feminin = false) => (n === 1 ? (feminin ? '1re' : '1er') : `${n}e`)

// Options lues dans le contenu enregistré de l'autre page ; les éléments sans valeur sont ignorés.
export function optionsOf(content: unknown, choix: Choix): Option[] {
  return choosable(content, choix).flatMap((e) => {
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

// Options d'un `x-choix`, lues une fois dans l'autre page.
function useOptions(choix: Choix): Options {
  const [opts, setOpts] = useState<Options>({ state: 'loading' })
  useEffect(() => {
    let alive = true
    getPage(choix.page)
      .then((d) => alive && setOpts({ state: 'ok', pageLabel: d.label, options: optionsOf(d.content, choix) }))
      .catch(() => alive && setOpts({ state: 'error' }))
    return () => { alive = false }
  }, [choix.page, choix.liste, choix.valeur, choix.nom, choix.emplacement])
  return opts
}

type SelectProps = { id: string; value: string; opts: Options; problem: string | null; onChange: (v: string) => void }

// Liste déroulante d'une place ; champ texte si la liste n'a pas pu être chargée.
function ChoiceControl({ id, value, opts, problem, onChange }: SelectProps) {
  if (opts.state === 'error') return <input id={id} type="text" value={value} onChange={(e) => onChange(e.target.value.trim())} />
  const known = opts.state === 'ok' && opts.options.some((o) => o.value === value)
  return (
    <select id={id} value={value} onChange={(e) => onChange(e.target.value)} disabled={opts.state === 'loading'}
      aria-invalid={problem ? true : undefined} aria-describedby={problem ? `${id}-pb` : undefined}>
      <option value="">— Aucun choix —</option>
      {opts.state === 'ok' && opts.options.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
      {value && !known && <option value={value}>{opts.state === 'ok' ? `${value} (introuvable)` : value}</option>}
    </select>
  )
}

const LOAD_ERROR = 'La liste n’a pas pu être chargée : écrivez l’adresse technique, ou réessayez plus tard.'

// Une seule valeur choisie dans une autre page (`x-choix` sur un texte) : « Pizza mise en avant ».
export function ChoiceSelect({ label, path, schema, value, onChange }: Props) {
  const choix = schema['x-choix']!
  const id = useId()
  const opts = useOptions(choix)
  const v = typeof value === 'string' ? value : ''
  const known = new Set(opts.state === 'ok' ? opts.options.map((o) => o.value) : [v])
  const problem = opts.state === 'ok' ? problemOf([v], 0, known, opts.pageLabel, choix.feminin) : null
  return (
    <div className="champ" data-path={path}>
      <label htmlFor={id}>{label}</label>
      <ChoiceControl id={id} value={v} opts={opts} problem={problem} onChange={onChange} />
      {problem && <p id={`${id}-pb`} className="erreur-champ"><Icone nom="alerte" />{problem}</p>}
      {opts.state === 'error' && <p className="champ__aide">{LOAD_ERROR}</p>}
      {schema.description && <p className="champ__aide">{schema.description}</p>}
    </div>
  )
}

export function ChoiceList({ label, path, schema, value, onChange }: Props) {
  const item = schema.items ?? {}
  const choix = item['x-choix']!
  const id = useId()
  const opts = useOptions(choix)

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
      {opts.state === 'error' && <p className="champ__aide">{LOAD_ERROR}</p>}
      {Array.from({ length: places }, (_, i) => {
        const v = values[i] ?? ''
        const fieldId = `${id}-${i}`
        const problem = opts.state === 'ok' ? problemOf(values, i, known, opts.pageLabel, choix.feminin) : null
        return (
          <div className="champ" data-path={`${path}.${i}`} key={i}>
            <label htmlFor={fieldId}>{ordinal(i + 1, choix.feminin)} {noun}</label>
            <ChoiceControl id={fieldId} value={v} opts={opts} problem={problem} onChange={(x) => set(i, x)} />
            {problem && <p id={`${fieldId}-pb`} className="erreur-champ"><Icone nom="alerte" />{problem}</p>}
          </div>
        )
      })}
    </fieldset>
  )
}

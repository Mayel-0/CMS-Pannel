// Pages faites de blocs (`x-blocs` à la racine du schéma) : { titre, description, blocs: [{ id, type, … }] }.
// Chaque type de bloc est une définition du schéma (`$defs`), avec son nom, son icône et sa famille.
import { emptyValue } from './FormField'
import { texteBrut } from './riche'
import type { Schema } from './schema'

export type Bloc = { id: string; type: string } & Record<string, unknown>
export type TypeDeBloc = { type: string; nom: string; aide?: string; icone?: string; famille: string; schema: Schema }

export const estEnBlocs = (s: Schema | undefined): boolean => s?.['x-blocs'] === true

export const typesDe = (s: Schema): TypeDeBloc[] =>
  Object.entries(s.$defs ?? {}).filter(([, d]) => d['x-famille']).map(([type, d]) => ({ type, nom: d.title ?? type, aide: d.description, icone: d['x-icone'], famille: d['x-famille'] ?? '', schema: d }))

/** Lecture tolérante : un élément qui n'est pas un bloc est ignoré. */
export function blocsDe(content: unknown): Bloc[] {
  const l = (content as { blocs?: unknown } | null)?.blocs
  return Array.isArray(l) ? l.filter((b): b is Bloc => typeof b === 'object' && b !== null && typeof (b as Bloc).type === 'string') : []
}

/** Champs à remplir d'un bloc : tout sauf son identifiant, son type et son style (onglet « Style »). */
export function champsDe(d: Schema): Schema {
  return { ...d, properties: Object.fromEntries(Object.entries(d.properties ?? {}).filter(([k]) => k !== 'id' && k !== 'type' && k !== 'apparence')) }
}

export function nouvelId(pris: Bloc[]): string {
  const ids = new Set(pris.map((b) => b.id))
  let n = pris.length + 1
  while (ids.has(`b${n}`)) n++
  return `b${n}`
}

// Bloc neuf : vide, avec le premier choix de chaque liste et les cases cochées (« Afficher les horaires »).
export function nouveauBloc(t: TypeDeBloc, pris: Bloc[]): Bloc {
  const out: Bloc = { id: nouvelId(pris), type: t.type }
  for (const [k, s] of Object.entries(champsDe(t.schema).properties ?? {})) {
    out[k] = s.enum ? s.enum[0] : s.type === 'boolean' ? true : emptyValue(s)
  }
  return out
}

const MAX = 48
/** Aperçu d'un bloc dans la liste : son premier texte rempli. */
export function resume(b: Bloc, d: Schema | undefined): string {
  for (const [k, s] of Object.entries(d?.properties ?? {})) {
    const v = b[k]
    if (k === 'id' || k === 'type' || k === 'apparence' || s.enum || s['x-widget'] === 'image' || s['x-widget'] === 'lien') continue
    const t = typeof v === 'string' || s['x-widget']?.startsWith('riche') ? texteBrut(v).replace(/\s+/g, ' ') : ''
    if (t) return t.length > MAX ? `${t.slice(0, MAX - 1)}…` : t
    if (Array.isArray(v) && v.length > 0) return `${v.length} élément${v.length > 1 ? 's' : ''}`
  }
  return ''
}

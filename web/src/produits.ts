// Page catalogue (`x-catalogue` à la racine du schéma) : { categories: [...], produits: [...] }.
// Un produit a une catégorie (son `id`) ; la catégorie dit où il s'affiche sur le site (`emplacement`).
// Les autres pages choisissent un produit par son adresse (`slug`, marqueur `x-choix`), sans le retaper.
import { kindOf, valueAt, type Choix, type Schema } from './schema'

export type Categorie = { id: string; nom: string; titre?: string; emplacement: string }
export type Produit = { nom: string; slug: string; categorie: string; prix: number | null; visible: boolean; photo?: string; prixTexte?: string } & Record<string, unknown>
export type Catalogue = { categories: Categorie[]; produits: Produit[] }

const objet = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v)
const texte = (v: unknown) => (typeof v === 'string' ? v : '')

export const isCatalogue = (s: Schema | undefined): boolean => s?.['x-catalogue'] === true

/** Lecture tolérante du contenu : un élément mal formé est ignoré, jamais une erreur. */
export function catalogueOf(content: unknown): Catalogue {
  const c = objet(content) ? content : {}
  const categories = (Array.isArray(c.categories) ? c.categories : []).filter(objet)
    .map((e) => ({ ...e, id: texte(e.id), nom: texte(e.nom), titre: texte(e.titre), emplacement: texte(e.emplacement) }))
  const produits = (Array.isArray(c.produits) ? c.produits : []).filter(objet).map((e) => ({
    ...e, nom: texte(e.nom), slug: texte(e.slug), categorie: texte(e.categorie),
    prix: typeof e.prix === 'number' ? e.prix : null, visible: e.visible !== false,
  }))
  return { categories, produits }
}

/** « Häagen-Dazs mini cup » → « haagen-dazs-mini-cup » (adresse de page, identifiant). */
export function slugify(t: string): string {
  return t.normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase()
    .replace(/œ/g, 'oe').replace(/æ/g, 'ae').replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 60).replace(/-+$/, '')
}

function unique(base: string, taken: Set<string>): string {
  let v = base || 'element'
  for (let n = 2; taken.has(v); n++) v = `${base || 'element'}-${n}`
  return v
}

/**
 * Remplit les champs `x-auto` encore vides (adresse d'un produit, identifiant d'une catégorie) depuis
 * leur clé source, sans doublon dans la liste. Une valeur déjà posée ne change jamais. Renvoie une copie.
 */
export function fillAuto(schema: Schema, value: unknown): unknown {
  const kind = kindOf(schema)
  if (kind === 'object' && objet(value)) {
    const props = schema.properties ?? {}
    return Object.fromEntries(Object.entries(value).map(([k, v]) => [k, props[k] ? fillAuto(props[k], v) : v]))
  }
  if (kind !== 'array' || !Array.isArray(value)) return value
  const item = schema.items ?? {}
  const autos = Object.entries(item.properties ?? {}).filter(([, s]) => s['x-auto'])
  const inner = value.map((e) => fillAuto(item, e))
  if (autos.length === 0) return inner
  return autos.reduce<unknown[]>((list, [key, s]) => {
    const taken = new Set(list.map((e) => (objet(e) ? texte(e[key]) : '')).filter(Boolean))
    return list.map((e) => {
      if (!objet(e) || texte(e[key]) || !texte(e[s['x-auto']!]).trim()) return e
      const v = unique(slugify(texte(e[s['x-auto']!])), taken)
      taken.add(v)
      return { ...e, [key]: v }
    })
  }, inner)
}

/** Produits proposés par un `x-choix` : ceux des catégories posées à `choix.emplacement`, s'il est donné. */
export function choosable(content: unknown, choix: Choix): unknown[] {
  const list = valueAt(content, choix.liste)
  if (!Array.isArray(list)) return []
  if (!choix.emplacement) return list
  const { categories } = catalogueOf(content)
  const ids = new Set(categories.filter((c) => c.emplacement === choix.emplacement).map((c) => c.id))
  return list.filter((e) => objet(e) && ids.has(texte(e.categorie)))
}

// ——— « Ce produit apparaît à N endroits » ———

export type OtherPage = { id: string; label: string; schema: Schema; content: unknown }
/** Un endroit du site où le produit est choisi : « Page d'accueil › Haut de page : Pizza mise en avant ». */
export type Use = { page: string; text: string }

const ordinal = (n: number) => (n === 1 ? '1re' : `${n}e`)

// Parcourt le schéma d'une page : chaque champ `x-choix` vers `pageId` dont la valeur est `slug`.
// `trail` : titres lisibles depuis la racine (« Haut de page », « Pizza mise en avant »).
function usesIn(page: OtherPage, pageId: string, slug: string): Use[] {
  const out: Use[] = []
  const walk = (s: Schema, v: unknown, trail: string[]) => {
    const choix = s['x-choix'] ?? s.items?.['x-choix']
    if (choix) {
      if (choix.page !== pageId) return
      const where = [page.label, ...trail.slice(0, -1)].join(' › ')
      const field = trail[trail.length - 1] ?? ''
      if (v === slug) out.push({ page: page.id, text: `${where} : ${field}` })
      if (Array.isArray(v)) v.forEach((x, i) => { if (x === slug) out.push({ page: page.id, text: `${where} : ${field} (${ordinal(i + 1)})` }) })
      return
    }
    if (kindOf(s) !== 'object' || !objet(v)) return
    for (const [k, sub] of Object.entries(s.properties ?? {})) walk(sub, v[k], [...trail, sub.title ?? k])
  }
  walk(page.schema, page.content, [])
  return out
}

/** Endroits où un produit est choisi dans les autres pages (par son adresse). */
export function usesOf(pages: OtherPage[], pageId: string, slug: string): Use[] {
  if (!slug) return []
  return pages.filter((p) => p.id !== pageId).flatMap((p) => usesIn(p, pageId, slug))
}

/** Libellé court de l'emplacement (« la carte ») tiré du schéma des catégories. */
export function placeOf(schema: Schema, emplacement: string): string {
  const s = schema.properties?.categories?.items?.properties?.emplacement
  return s?.['x-enumCourts']?.[emplacement] ?? s?.['x-enumLabels']?.[emplacement] ?? emplacement
}

/** Phrase complète : « Ce produit apparaît à 3 endroits : la carte, sa page, … ». */
export function appearsText(places: string[]): string {
  if (places.length === 0) return 'Ce produit n’apparaît nulle part sur le site pour l’instant.'
  const n = places.length
  return `Ce produit apparaît à ${n} endroit${n > 1 ? 's' : ''} : ${places.join(' ; ')}.`
}

/** Nouveau produit, rangé dans `categorie` : ses champs communs, à remplir. */
export const newProduct = (categorie: string): Produit => ({ nom: '', slug: '', categorie, prix: null, visible: true })

/** Champs du produit à afficher pour sa catégorie (`x-emplacements`) ; ni l'adresse ni la catégorie (posées à part). */
export function productFields(item: Schema, emplacement: string | undefined): Schema {
  const props = Object.entries(item.properties ?? {}).filter(([k, s]) =>
    k !== 'categorie' && !s['x-auto'] && (!s['x-emplacements'] || (emplacement !== undefined && s['x-emplacements'].includes(emplacement))))
  return { ...item, properties: Object.fromEntries(props) }
}

/** Déplace l'élément `i` de `list` à la place de `j` (copie). */
export function move<T>(list: T[], i: number, j: number): T[] {
  if (i === j || i < 0 || j < 0 || i >= list.length || j >= list.length) return list
  const out = list.filter((_, k) => k !== i)
  out.splice(j, 0, list[i])
  return out
}

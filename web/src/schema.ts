// Sous-ensemble du JSON Schema que le panel sait afficher, plus les extensions x-… (docs/METHODO-SITE-DYNAMIQUE.md).
type Type = 'string' | 'number' | 'integer' | 'boolean' | 'object' | 'array' | 'null'
export type Schema = {
  type?: Type | Type[]
  title?: string
  description?: string
  properties?: Record<string, Schema>
  items?: Schema
  enum?: string[]
  format?: string
  maxLength?: number
  minimum?: number
  maximum?: number
  'x-widget'?: string
  'x-enumLabels'?: Record<string, string> // libellé affiché pour chaque valeur de `enum`
  'x-niveau'?: 'essentiel' | 'plus' // « plus » : replié sous « Plus de réglages »
  'x-si'?: string // clé sœur : le champ n'apparaît que si elle est remplie
  'x-ajouter'?: string // texte du bouton qui remplace un champ vide (ou ajoute un élément de liste)
  'x-icone'?: string // icône d'une section (propriété de 1er niveau)
  'x-groupes'?: Record<string, Groupe> // groupes déclarés sur un objet ; ses propriétés y entrent par `x-groupe`
  'x-groupe'?: string // groupe (déclaré sur l'objet parent) qui rassemble ce champ avec d'autres
  'x-choix'?: Choix // valeur choisie dans une liste d'une autre page (ex. les pizzas)
  readOnly?: boolean // non modifiable une fois rempli (ex. adresse de page déjà en ligne)
  'x-auto'?: string // valeur créée depuis cette clé sœur au 1er enregistrement (adresse), jamais affichée
  'x-emplacements'?: string[] // catalogue : champ affiché seulement pour ces emplacements de catégorie
  'x-catalogue'?: boolean // page « Produits » : catégories + produits (catalogue.ts)
  'x-enumCourts'?: Record<string, string> // libellé court d'une valeur, dans une phrase (« la carte »)
  'x-blocs'?: boolean // page faite de blocs (blocs.ts)
  'x-familles'?: Record<string, string> // rangement des blocs dans la liste « Ajouter »
  'x-famille'?: string
  $defs?: Record<string, Schema> // un type de bloc = une définition
  uniqueItems?: boolean
  $ref?: string
  'x-cache'?: boolean // ancien réglage, gardé dans le fichier mais plus proposé
  'x-design'?: boolean // page « Design » (design.ts)
  'x-modeles'?: { id: string; nom: string; design: import('./design').Design }[]
  'x-defaut'?: number
  'x-unite'?: 'px' | '%'
  maxItems?: number
}

// Groupe d'affichage : ne change pas le JSON, seulement la façon de présenter les champs.
export type Groupe = { title: string; description?: string; 'x-icone'?: string; 'x-niveau'?: 'essentiel' | 'plus' }

// `liste` de la page `page` : chaque élément donne une option (valeur `valeur`, libellé `nom`).
// `emplacement` (page catalogue) : seulement les produits des catégories posées à cet emplacement du site.
export type Choix = { page: string; liste: string; valeur: string; nom: string; feminin?: boolean; emplacement?: string }

// Section du panneau : une propriété de 1er niveau, ou un groupe de plusieurs (`x-groupes` à la racine).
export type Section = { id: string; title: string; description?: string; icone?: string; plus: boolean; members: [string, Schema][] }

// Découpe un objet en sections, dans l'ordre du schéma ; un groupe prend la place de son 1er champ.
export function sectionsOf(schema: Schema): Section[] {
  const groupes = schema['x-groupes'] ?? {}
  const out: Section[] = []
  for (const [key, sub] of Object.entries(schema.properties ?? {})) {
    if (sub['x-cache']) continue
    const g = sub['x-groupe']
    const def = g ? groupes[g] : undefined
    if (!g || !def) {
      out.push({ id: key, title: sub.title ?? key, description: sub.description, icone: sub['x-icone'], plus: isPlus(key, sub), members: [[key, sub]] })
      continue
    }
    const id = `groupe:${g}`
    const found = out.find((s) => s.id === id)
    if (found) found.members.push([key, sub])
    else out.push({ id, title: def.title, description: def.description, icone: def['x-icone'], plus: def['x-niveau'] === 'plus', members: [[key, sub]] })
  }
  return out
}

// Section ouverte : son identifiant, ou la clé d'un de ses champs (clic dans l'aperçu).
export const findSection = (sections: Section[], idOrKey: string | null) =>
  idOrKey === null ? undefined : sections.find((s) => s.id === idOrKey || s.members.some(([k]) => k === idOrKey))

// Valeur à un chemin pointé (« boutons.messenger ») depuis la racine de la page.
export function valueAt(root: unknown, path: string): unknown {
  return path.split('.').reduce<unknown>((v, k) => (typeof v === 'object' && v !== null ? (v as Record<string, unknown>)[k] : undefined), root)
}

export function kindOf(s: Schema): Exclude<Type, 'null'> {
  if (Array.isArray(s.type)) return s.type[0] as Exclude<Type, 'null'> // texte simple ou mis en forme, nombre ou rien
  if (s.type) return s.type as Exclude<Type, 'null'>
  if (s.properties) return 'object'
  if (s.items) return 'array'
  return 'string'
}

// Sans marqueur, ces clés sont repliées : un site non annoté garde un panneau léger (règle G2).
const PLUS_PAR_DEFAUT = new Set(['alt', 'seo', 'libelles'])

export function isPlus(key: string, s: Schema): boolean {
  return s['x-niveau'] ? s['x-niveau'] === 'plus' : PLUS_PAR_DEFAUT.has(key)
}

// « Rempli » au sens de x-si : un texte non vide, une case cochée, un nombre, une liste non vide.
export function isFilled(v: unknown): boolean {
  if (typeof v === 'string') return v.trim() !== ''
  if (typeof v === 'number') return true
  if (Array.isArray(v)) return v.length > 0
  if (typeof v === 'object' && v !== null && 'riche' in v) return true
  return v === true
}

// `x-si` commençant par « / » : chemin depuis la racine de la page (champ d'une autre partie), sinon clé sœur.
export const isAbsolute = (cond: string) => cond.startsWith('/')

// Champ que celui-ci complète (règle G5) : la clé `x-si`, ou la photo pour une description de photo.
export function complementOf(key: string, s: Schema): string | undefined {
  return s['x-si'] ?? (key === 'alt' ? 'photo' : undefined)
}

const SEUIL_COMPTEUR = 0.8 // compteur affiché à partir de 80 % de la limite (règle G4)

export function counterText(length: number, max: number | undefined): { text: string; full: boolean } | null {
  if (!max || length < max * SEUIL_COMPTEUR) return null
  const left = max - length
  if (left <= 0) return { text: 'Limite atteinte', full: true }
  return { text: `Encore ${left} caractère${left > 1 ? 's' : ''}`, full: false }
}

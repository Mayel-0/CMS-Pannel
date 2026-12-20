// Sous-ensemble du JSON Schema que le panel sait afficher, plus les extensions x-… (docs/METHODO-SITE-DYNAMIQUE.md).
export type Schema = {
  type?: 'string' | 'number' | 'integer' | 'boolean' | 'object' | 'array'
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
}

export function kindOf(s: Schema): Schema['type'] {
  if (s.type) return s.type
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
  return v === true
}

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

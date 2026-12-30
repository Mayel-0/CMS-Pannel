// Texte mis en forme : une simple chaîne tant qu'il n'y a rien de spécial, sinon { riche: [ paragraphe, … ] }, un paragraphe
// étant une liste de morceaux (internal/blocs/texte.go). Fonctions pures ; l'écran est dans TexteRiche.tsx.

export type Attributs = { gras?: true; italique?: true; souligne?: true; barre?: true; taille?: 'petit' | 'grand' | 'tres-grand'; couleur?: string; lien?: string }
export type Morceau = Attributs & { texte: string }
export type Paragraphe = Morceau[]
export type Valeur = string | { riche: Paragraphe[] }
export type Attribut = keyof Attributs

const CLES: Attribut[] = ['gras', 'italique', 'souligne', 'barre', 'taille', 'couleur', 'lien']
export const HEX = /^#[0-9a-fA-F]{6}$/

const attributs = (m: Attributs): Attributs => Object.fromEntries(CLES.filter((k) => m[k]).map((k) => [k, m[k]]))
const pareils = (a: Attributs, b: Attributs) => CLES.every((k) => (a[k] ?? '') === (b[k] ?? ''))

/** Colle les morceaux voisins de même allure et retire les vides. */
export const ranger = (p: Paragraphe): Paragraphe =>
  p.reduce<Paragraphe>((out, m) => {
    const d = out[out.length - 1]
    if (m.texte === '') return out
    if (d && pareils(d, m)) out[out.length - 1] = { ...d, texte: d.texte + m.texte }
    else out.push({ texte: m.texte, ...attributs(m) })
    return out
  }, [])

export function versParagraphes(v: unknown): Paragraphe[] {
  if (typeof v === 'string') return v.replace(/\r\n/g, '\n').split(/\n[ \t]*\n/).map((t) => ranger([{ texte: t }]))
  const l = (v as { riche?: unknown } | null)?.riche
  if (!Array.isArray(l) || l.length === 0) return [[]]
  return l.map((p) => ranger(Array.isArray(p) ? p.filter((m) => typeof m?.texte === 'string') : []))
}

/** Rien de mis en forme : on garde une chaîne, lisible partout et identique à avant. */
export function versValeur(tout: Paragraphe[]): Valeur {
  let fin = tout.length
  while (fin > 1 && tout[fin - 1].length === 0) fin--
  const l = tout.slice(0, fin)
  if (l.every((p) => p.every((m) => CLES.every((k) => !m[k])))) return l.map((p) => p.map((m) => m.texte).join('')).join('\n\n')
  return { riche: l.map(ranger).filter((p) => p.length > 0) }
}

const taille = (p: Paragraphe) => p.reduce((n, m) => n + m.texte.length, 0)
export const longueur = (l: Paragraphe[]) => l.reduce((n, p) => n + taille(p), 0) + 2 * (l.length - 1)
export const texteBrut = (v: unknown): string => (typeof v === 'string' ? v : versParagraphes(v).map((p) => p.map((m) => m.texte).join('')).join(' ')).trim()

// Une position compte les caractères depuis le début, plus un par changement de paragraphe.
type Coupe = { texte: Morceau; debut: number; fin: number }
function coupes(p: Paragraphe, depart: number): Coupe[] {
  let at = depart
  return p.map((m) => { const debut = at; at += m.texte.length; return { texte: m, debut, fin: at } })
}
const departs = (l: Paragraphe[]) => l.reduce<number[]>((d, _, i) => [...d, i === 0 ? 0 : d[i - 1] + taille(l[i - 1]) + 1], [])

/** Change l'allure de debut à fin. `val` vide : retire. */
export function appliquer(l: Paragraphe[], debut: number, fin: number, cle: Attribut, val: string | true | undefined): Paragraphe[] {
  const d = departs(l)
  return l.map((p, i) => ranger(coupes(p, d[i]).flatMap(({ texte: m, debut: a, fin: b }) => {
    const x = Math.max(a, debut) - a, y = Math.min(b, fin) - a
    if (y <= x) return [m]
    const milieu = { ...m, texte: m.texte.slice(x, y), [cle]: val || undefined } as Morceau
    return [{ ...m, texte: m.texte.slice(0, x) }, milieu, { ...m, texte: m.texte.slice(y) }]
  })))
}

export const effacer = (l: Paragraphe[], debut: number, fin: number) => CLES.reduce((x, k) => appliquer(x, debut, fin, k, undefined), l)

/** Allure commune à toute la sélection : ce que montrent les boutons. */
export function etat(l: Paragraphe[], debut: number, fin: number): Attributs {
  const d = departs(l)
  const vus = l.flatMap((p, i) => coupes(p, d[i]).filter((c) => (debut === fin ? c.debut < debut && c.fin >= debut : c.fin > debut && c.debut < fin)).map((c) => c.texte))
  if (vus.length === 0) return {}
  return Object.fromEntries(CLES.filter((k) => vus[0][k] && vus.every((m) => m[k] === vus[0][k])).map((k) => [k, vus[0][k]]))
}

/** Remplace la sélection par un texte brut (coller), à l'allure de l'endroit. */
export function remplacer(l: Paragraphe[], debut: number, fin: number, t: string, uneLigne = false): { l: Paragraphe[]; place: number } {
  const d = departs(l)
  const avantP = l.findIndex((p, i) => debut <= d[i] + taille(p)), apresP = l.findIndex((p, i) => fin <= d[i] + taille(p))
  const i = avantP < 0 ? l.length - 1 : avantP, j = apresP < 0 ? l.length - 1 : apresP
  const gauche = coupes(l[i], d[i]).map((c) => ({ ...c.texte, texte: c.texte.texte.slice(0, Math.max(0, debut - c.debut)) }))
  const droite = coupes(l[j], d[j]).map((c) => ({ ...c.texte, texte: c.texte.texte.slice(Math.max(0, fin - c.debut)) }))
  const allure = etat(l, debut, debut)
  const propre = t.replace(/\r\n?/g, '\n')
  const neufs = uneLigne ? [propre.replace(/\s*\n\s*/g, ' ')] : propre.split(/\n[ \t]*\n/)
  const milieu = neufs.map((x, n): Paragraphe => [...(n === 0 ? gauche : []), { ...allure, texte: x }, ...(n === neufs.length - 1 ? droite : [])])
  const place = debut + neufs.reduce((n, x) => n + x.length, 0) + neufs.length - 1
  return { l: [...l.slice(0, i), ...milieu.map(ranger), ...l.slice(j + 1)], place }
}

/** Mot sous le curseur : sans sélection, les boutons agissent sur lui. */
export function mot(l: Paragraphe[], place: number): [number, number] {
  const t = l.map((p) => p.map((m) => m.texte).join('')).join('\n')
  let a = place, b = place
  while (a > 0 && /\S/.test(t[a - 1])) a--
  while (b < t.length && /\S/.test(t[b])) b++
  return [a, b]
}

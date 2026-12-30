// Design d'un site (content/design/theme.json) : mêmes noms et mêmes calculs que internal/blocs/design.go.
import { createContext } from 'react'

export type Couleurs = { fond: string; surface: string; texte: string; doux: string; accent: string; trait: string }
export type Design = {
  couleurs: Couleurs
  textes: { titres: string; corps: string; taille: number; titre: number; graisse: string; majuscules: boolean; interligne: string }
  formes: { arrondi: number; bordure: number; ombre: string }
  boutons: { forme: string; arrondi: number; bordure: number; taille: string }
  page: { largeur: number; espace: number; haut: string; placement: string; bas: string }
}

export const DESIGN_PAGE = 'design--site'
/** Design enregistré du site ouvert : couleurs proposées dans les blocs et les textes. */
export const DesignContext = createContext<Design | null>(null)

export const ECRITURES: Record<string, string> = {
  bricolage: '"Bricolage Grotesque", sans-serif', atkinson: '"Atkinson Hyperlegible Next", sans-serif', outfit: '"Outfit", sans-serif', nunito: '"Nunito", sans-serif',
  lora: '"Lora", Georgia, serif', playfair: '"Playfair Display", Georgia, serif', caveat: '"Caveat", cursive', systeme: 'system-ui, sans-serif',
  classique: '"Iowan Old Style", "Palatino Linotype", Palatino, Georgia, serif',
}
export const GRAISSES: Record<string, number> = { normale: 450, grasse: 650, 'tres-grasse': 800 }

const rvb = (c: string) => [1, 3, 5].map((i) => parseInt(c.slice(i, i + 2), 16))
const luminance = (c: string) => {
  const [r, v, b] = rvb(c).map((n) => n / 255).map((n) => (n <= 0.03928 ? n / 12.92 : ((n + 0.055) / 1.055) ** 2.4))
  return 0.2126 * r + 0.7152 * v + 0.0722 * b
}
export function contraste(a: string, b: string): number {
  const [x, y] = [luminance(a), luminance(b)].sort((m, n) => n - m)
  return (x + 0.05) / (y + 0.05)
}
export const melange = (a: string, b: string, part: number) => {
  const x = rvb(a), y = rvb(b)
  return `#${x.map((n, i) => Math.round(n + (y[i] - n) * part).toString(16).padStart(2, '0')).join('')}`.toUpperCase()
}
export const LISIBLE = 4.5
export const surCouleur = (c: string) => (contraste(c, '#14181C') >= LISIBLE && contraste(c, '#14181C') > contraste(c, '#FFFFFF') ? '#14181C' : contraste(c, '#FFFFFF') < LISIBLE ? '#000000' : '#FFFFFF')

/** Même teinte, poussée vers le clair ou le foncé juste assez pour se lire sur tous ces fonds. */
export function rendreLisible(texte: string, fonds: string[], seuil = LISIBLE): string {
  const ok = (c: string) => fonds.every((f) => contraste(c, f) >= seuil)
  for (let part = 0; part <= 1.001; part += 0.04) for (const vers of ['#000000', '#FFFFFF']) { const c = melange(texte, vers, Math.min(1, part)); if (ok(c)) return c }
  return surCouleur(fonds[0])
}

export type Souci = { quoi: string; cle: 'texte' | 'doux' | 'accent'; mieux: string }
/** Ce qui se lit mal, avec la couleur corrigée. */
export function soucis(c: Couleurs): Souci[] {
  const fonds = [c.fond, c.surface], out: Souci[] = []
  const voir = (cle: Souci['cle'], sur: string[], seuil: number, quoi: string) => { if (sur.some((f) => contraste(c[cle], f) < seuil)) out.push({ cle, quoi, mieux: rendreLisible(c[cle], sur, cle === 'texte' ? 7 : seuil) }) }
  voir('texte', fonds, LISIBLE, 'Le texte se lit mal sur le fond.')
  voir('doux', fonds, LISIBLE, 'Le texte discret se lit mal sur le fond.')
  voir('accent', [c.fond], 1.6, 'Les boutons se voient à peine sur le fond.')
  return out
}

/** Fond et texte d'un bloc selon son choix. */
export function fondDe(c: Couleurs, nom: string): { fond: string; texte: string; accent: string } {
  if (nom === 'doux') return { fond: c.surface, texte: c.texte, accent: c.accent }
  if (nom === 'accent') return { fond: c.accent, texte: surCouleur(c.accent), accent: surCouleur(c.accent) }
  if (nom === 'inverse') return { fond: c.texte, texte: c.fond, accent: contraste(c.accent, c.texte) >= 3 ? c.accent : c.fond }
  return { fond: c.fond, texte: c.texte, accent: c.accent }
}

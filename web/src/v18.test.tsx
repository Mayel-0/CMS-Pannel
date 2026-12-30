import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { readFileSync } from 'node:fs'
import { useState } from 'react'
import { describe, expect, it } from 'vitest'
import { alleger, Apparence } from './Apparence'
import { blocsDe, nouveauBloc, resume, typesDe } from './blocs'
import { contraste, DesignContext, soucis, surCouleur, type Design } from './design'
import { DesignEditor } from './DesignEditor'
import { appliquer, effacer, etat, longueur, mot, remplacer, texteBrut, versParagraphes, versValeur } from './riche'
import { countChanges } from './usePage'
import type { Schema } from './schema'

const lireSchema = (n: string) => JSON.parse(readFileSync(`../internal/blocs/assets/${n}.schema.json`, 'utf8')) as Schema
const page = lireSchema('page'), theme = lireSchema('theme')
const modeles = theme['x-modeles']!

describe('texte mis en forme', () => {
  it('une chaîne sans mise en forme reste une chaîne, à l’identique', () => {
    for (const t of ['', 'Bonjour', 'Un\ndeux', 'Un\n\ndeux\ntrois', ' espaces ']) expect(versValeur(versParagraphes(t))).toBe(t)
  })
  it('gras sur une partie, puis retiré : la chaîne d’origine revient', () => {
    const l = versParagraphes('Pain chaud\n\nle matin')
    const g = appliquer(l, 5, 13, 'gras', true)
    expect(versValeur(g)).toEqual({ riche: [[{ texte: 'Pain ' }, { texte: 'chaud', gras: true }], [{ texte: 'le', gras: true }, { texte: ' matin' }]] })
    expect(etat(g, 5, 13)).toEqual({ gras: true })
    expect(etat(g, 0, 13)).toEqual({})
    expect(versValeur(appliquer(g, 0, 99, 'gras', undefined))).toBe('Pain chaud\n\nle matin')
    expect(versValeur(effacer(appliquer(g, 0, 4, 'couleur', '#FF0000'), 0, 99))).toBe('Pain chaud\n\nle matin')
  })
  it('coller remplace la sélection, garde l’allure et découpe les paragraphes', () => {
    const l = appliquer(versParagraphes('abc def'), 0, 3, 'gras', true)
    const r = remplacer(l, 3, 7, 'X\n\nY')
    expect(r.place).toBe(6)
    expect(versValeur(r.l)).toEqual({ riche: [[{ texte: 'abcX', gras: true }], [{ texte: 'Y', gras: true }]] })
    expect(versValeur(remplacer(versParagraphes('a'), 1, 1, 'b\nc\n\nd', true).l)).toBe('ab c d')
  })
  it('mot sous le curseur, longueur, texte brut, contenu abîmé', () => {
    const l = versParagraphes('Le pain\n\nchaud')
    expect(mot(l, 5)).toEqual([3, 7])
    expect(mot(l, 9)).toEqual([8, 13])
    expect(longueur(l)).toBe(14)
    expect(texteBrut({ riche: [[{ texte: 'a', gras: true }, { texte: 'b' }]] })).toBe('ab')
    for (const v of [null, 5, {}, { riche: 'x' }, { riche: [null, [null, { texte: 5 }]] }]) expect(texteBrut(v)).toBe('')
  })
})

describe('schémas', () => {
  it('le style et le texte riche ne sont pas des blocs à ajouter ; un bloc neuf n’a pas de style', () => {
    expect(typesDe(page)).toHaveLength(16)
    for (const t of typesDe(page)) expect(nouveauBloc(t, [])).not.toHaveProperty('apparence')
    const duo = typesDe(page).find((t) => t.type === 'duo')!
    expect(resume({ id: 'b1', type: 'duo', titre: { riche: [[{ texte: 'Notre ' }, { texte: 'four', italique: true }]] }, apparence: { fond: 'doux' } }, duo.schema)).toBe('Notre four')
  })
  it('chaque design prêt est complet et lisible', () => {
    for (const m of modeles) {
      expect(soucis(m.design.couleurs), m.id).toEqual([])
      expect(contraste(surCouleur(m.design.couleurs.accent), m.design.couleurs.accent)).toBeGreaterThanOrEqual(4.5)
      for (const [g, s] of Object.entries(theme.properties!)) expect(Object.keys((m.design as unknown as Record<string, object>)[g]).sort(), m.id).toEqual(Object.keys(s.properties!).sort())
    }
  })
})

function BancDesign({ depart = modeles[0].design }: { depart?: Design }) {
  const [v, setV] = useState<unknown>(depart), [vue, setVue] = useState<string | null>(null)
  return <><DesignEditor data={{ id: 'design--site', label: 'Design', schema: theme, content: v }} content={v} view={vue} onView={setVue} onChange={setV} onRetour={() => undefined} prive /><output data-testid="v">{JSON.stringify(v)}</output></>
}
const valeur = () => JSON.parse(screen.getByTestId('v').textContent!)

describe('design du site', () => {
  it('un design prêt, puis une couleur illisible corrigée d’un clic', async () => {
    render(<BancDesign />)
    await userEvent.click(screen.getByRole('button', { name: 'Affiche' }))
    expect(valeur()).toEqual(modeles.find((m) => m.id === 'affiche')!.design)
    expect(screen.getByRole('button', { name: 'Affiche' })).toHaveAttribute('aria-pressed', 'true')
    await userEvent.click(screen.getByRole('button', { name: /^Couleurs/ }))
    const code = screen.getByLabelText('Texte, code couleur')
    await userEvent.clear(code)
    await userEvent.type(code, 'ffee88{Enter}')
    expect(valeur().couleurs.texte).toBe('#FFEE88')
    await userEvent.click(screen.getByRole('button', { name: 'Rendre lisible' }))
    expect(contraste(valeur().couleurs.texte, valeur().couleurs.fond)).toBeGreaterThanOrEqual(4.5)
    await userEvent.type(code, '{Control>}a{/Control}nimp{Enter}')
    expect(valeur().couleurs.texte).toMatch(/^#[0-9A-F]{6}$/)
  })
  it('réglettes bornées, même au clavier', async () => {
    render(<BancDesign />)
    await userEvent.click(screen.getByRole('button', { name: /^Boutons/ }))
    const exact = screen.getByLabelText('Coins arrondis, valeur exacte')
    await userEvent.clear(exact)
    await userEvent.type(exact, '999{Enter}')
    expect(valeur().boutons.arrondi).toBe(40)
    await userEvent.click(screen.getByText('Souligné'))
    expect(valeur().boutons.forme).toBe('souligne')
  })
})

describe('style d’un bloc', () => {
  function Banc() {
    const [v, setV] = useState<unknown>(undefined)
    return <DesignContext.Provider value={modeles[0].design}><Apparence path="blocs.0.apparence" schema={page.$defs!.style} type="texte" value={v} onChange={setV} /><output data-testid="v">{JSON.stringify(v ?? null)}</output></DesignContext.Provider>
  }
  it('ce qu’on touche se détache du site ; tout remettre n’en laisse rien', async () => {
    render(<Banc />)
    expect(screen.queryByText('Tout remettre comme le site')).toBeNull()
    await userEvent.click(screen.getByText('Mes couleurs'))
    expect(valeur()).toEqual({ fond: 'perso', couleurs: { fond: '#E8ECE0' } })
    await userEvent.click(screen.getByText('Au centre'))
    const haut = screen.getByLabelText('En haut, valeur exacte')
    await userEvent.clear(haut)
    await userEvent.type(haut, '0{Enter}')
    expect(valeur()).toMatchObject({ alignement: 'centre', interieur: { haut: 0 } })
    await userEvent.click(screen.getByRole('button', { name: /^Comme le site\s*: En haut/ }))
    expect(valeur()).not.toHaveProperty('interieur')
    await userEvent.click(screen.getByText('Tout remettre comme le site'))
    expect(valeur()).toBeNull()
  })
  it('alleger retire le vide, garde zéro', () => {
    expect(alleger({ a: null, b: '', c: { d: null }, e: { f: 0, g: null } })).toEqual({ e: { f: 0 } })
    expect(alleger({ a: { b: null } })).toBeUndefined()
    expect(countChanges({ x: 1 }, { x: 1, apparence: { fond: 'doux' } })).toBe(1)
    expect(blocsDe({ blocs: [{ type: 'texte', id: 'b1' }, 4] })).toHaveLength(1)
  })
})

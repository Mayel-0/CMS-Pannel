import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { Editor } from './Editor'
import { Fields } from './FormField'
import { counterText, isFilled, isPlus, type Schema } from './schema'

// Règles d'affichage v1.2 (design/v1.2/regles-affichage.md) : G2 à G7, x-icone, sites sans marqueurs.

afterEach(() => vi.unstubAllGlobals())

function Harness({ schema, initial }: { schema: Schema; initial: Record<string, unknown> }) {
  const [v, setV] = useState<unknown>(initial)
  return (
    <>
      <Fields path="s" schema={schema} value={v} onChange={setV} />
      <output data-testid="out">{JSON.stringify(v)}</output>
    </>
  )
}
const out = () => JSON.parse(screen.getByTestId('out').textContent || 'null')
const plusOf = () => screen.getByText('Plus de réglages').closest('details')!

const hero: Schema = {
  type: 'object',
  properties: {
    titre: { type: 'string', title: 'Titre' },
    photo: { type: 'string', title: 'Photo', 'x-widget': 'image' },
    alt: { type: 'string', title: 'Description de la photo' },
    ouvert: { type: 'string', title: 'Phrase quand c’est ouvert', 'x-niveau': 'plus' },
    ferme: { type: 'string', title: 'Phrase quand c’est fermé', 'x-niveau': 'plus' },
    seo: { type: 'object', title: 'Référencement', properties: { t: { type: 'string', title: 'Titre Google' } } },
  },
}

describe('Plus de réglages (G2) et à compléter (G5)', () => {
  it('sans marqueur : alt et seo repliés ; avec x-niveau : replié ; le résumé cite 3 libellés', () => {
    render(<Harness schema={hero} initial={{ titre: 'Bonjour', photo: '', alt: '' }} />)
    expect(plusOf()).not.toHaveAttribute('open')
    expect(within(plusOf()).getByLabelText('Description de la photo')).toBeInTheDocument()
    expect(within(plusOf()).getByText('Référencement')).toBeInTheDocument()
    expect(screen.getByText('Description de la photo, Phrase quand c’est ouvert, Phrase quand c’est fermé…')).toBeInTheDocument()
    expect(plusOf().contains(screen.getByLabelText('Titre'))).toBe(false) // essentiel : hors du pli
    expect(screen.queryByText(/à compléter/)).toBeNull()
  })

  it('photo présente, description vide : pastille « 1 à compléter », qui part une fois remplie', async () => {
    render(<Harness schema={hero} initial={{ titre: 'Bonjour', photo: 'uploads/a.jpg', alt: '' }} />)
    expect(screen.getByText('1 à compléter')).toBeInTheDocument()
    await userEvent.click(screen.getByText('Plus de réglages'))
    await userEvent.type(screen.getByLabelText('Description de la photo'), 'Une pizza')
    expect(screen.queryByText(/à compléter/)).toBeNull()
  })

  it('x-niveau « essentiel » garde une clé alt hors du pli', () => {
    const s: Schema = { type: 'object', properties: { alt: { type: 'string', title: 'Texte', 'x-niveau': 'essentiel' } } }
    render(<Harness schema={s} initial={{}} />)
    expect(screen.getByLabelText('Texte')).toBeInTheDocument()
    expect(screen.queryByText('Plus de réglages')).toBeNull()
  })
})

const pdf: Schema = {
  type: 'object',
  properties: {
    titre: { type: 'string', title: 'Titre' },
    pdf: { type: 'object', title: 'Carte en PDF', properties: {
      lien: { type: 'string', title: 'Fichier PDF', 'x-ajouter': 'Ajouter la carte en PDF' },
      libelle: { type: 'string', title: 'Texte du lien', 'x-si': 'lien' },
      suite: { type: 'string', title: 'Suite de la phrase', 'x-si': 'lien' },
    } },
  },
}

describe('Champs masqués si inutiles (G3, G6)', () => {
  it('lien vide : seul le bouton Ajouter, sans cadre vide ; un clic montre les champs et met le focus dans le premier', async () => {
    const initial = { titre: 'La carte', pdf: { lien: '', libelle: 'Télécharger', suite: '' } }
    render(<Harness schema={pdf} initial={initial} />)
    expect(screen.queryByLabelText('Fichier PDF')).toBeNull()
    expect(screen.queryByLabelText('Texte du lien')).toBeNull()
    expect(screen.queryByRole('group', { name: 'Carte en PDF' })).toBeNull() // G6 : pas de fieldset vide
    await userEvent.click(screen.getByRole('button', { name: 'Ajouter la carte en PDF' }))
    expect(screen.getByLabelText('Fichier PDF')).toHaveFocus()
    expect(screen.getByLabelText('Texte du lien')).toHaveValue('Télécharger') // masqué, jamais effacé
    expect(out()).toEqual(initial) // révéler ne modifie rien
  })

  it('lien rempli : tous les champs visibles, pas de bouton Ajouter', () => {
    render(<Harness schema={pdf} initial={{ titre: '', pdf: { lien: '/uploads/carte.pdf', libelle: '', suite: '' } }} />)
    expect(screen.getByRole('group', { name: 'Carte en PDF' })).toBeInTheDocument()
    expect(screen.getByLabelText('Suite de la phrase')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Ajouter la carte en PDF' })).toBeNull()
  })

  it('x-si sur une case : le champ suit la case cochée', async () => {
    const s: Schema = { type: 'object', properties: {
      promo: { type: 'boolean', title: 'Promotion' },
      texte: { type: 'string', title: 'Texte de la promotion', 'x-si': 'promo' },
    } }
    render(<Harness schema={s} initial={{ promo: false, texte: '' }} />)
    expect(screen.queryByLabelText('Texte de la promotion')).toBeNull()
    await userEvent.click(screen.getByLabelText('Promotion'))
    expect(screen.getByLabelText('Texte de la promotion')).toBeInTheDocument()
  })
})

describe('Liste vide (G7)', () => {
  it('affiche un emplacement vide et le bouton Ajouter pris dans x-ajouter', async () => {
    const s: Schema = { type: 'object', properties: {
      produits: { type: 'array', title: 'Desserts', 'x-ajouter': 'Ajouter un dessert', items: { type: 'object', title: 'Dessert', properties: { nom: { type: 'string', title: 'Nom' } } } },
    } }
    render(<Harness schema={s} initial={{ produits: [] }} />)
    expect(screen.getByText('Rien dans « Desserts » pour l’instant.')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Ajouter un dessert' }))
    expect(out()).toEqual({ produits: [{ nom: '' }] })
    expect(screen.queryByText(/pour l’instant/)).toBeNull()
  })
})

describe('utilitaires des règles', () => {
  it('compteur : rien sous 80 %, puis « Encore n », puis « Limite atteinte »', () => {
    expect(counterText(7, 10)).toBeNull()
    expect(counterText(8, 10)).toEqual({ text: 'Encore 2 caractères', full: false })
    expect(counterText(9, 10)).toEqual({ text: 'Encore 1 caractère', full: false })
    expect(counterText(10, 10)).toEqual({ text: 'Limite atteinte', full: true })
    expect(counterText(3, undefined)).toBeNull()
  })

  it('isFilled et isPlus', () => {
    expect([isFilled(' '), isFilled('a'), isFilled(false), isFilled(true), isFilled([]), isFilled([1]), isFilled(0)]).toEqual([false, true, false, true, false, true, true])
    expect(isPlus('alt', {})).toBe(true)
    expect(isPlus('titre', {})).toBe(false)
    expect(isPlus('titre', { 'x-niveau': 'plus' })).toBe(true)
  })
})

// Éditeur complet : liste des parties, icônes, parties repliées, page sans partie, écran étroit.
const SITE = 'https://site.example'
function stubSite(schema: Schema, content: unknown) {
  const pages = [{ id: 'accueil', label: 'Page d’accueil', url: `${SITE}/` }]
  vi.stubGlobal('fetch', vi.fn((url: string) =>
    Promise.resolve(new Response(JSON.stringify(url === '/api/site' ? { pages } : { ...pages[0], schema, content })))))
}

describe('liste des parties', () => {
  const schema: Schema = { type: 'object', properties: {
    hero: { type: 'object', title: 'Haut de page', description: 'Le grand titre, la photo.', 'x-icone': 'vitrine', properties: { t: { type: 'string', title: 'Titre' } } },
    infos: { type: 'object', title: 'Infos', 'x-icone': 'inconnue', properties: { t: { type: 'string', title: 'Texte' } } },
    seo: { type: 'object', title: 'Référencement Google', properties: { t: { type: 'string', title: 'Titre Google' } } },
  } }

  it('nom + phrase d’aide, parties « plus » repliées en bas, qui s’ouvrent et ramènent le focus', async () => {
    stubSite(schema, { hero: { t: 'a' }, infos: { t: 'b' }, seo: { t: 'c' } })
    render(<Editor csrf="tok" />)
    const hero = await screen.findByRole('button', { name: 'Haut de page Le grand titre, la photo.' })
    expect(hero.querySelector('.etiquette__oeillet svg')).toBeInTheDocument()
    expect(plusOf()).not.toHaveAttribute('open')
    await userEvent.click(screen.getByText('Plus de réglages'))
    await userEvent.click(screen.getByRole('button', { name: 'Référencement Google' }))
    expect(screen.getByLabelText('Titre Google')).toHaveValue('c')
    await userEvent.click(screen.getByRole('button', { name: 'Toutes les parties' }))
    expect(screen.getByRole('button', { name: 'Référencement Google' })).toHaveFocus()
  })

  it('page sans partie modifiable : état vide', async () => {
    stubSite({ type: 'object', properties: {} }, {})
    render(<Editor csrf="tok" />)
    expect(await screen.findByRole('heading', { name: 'Rien à modifier ici pour l’instant' })).toBeInTheDocument()
  })

  it('écran étroit : état, annuler/rétablir et Enregistrer dans le pied, une seule fois', async () => {
    vi.stubGlobal('matchMedia', (q: string) => ({ matches: q === '(max-width: 899px)', addEventListener: () => undefined, removeEventListener: () => undefined }))
    stubSite(schema, { hero: { t: 'a' }, infos: { t: 'b' }, seo: { t: 'c' } })
    render(<Editor csrf="tok" />)
    await screen.findByRole('button', { name: /^Haut de page/ })
    expect(screen.getAllByRole('status')).toHaveLength(1)
    expect(screen.getAllByRole('button', { name: 'Enregistré' })).toHaveLength(1)
    expect(screen.getByRole('banner').querySelector('.enregistrer')).toBeNull()
    expect(screen.getByRole('button', { name: 'Modifier' })).toHaveAttribute('aria-pressed', 'true')
    expect(screen.getByRole('button', { name: 'Mobile' })).toHaveAttribute('aria-pressed', 'true') // aperçu mobile au départ
  })
})

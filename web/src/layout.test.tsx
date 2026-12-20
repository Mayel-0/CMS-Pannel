import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { Editor } from './Editor'
import { previewUrl } from './Preview'
import { countChanges } from './usePage'
import { field, openSection } from './testing'

const SITE = 'https://site.example'
const pages = [
  { id: 'global', label: 'Informations générales', url: `${SITE}/` },
  { id: 'accueil', label: 'Page d’accueil', url: `${SITE}/` },
  { id: 'fiche', label: 'Fiche', url: `${SITE}/carte/margherita` },
]
const page = (id: string) => ({
  ...pages.find((p) => p.id === id)!,
  schema: { type: 'object', properties: {
    hero: { type: 'object', title: 'Haut de page', properties: { title: { type: 'string', title: 'Titre' }, text: { type: 'string', title: 'Texte' } } },
    infos: { type: 'object', title: 'Infos', properties: { tel: { type: 'string', title: 'Téléphone' } } },
  } },
  content: { hero: { title: 'Bonjour', text: 'Salut' }, infos: { tel: '01' } },
})

let calls: { url: string; init?: RequestInit }[]
beforeEach(() => {
  calls = []
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    calls.push({ url, init })
    const body = url === '/api/site' ? { pages } : init?.method === 'PUT' ? { message: 'ok' } : page(url.split('/').pop()!)
    return Promise.resolve(new Response(JSON.stringify(body)))
  }))
})
afterEach(() => vi.unstubAllGlobals())

const puts = () => calls.filter((c) => c.init?.method === 'PUT')

describe('layout de l’éditeur', () => {
  it('affiche la vraie page du site dans l’aperçu et suit le sélecteur', async () => {
    render(<Editor csrf="tok" />)
    expect(await screen.findByTitle('Aperçu : Page d’accueil')).toHaveAttribute('src', `${SITE}/?cms-preview=1`)
    await userEvent.selectOptions(screen.getByLabelText('Page'), 'Fiche')
    expect(await screen.findByTitle('Aperçu : Fiche')).toHaveAttribute('src', `${SITE}/carte/margherita?cms-preview=1`)
  })

  it('Infos du site : en dernier dans le sélecteur, dans le menu et dans la note de la liste', async () => {
    render(<Editor csrf="tok" />)
    await screen.findByRole('button', { name: /^Haut de page/ })
    const options = screen.getAllByRole('option').map((o) => o.textContent)
    expect(options).toEqual(['Page d’accueil', 'Fiche', 'Infos du site'])
    await userEvent.click(screen.getByRole('button', { name: 'Infos du site' })) // note sous la liste
    expect(await screen.findByRole('heading', { name: 'Infos du site', level: 1 })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Infos du site' })).toBeNull() // pas de note sur la page elle-même
    await userEvent.selectOptions(screen.getByLabelText('Page'), 'Page d’accueil')
    await userEvent.click(await screen.findByRole('button', { name: 'Menu' }))
    await userEvent.click(within(document.getElementById('menu-liste')!).getByRole('button', { name: 'Infos du site' }))
    expect(await screen.findByRole('heading', { name: 'Infos du site', level: 1 })).toBeInTheDocument()
  })

  it('Enregistrer de l’en-tête : inactif sans modification, compte les champs modifiés, enregistre', async () => {
    render(<Editor csrf="tok" />)
    await openSection('Haut de page')
    const save = screen.getByRole('button', { name: 'Enregistré' })
    expect(save).toHaveAttribute('aria-disabled', 'true')
    expect(screen.getByRole('status')).toHaveTextContent('Tout est en ligne')
    await userEvent.type(screen.getByLabelText('Titre'), '!!')
    await userEvent.type(screen.getByLabelText('Texte'), '?')
    expect(screen.getByRole('status')).toHaveTextContent('2 modifications pas encore en ligne')
    expect(save).toHaveAccessibleName('Enregistrer') // le nombre est visuel, l'état le dit déjà
    expect(save).toHaveAttribute('aria-disabled', 'false')
    await userEvent.click(save)
    expect(puts()).toHaveLength(1)
    expect(await screen.findByText(/^En ligne à \d+ h \d{2}$/)).toBeInTheDocument()
    expect(save).toHaveAccessibleName('Enregistré')
    expect(save).toHaveAttribute('aria-disabled', 'true')
    expect(screen.getByText('C’est en ligne')).toBeInTheDocument() // toast
  })

  it('Ctrl + S enregistre la page ouverte', async () => {
    render(<Editor csrf="tok" />)
    await userEvent.type(await field('Haut de page', 'Titre'), '!')
    await userEvent.keyboard('{Control>}s{/Control}')
    expect(puts().at(-1)?.url).toBe('/api/pages/accueil')
  })

  it('menu : Échap le ferme et rend le focus au bouton', async () => {
    render(<Editor csrf="tok" />)
    await openSection('Haut de page')
    const menu = screen.getByRole('button', { name: 'Menu' })
    await userEvent.click(menu)
    expect(menu).toHaveAttribute('aria-expanded', 'true')
    await userEvent.keyboard('{Escape}')
    expect(menu).toHaveAttribute('aria-expanded', 'false')
    expect(menu).toHaveFocus()
  })

  it('liste des sections au départ, sans aucun champ ouvert', async () => {
    render(<Editor csrf="tok" />)
    expect(await screen.findByRole('button', { name: 'Haut de page' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Infos' })).toBeInTheDocument()
    expect(screen.queryByLabelText('Titre')).toBeNull()
  })

  it('une section s’ouvre avec un bouton retour qui ramène à la liste', async () => {
    render(<Editor csrf="tok" />)
    await openSection('Haut de page')
    expect(screen.getByRole('heading', { name: 'Haut de page' })).toHaveFocus()
    expect(screen.getByLabelText('Titre')).toHaveValue('Bonjour')
    expect(screen.queryByLabelText('Téléphone')).toBeNull()
    await userEvent.click(screen.getByRole('button', { name: 'Toutes les parties' }))
    expect(screen.getByRole('button', { name: 'Haut de page' })).toHaveFocus()
  })

  it('annuler / rétablir dans l’en-tête', async () => {
    render(<Editor csrf="tok" />)
    const titre = await field('Haut de page', 'Titre')
    const undo = screen.getByRole('button', { name: 'Annuler la dernière modification' })
    const redo = screen.getByRole('button', { name: 'Rétablir la modification' })
    expect(undo).toHaveAttribute('aria-disabled', 'true')
    await userEvent.type(titre, ' !')
    await userEvent.click(undo)
    expect(titre).toHaveValue('Bonjour')
    expect(screen.getByRole('status')).toHaveTextContent('Tout est en ligne')
    await userEvent.click(redo)
    expect(titre).toHaveValue('Bonjour !')
    expect(redo).toHaveAttribute('aria-disabled', 'true')
  })

  it('l’aide ne parle pas de « droite » (onglet Aperçu sur écran étroit)', async () => {
    render(<Editor csrf="tok" />)
    await screen.findByRole('button', { name: /^Haut de page/ })
    expect(screen.queryByText(/à droite/)).toBeNull()
  })
})

describe('utilitaires', () => {
  it('previewUrl refuse les adresses relatives ou non web', () => {
    expect(previewUrl('/')).toBeNull()
    expect(previewUrl('javascript:alert(1)')).toBeNull()
    expect(previewUrl(undefined)).toBeNull()
    expect(previewUrl('https://site.example/#carte')).toBe('https://site.example/?cms-preview=1#carte')
  })

  it('countChanges compte les champs, pas les frappes', () => {
    expect(countChanges({ a: 'x', b: { c: 1 } }, { a: 'x', b: { c: 1 } })).toBe(0)
    expect(countChanges({ a: 'x', b: { c: 1 } }, { a: 'xyz', b: { c: 2 } })).toBe(2)
    expect(countChanges(['a'], ['a', 'b'])).toBe(1)
  })
})

import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { Editor } from './Editor'
import { choosable, fillAuto, move, productFields, slugify, usesOf, type OtherPage } from './produits'
import type { Schema } from './schema'

// v1.4 (MAEL-456) : une seule liste « Produits », catégories, choix d'un produit ailleurs, « apparaît à N endroits ».

let routes: Record<string, unknown>
let puts: { url: string; body: unknown }[]
const json = (v: unknown, status = 200) => new Response(JSON.stringify(v), { status })

beforeEach(() => {
  puts = []
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    if (init?.method === 'PUT') {
      puts.push({ url, body: JSON.parse(init.body as string) })
      return Promise.resolve(json({ message: 'ok' }))
    }
    return Promise.resolve(url in routes ? json(routes[url]) : json({ message: 'Introuvable' }, 404))
  }))
})
afterEach(() => vi.unstubAllGlobals())

const produitsSchema: Schema = {
  type: 'object', 'x-catalogue': true,
  properties: {
    categories: {
      type: 'array', title: 'Catégories',
      items: {
        type: 'object', title: 'Catégorie',
        properties: {
          id: { type: 'string', 'x-auto': 'nom', readOnly: true },
          nom: { type: 'string', title: 'Nom' },
          emplacement: {
            type: 'string', title: 'Où elle s’affiche sur le site', enum: ['carte', 'midi', 'boissons'],
            'x-enumLabels': { carte: 'La carte', midi: 'Le midi', boissons: 'Boissons' },
            'x-enumCourts': { carte: 'la carte', midi: 'le midi', boissons: 'les boissons' },
          },
        },
      },
    },
    produits: {
      type: 'array', title: 'Produits',
      items: {
        type: 'object', title: 'Produit',
        properties: {
          nom: { type: 'string', title: 'Nom' },
          slug: { type: 'string', title: 'Adresse de la page', 'x-auto': 'nom', readOnly: true },
          categorie: { type: 'string', title: 'Catégorie' },
          prix: { type: 'number', title: 'Prix (€)' },
          base: { type: 'string', title: 'Base', enum: ['tomate', 'crème'], 'x-emplacements': ['carte'] },
          visible: { type: 'boolean', title: 'Visible sur le site' },
        },
      },
    },
  },
}
const produits = {
  categories: [
    { id: 'pizzas', nom: 'Pizzas', emplacement: 'carte' },
    { id: 'pocket', nom: 'Pocket', emplacement: 'midi' },
    { id: 'boissons', nom: 'Boissons', emplacement: 'boissons' },
  ],
  produits: [
    { nom: 'Caliente', slug: 'caliente', categorie: 'pizzas', prix: 15.4, base: 'tomate', visible: true },
    { nom: 'Reine', slug: 'reine', categorie: 'pizzas', prix: 10.1, base: 'tomate', visible: true },
    { nom: 'Pocket Reine', slug: 'pocket-reine', categorie: 'pocket', prix: 7, visible: true },
    { nom: 'Cristaline 50 cl / 1,5 L', slug: 'cristaline', categorie: 'boissons', prix: 1, prixTexte: '1 € / 1,70 €', visible: true },
  ],
}
const choixPizza = { page: 'produits', liste: 'produits', valeur: 'slug', nom: 'nom', feminin: true, emplacement: 'carte' }
const accueilSchema: Schema = {
  type: 'object',
  properties: {
    hero: {
      type: 'object', title: 'Haut de page',
      properties: { vedette: { type: 'string', title: 'Pizza mise en avant', 'x-choix': choixPizza }, phrase: { type: 'string', title: 'Petite phrase' } },
    },
    carte: {
      type: 'object', title: 'La carte',
      properties: { vedettes: { type: 'array', title: 'Pizzas en vitrine', maxItems: 3, items: { type: 'string', title: 'Pizza', 'x-choix': choixPizza } } },
    },
  },
}
const accueil = { hero: { vedette: 'caliente', phrase: 'Une des plus demandées' }, carte: { vedettes: ['reine', 'caliente'] } }

const setup = () => {
  routes = {
    '/api/site': { pages: [
      { id: 'accueil', label: 'Page d’accueil', url: 'https://crousty.example/' },
      { id: 'produits', label: 'Produits', url: 'https://crousty.example/#carte', catalogue: true },
    ] },
    '/api/pages/accueil': { id: 'accueil', label: 'Page d’accueil', url: 'https://crousty.example/', schema: accueilSchema, content: accueil },
    '/api/pages/produits': { id: 'produits', label: 'Produits', url: 'https://crousty.example/#carte', schema: produitsSchema, content: produits },
    '/api/history': { entries: [] },
  }
  render(<Editor csrf="tok" />)
}
const openProducts = async () => {
  await userEvent.click(await screen.findByRole('button', { name: 'Produits' }))
  return screen.findByRole('heading', { level: 1, name: 'Produits' })
}
const tabs = () => within(screen.getByRole('group', { name: 'Catégorie affichée' }))
const rowNames = () => [...document.querySelectorAll('.produit__nom')].map((e) => e.textContent)

describe('adresses et identifiants créés au 1er enregistrement (x-auto)', () => {
  it('slugify : accents, signes et espaces', () => {
    expect(slugify('Häagen-Dazs mini cup')).toBe('haagen-dazs-mini-cup')
    expect(slugify('  Œuf & Crème ! ')).toBe('oeuf-creme')
  })
  it('remplit les vides sans doublon, ne touche jamais une valeur posée', () => {
    const out = fillAuto(produitsSchema, {
      categories: [{ id: '', nom: 'Salades', emplacement: 'carte' }],
      produits: [{ nom: 'Reine', slug: 'reine' }, { nom: 'Reine', slug: '' }, { nom: 'Caliente', slug: 'fixe' }, { nom: '', slug: '' }],
    }) as { categories: { id: string }[]; produits: { slug: string }[] }
    expect(out.categories[0].id).toBe('salades')
    expect(out.produits.map((p) => p.slug)).toEqual(['reine', 'reine-2', 'fixe', ''])
  })
})

describe('produits choisis ailleurs', () => {
  it('ne propose que les produits des catégories de l’emplacement demandé', () => {
    expect(choosable(produits, choixPizza).map((p) => (p as { slug: string }).slug)).toEqual(['caliente', 'reine'])
  })
  it('trouve chaque endroit où un produit est choisi, en clair', () => {
    const pages: OtherPage[] = [{ id: 'accueil', label: 'Page d’accueil', schema: accueilSchema, content: accueil }]
    expect(usesOf(pages, 'produits', 'caliente').map((u) => u.text)).toEqual([
      'Page d’accueil › Haut de page : Pizza mise en avant',
      'Page d’accueil › La carte : Pizzas en vitrine (2e)',
    ])
    expect(usesOf(pages, 'produits', 'pocket-reine')).toEqual([])
  })
  it('les champs de pizza ne s’affichent que pour une catégorie de la carte', () => {
    const item = produitsSchema.properties!.produits.items!
    expect(Object.keys(productFields(item, 'carte').properties!)).toEqual(['nom', 'prix', 'base', 'visible'])
    expect(Object.keys(productFields(item, 'midi').properties!)).toEqual(['nom', 'prix', 'visible'])
  })
  it('move déplace sans modifier la liste d’origine', () => {
    const l = ['a', 'b', 'c']
    expect(move(l, 2, 0)).toEqual(['c', 'a', 'b'])
    expect(l).toEqual(['a', 'b', 'c'])
  })
})

describe('liste Produits dans le panel', () => {
  it('séparée des pages, avec ses onglets de catégorie et les prix', async () => {
    setup()
    const page = await screen.findByLabelText('Page')
    expect(within(page).queryByRole('option', { name: 'Produits' })).not.toBeInTheDocument()
    await openProducts()
    expect(tabs().getByRole('button', { name: 'Tout 4' })).toHaveAttribute('aria-pressed', 'true')
    expect(rowNames()).toEqual(['Caliente', 'Reine', 'Pocket Reine', 'Cristaline 50 cl / 1,5 L'])
    expect(screen.getByText('15,40 €')).toBeInTheDocument()
    expect(screen.getByText('1 € / 1,70 €')).toBeInTheDocument()
    await userEvent.click(tabs().getByRole('button', { name: 'Pocket 1' }))
    expect(rowNames()).toEqual(['Pocket Reine'])
    expect(document.body.textContent).not.toMatch(/slug|JSON|référence/i)
  })

  it('fiche : « apparaît à N endroits », prix changé une seule fois', async () => {
    setup()
    await openProducts()
    await userEvent.click(screen.getByRole('button', { name: /^Caliente/ }))
    expect(await screen.findByText(/Ce produit apparaît à 4 endroits : la carte ; sa page à elle ; Page d’accueil › Haut de page : Pizza mise en avant ; Page d’accueil › La carte : Pizzas en vitrine \(2e\)\./)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'crousty.example/carte/caliente' })).toBeInTheDocument()
    expect(screen.queryByLabelText('Adresse de la page')).not.toBeInTheDocument()
    const prix = screen.getByLabelText('Prix (€)')
    await userEvent.clear(prix)
    await userEvent.type(prix, '16')
    await userEvent.click(screen.getByRole('button', { name: /^Enregistrer/ }))
    const body = puts.at(-1)!.body as typeof produits
    expect(puts.at(-1)!.url).toBe('/api/pages/produits')
    expect(body.produits[0]).toMatchObject({ slug: 'caliente', prix: 16 })
  })

  it('ajout dans un onglet : la catégorie est posée, l’adresse créée à l’enregistrement', async () => {
    setup()
    await openProducts()
    await userEvent.click(tabs().getByRole('button', { name: 'Pizzas 2' }))
    await userEvent.click(screen.getByRole('button', { name: /Ajouter un produit/ }))
    expect(screen.getByLabelText('Catégorie')).toHaveValue('pizzas')
    expect(screen.getByText('Sa page sera créée au premier enregistrement, à partir du nom.')).toBeInTheDocument()
    await userEvent.type(screen.getByLabelText('Nom'), 'Végétarienne')
    await userEvent.type(screen.getByLabelText('Prix (€)'), '9.9')
    await userEvent.click(screen.getByRole('button', { name: /^Enregistrer/ }))
    const body = puts.at(-1)!.body as typeof produits
    expect(body.produits[4]).toMatchObject({ nom: 'Végétarienne', slug: 'vegetarienne', categorie: 'pizzas', prix: 9.9, visible: true })
  })

  it('supprimer un produit encore choisi : on prévient d’abord, en clair', async () => {
    setup()
    await openProducts()
    await userEvent.click(screen.getByRole('button', { name: /^Caliente/ }))
    await screen.findByText(/apparaît à 4 endroits/)
    await userEvent.click(screen.getByRole('button', { name: 'Supprimer « Caliente »' }))
    const dialog = screen.getByRole('alertdialog', { name: 'Supprimer « Caliente » ?' })
    expect(dialog).toHaveTextContent('« Caliente » est encore choisi à 2 endroits. Si vous le supprimez, ces endroits resteront vides')
    expect(within(dialog).getByRole('button', { name: 'Garder le produit' })).toHaveFocus()
    await userEvent.click(within(dialog).getByRole('button', { name: 'Garder le produit' }))
    expect(screen.getByRole('heading', { level: 2, name: 'Caliente' })).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Supprimer « Caliente »' }))
    await userEvent.click(screen.getByRole('button', { name: 'Supprimer quand même' }))
    expect(rowNames()).toEqual(['Reine', 'Pocket Reine', 'Cristaline 50 cl / 1,5 L'])
  })

  it('un produit choisi nulle part se supprime sans question', async () => {
    setup()
    await openProducts()
    await userEvent.click(screen.getByRole('button', { name: /^Pocket Reine/ }))
    await screen.findByText('Ce produit apparaît à 1 endroit : le midi.')
    await userEvent.click(screen.getByRole('button', { name: 'Supprimer « Pocket Reine »' }))
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
    expect(rowNames()).not.toContain('Pocket Reine')
  })

  it('monter un produit dans sa catégorie change l’ordre du site', async () => {
    setup()
    await openProducts()
    await userEvent.click(tabs().getByRole('button', { name: 'Pizzas 2' }))
    await userEvent.click(screen.getByRole('button', { name: 'Monter « Reine »' }))
    expect(rowNames()).toEqual(['Reine', 'Caliente'])
  })

  it('catégories : renommer, réordonner ; une catégorie pleine ne se supprime pas', async () => {
    setup()
    await openProducts()
    await userEvent.click(screen.getByRole('button', { name: 'Gérer les catégories' }))
    const pocket = screen.getByRole('group', { name: 'Pocket' })
    await userEvent.click(within(pocket).getByRole('button', { name: 'Supprimer' }))
    expect(screen.getByRole('alert')).toHaveTextContent('« Pocket » contient 1 produit. Changez-les de catégorie')
    await userEvent.click(within(pocket).getByRole('button', { name: 'Monter' }))
    const nom = within(screen.getByRole('group', { name: 'Pocket' })).getByLabelText('Nom')
    await userEvent.clear(nom)
    await userEvent.type(nom, 'Le midi')
    await userEvent.click(screen.getByRole('button', { name: 'Tous les produits' }))
    expect(tabs().getAllByRole('button').map((b) => b.textContent)).toEqual(['Tout 4', 'Le midi 1', 'Pizzas 2', 'Boissons 1'])
  })
})

describe('choisir un produit au lieu de le retaper', () => {
  it('« Pizza mise en avant » propose seulement les pizzas, par leur nom', async () => {
    setup()
    await userEvent.click(await screen.findByRole('button', { name: /^Haut de page/ }))
    const select = await screen.findByLabelText('Pizza mise en avant')
    await vi.waitFor(() => expect(select).not.toBeDisabled())
    expect(within(select).getAllByRole('option').map((o) => o.textContent)).toEqual(['— Aucun choix —', 'Caliente', 'Reine'])
    expect(select).toHaveValue('caliente')
  })
})

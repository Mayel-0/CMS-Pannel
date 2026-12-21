import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { problemOf } from './ChoiceField'
import { Editor } from './Editor'
import { since, time } from './EditorHeader'
import { Fields, PageValues } from './FormField'
import { warningText } from './LeaveWarning'
import { findSection, sectionsOf, type Schema } from './schema'
import { openSection } from './testing'

// v1.3 (MAEL-455) : groupes, x-si absolu, pizzas en vitrine, lecture seule, nom du client, contact, heure, icônes.

type Routes = Record<string, unknown>
let routes: Routes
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

const globalSchema: Schema = {
  type: 'object',
  'x-groupes': {
    commerce: { title: 'Votre commerce', description: 'Nom, logo, téléphone.', 'x-icone': 'vitrine' },
    boutons: { title: 'Boutons et réseaux', 'x-icone': 'panneau' },
    bas: { title: 'Bas de page', 'x-niveau': 'plus' },
  },
  properties: {
    nom: { type: 'string', title: 'Nom', 'x-groupe': 'commerce' },
    telephone: { type: 'string', title: 'Téléphone', 'x-groupe': 'commerce' },
    adresse: { type: 'object', title: 'Adresse', properties: { rue: { type: 'string', title: 'Rue' } } },
    messenger: { type: 'string', title: 'Lien Messenger', 'x-groupe': 'boutons' },
    boutons: {
      type: 'object', title: 'Textes des boutons', 'x-groupe': 'boutons',
      properties: {
        appeler: { type: 'string', title: 'Bouton appeler', 'x-si': '/telephone' },
        messenger: { type: 'string', title: 'Bouton Messenger', 'x-si': '/messenger' },
      },
    },
    mention: { type: 'string', title: 'Mention', 'x-groupe': 'bas' },
  },
}
const globalContent = { nom: 'Croustill', telephone: '05 57 00 00 00', adresse: { rue: '1 rue' }, messenger: '', boutons: { appeler: 'Appeler', messenger: 'Écrire' }, mention: 'x' }

const site = (extra: Record<string, unknown> = {}) => ({ pages: [{ id: 'global', label: 'Infos du site' }], ...extra })

describe('sections groupées (x-groupes)', () => {
  it('regroupe dans l’ordre du schéma, un groupe à la place de son 1er champ', () => {
    const s = sectionsOf(globalSchema)
    expect(s.map((x) => x.title)).toEqual(['Votre commerce', 'Adresse', 'Boutons et réseaux', 'Bas de page'])
    expect(s[0].members.map(([k]) => k)).toEqual(['nom', 'telephone'])
    expect(s[3].plus).toBe(true)
    expect(findSection(s, 'boutons')?.id).toBe('groupe:boutons') // clic dans l'aperçu sur un champ du groupe
  })

  it('sans x-groupes : une section par clé (site non annoté)', () => {
    const { 'x-groupes': _, ...bare } = globalSchema
    expect(sectionsOf(bare)).toHaveLength(6)
  })

  it('une partie groupée modifie chaque clé à sa place, sans changer la structure du JSON', async () => {
    routes = { '/api/site': site(), '/api/pages/global': { id: 'global', label: 'Infos du site', schema: globalSchema, content: globalContent }, '/api/history': { entries: [] } }
    render(<Editor csrf="tok" />)
    await openSection('Votre commerce')
    expect(screen.getByText('Nom, logo, téléphone.')).toBeInTheDocument()
    await userEvent.type(screen.getByLabelText('Nom'), '!')
    await userEvent.click(screen.getByRole('button', { name: /^Enregistrer/ }))
    expect(puts.at(-1)!.body).toEqual({ ...globalContent, nom: 'Croustill!' })
  })

  it('x-si absolu : lien Messenger vide, les textes Messenger disparaissent ; rempli, ils reviennent', async () => {
    routes = { '/api/site': site(), '/api/pages/global': { id: 'global', label: 'Infos du site', schema: globalSchema, content: globalContent }, '/api/history': { entries: [] } }
    render(<Editor csrf="tok" />)
    await openSection('Boutons et réseaux')
    expect(screen.queryByLabelText('Bouton Messenger')).toBeNull()
    expect(screen.getByLabelText('Bouton appeler')).toBeInTheDocument() // téléphone rempli, dans une autre partie
    await userEvent.type(screen.getByLabelText('Lien Messenger'), 'https://m.me/x')
    expect(screen.getByLabelText('Bouton Messenger')).toHaveValue('Écrire') // masqué, jamais effacé
  })
})

describe('groupe dans un objet (Repères sur la carte)', () => {
  it('pose les champs du groupe dans un cadre légendé', () => {
    const s: Schema = {
      type: 'object', 'x-groupes': { reperes: { title: 'Repères sur la carte' } },
      properties: { nom: { type: 'string', title: 'Nom' }, mix: { type: 'boolean', title: 'Mix', 'x-groupe': 'reperes' }, fromage: { type: 'boolean', title: 'Fromagère', 'x-groupe': 'reperes' } },
    }
    render(<Fields path="p" schema={s} value={{ nom: 'A', mix: true, fromage: false }} onChange={() => undefined} />)
    const cadre = screen.getByRole('group', { name: 'Repères sur la carte' })
    expect(within(cadre).getByLabelText('Mix')).toBeChecked()
    expect(within(cadre).getByLabelText('Fromagère')).not.toBeChecked()
    expect(within(cadre).queryByLabelText('Nom')).toBeNull()
  })
})

describe('lecture seule (slug)', () => {
  const s: Schema = { type: 'object', properties: { slug: { type: 'string', title: 'Adresse de la page', readOnly: true } } }
  it('déjà remplie : non modifiable', () => {
    render(<Fields path="p" schema={s} value={{ slug: 'landaise' }} onChange={() => undefined} />)
    expect(screen.getByLabelText('Adresse de la page')).toHaveAttribute('readonly')
  })
  it('nouvel élément (vide) : modifiable', () => {
    render(<Fields path="p" schema={s} value={{ slug: '' }} onChange={() => undefined} />)
    expect(screen.getByLabelText('Adresse de la page')).not.toHaveAttribute('readonly')
  })
})

describe('pizzas en vitrine (x-choix)', () => {
  const vedettes: Schema = {
    type: 'object',
    properties: {
      vedettes: { type: 'array', title: 'Pizzas en vitrine', maxItems: 3, items: { type: 'string', title: 'Pizza', 'x-choix': { page: 'pizzas', liste: 'pizzas', valeur: 'slug', nom: 'nom', feminin: true } } },
    },
  }
  const pizzas = { id: 'pizzas', label: 'Les pizzas', schema: {}, content: { pizzas: [{ slug: 'landaise', nom: 'La Landaise' }, { slug: 'espagnole', nom: 'L’Espagnole' }] } }

  function Harness({ initial }: { initial: unknown }) {
    const [v, setV] = useState<unknown>(initial)
    return (
      <>
        <PageValues.Provider value={v}><Fields path="carte" schema={vedettes} value={v} onChange={setV} /></PageValues.Provider>
        <output data-testid="out">{JSON.stringify(v)}</output>
      </>
    )
  }
  const out = () => JSON.parse(screen.getByTestId('out').textContent || 'null')

  it('3 listes nommées par la pizza ; choisir enregistre le slug', async () => {
    routes = { '/api/pages/pizzas': pizzas }
    render(<Harness initial={{ vedettes: ['landaise'] }} />)
    const first = await screen.findByLabelText('1re pizza')
    expect(await within(first).findByRole('option', { name: 'La Landaise' })).toBeInTheDocument()
    expect(first).toHaveValue('landaise')
    expect(screen.getByLabelText('3e pizza')).toHaveValue('')
    await userEvent.selectOptions(screen.getByLabelText('2e pizza'), 'L’Espagnole')
    expect(out()).toEqual({ vedettes: ['landaise', 'espagnole'] })
    await userEvent.selectOptions(screen.getByLabelText('1re pizza'), '— Aucun choix —')
    expect(out()).toEqual({ vedettes: ['espagnole'] }) // place vidée : la suivante remonte
  })

  it('pizza absente ou en double : signalée sous la liste concernée', async () => {
    routes = { '/api/pages/pizzas': pizzas }
    render(<Harness initial={{ vedettes: ['landaise', 'disparue', 'landaise'] }} />)
    expect(await screen.findByText(/« disparue » n’est plus dans « Les pizzas »/)).toBeInTheDocument()
    expect(screen.getByText(/Déjà choisie en 1re position/)).toBeInTheDocument()
    expect(screen.getByLabelText('2e pizza')).toHaveAttribute('aria-invalid', 'true')
    expect(screen.getByLabelText('1re pizza')).not.toHaveAttribute('aria-invalid')
  })

  it('liste des pizzas indisponible : champs texte, la page reste utilisable', async () => {
    routes = {}
    render(<Harness initial={{ vedettes: ['landaise'] }} />)
    expect(await screen.findByText(/La liste n’a pas pu être chargée/)).toBeInTheDocument()
    expect(screen.getByLabelText('1re pizza')).toHaveValue('landaise')
  })

  it('problemOf : rien à signaler pour une place vide', () => {
    expect(problemOf(['', 'a'], 0, new Set(['a']), 'P')).toBeNull()
  })
})

describe('en-tête, contact et heure', () => {
  const accueil = { id: 'accueil', label: 'Accueil', schema: { type: 'object', properties: {} }, content: {} }

  it('nom du client dans l’en-tête, entier au survol', async () => {
    const long = 'Croustill’ Pizza, pizzeria artisanale de Saint-Denis-de-Pile'
    routes = { '/api/site': { pages: [{ id: 'accueil', label: 'Accueil' }], name: long }, '/api/pages/accueil': accueil, '/api/history': { entries: [] } }
    render(<Editor csrf="tok" />)
    expect(await screen.findByTitle(long)).toHaveClass('entete__client')
  })

  it('état vide : « Écrire à Maël » vers l’adresse de la configuration ; sans adresse, pas de bouton', async () => {
    routes = { '/api/site': { pages: [{ id: 'accueil', label: 'Accueil' }], contact: 'mael@example.fr' }, '/api/pages/accueil': accueil, '/api/history': { entries: [] } }
    const { unmount } = render(<Editor csrf="tok" />)
    expect(await screen.findByRole('link', { name: 'Écrire à Maël' })).toHaveAttribute('href', 'mailto:mael@example.fr')
    unmount()
    routes['/api/site'] = { pages: [{ id: 'accueil', label: 'Accueil' }] }
    render(<Editor csrf="tok" />)
    await screen.findByText('Rien à modifier ici pour l’instant')
    expect(screen.queryByRole('link', { name: 'Écrire à Maël' })).toBeNull()
  })

  it('dès l’ouverture : « depuis » l’heure du dernier enregistrement de la page, lue dans l’historique', async () => {
    const at = new Date(Date.now() - 60_000)
    routes = {
      '/api/site': { pages: [{ id: 'accueil', label: 'Accueil' }] }, '/api/pages/accueil': { ...accueil, schema: { type: 'object', properties: { t: { type: 'string' } } }, content: { t: 'a' } },
      '/api/history': { entries: [{ date: at.toISOString(), page: 'accueil' }, { date: new Date(Date.now() - 864e5).toISOString(), page: 'accueil' }] },
    }
    render(<Editor csrf="tok" />)
    expect(await screen.findByText(`depuis ${time(at)}`, { exact: false })).toBeInTheDocument()
  })

  it('heure de Paris, quel que soit le fuseau de l’ordinateur', () => {
    expect(time(new Date('2026-12-21T13:32:00Z'))).toBe('14 h 32')
    expect(time(new Date('2026-07-01T07:05:00Z'))).toBe('9 h 05')
    expect(since(new Date('2026-12-18T10:00:00Z'), new Date('2026-12-21T10:00:00Z'))).toBe('depuis le 18 décembre')
    expect(since(new Date('2026-12-21T23:30:00Z'), new Date('2026-12-22T08:00:00Z'))).toBe('depuis 0 h 30') // le 21 en UTC, mais déjà le 22 à Paris
  })
})

describe('Partir sans enregistrer ?', () => {
  it('donne le nombre de modifications, accordé', () => {
    expect(warningText(2)).toBe('Vos 2 modifications ne sont pas en ligne. Si vous partez maintenant, elles seront perdues.')
    expect(warningText(1)).toBe('Votre modification n’est pas en ligne. Si vous partez maintenant, elle sera perdue.')
  })
})

import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { readFileSync } from 'node:fs'
import { useState } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { App } from './App'
import { ouvrirSite, type PageData } from './api'
import { BlocEditor } from './BlocEditor'
import { blocsDe, nouveauBloc, resume, typesDe } from './blocs'
import { normaliserLien } from './champs'
import type { Schema } from './schema'

// Le vrai schéma du panel : les tests suivent les blocs réellement proposés.
const schema = JSON.parse(readFileSync('../internal/blocs/assets/page.schema.json', 'utf8')) as Schema

type Routes = Record<string, unknown>
const appels: { method: string; url: string; body: unknown }[] = []
function serveur(routes: Routes) {
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    const method = init?.method ?? 'GET'
    appels.push({ method, url, body: typeof init?.body === 'string' ? JSON.parse(init.body) : init?.body })
    const r = routes[`${method} ${url}`] ?? routes[url.split('?')[0]]
    return Promise.resolve(new Response(JSON.stringify(r ?? { message: 'non' }), { status: r ? 200 : 404 }))
  }))
}
beforeEach(() => { appels.length = 0; history.replaceState(null, '', '/') })
afterEach(() => { vi.unstubAllGlobals(); ouvrirSite('') })

const session = { csrf: 'c', email: 'a@test.fr' }
const site = { id: 'demo-1', nom: 'Démo', mode: 'fichiers', public: false, pages: 1, constructeur: true }
const page: PageData = { id: 'accueil', label: 'Accueil', url: '/', schema, content: { titre: '', description: '', blocs: [{ id: 'b1', type: 'titre', texte: 'Bonjour', niveau: 'grand' }] } }
const manifeste = { pages: [{ id: 'accueil', label: 'Accueil', url: '/', blocs: true }, { id: 'global', label: 'Infos du site' }], constructeur: true, gerer: true, name: 'Démo', id: 'demo-1' }

describe('qui arrive où', () => {
  const editeur = { '/api/session': session, '/api/site': manifeste, '/api/pages/accueil': page, '/api/history': { entries: [] }, '/api/apercu': { html: '<main></main>', variables: {} } }

  it('client : directement sur son site, sans rien du studio', async () => {
    serveur({ ...editeur, '/api/moi': { email: 'a@test.fr', role: 'client' }, '/api/site': { ...manifeste, gerer: undefined } })
    render(<App />)
    expect(await screen.findByRole('heading', { name: 'Accueil' })).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Menu' }))
    expect(screen.queryByText('Vos sites')).toBeNull()
    expect(screen.queryByRole('button', { name: 'Pages' })).toBeNull()
    expect(appels.every((a) => !a.url.includes('site='))).toBe(true)
  })

  it('rôle illisible : écran du client, le plus restreint', async () => {
    serveur(editeur)
    render(<App />)
    expect(await screen.findByRole('heading', { name: 'Accueil' })).toBeInTheDocument()
    expect(screen.queryByText('Vos sites')).toBeNull()
  })

  it('créateur : ses sites, puis l’éditeur du site choisi ; pas de « Comptes »', async () => {
    serveur({ ...editeur, '/api/moi': { email: 'a@test.fr', role: 'createur', sites: [site], modeles: [], limites: { sites: 2 }, github: { login: '', appareil: false } } })
    render(<App />)
    await userEvent.click(await screen.findByRole('button', { name: /^Modifier\s*Démo$/ }))
    expect(await screen.findByRole('heading', { name: 'Accueil' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Comptes' })).toBeNull()
    expect(appels.filter((a) => /api\/(site|pages|history|apercu)/.test(a.url)).every((a) => a.url.endsWith('?site=demo-1'))).toBe(true)
  })

  it('connecter GitHub pendant la création garde ce qui est déjà saisi', async () => {
    serveur({ '/api/session': session, '/api/moi': { email: 'a@test.fr', role: 'createur', sites: [], modeles: [], limites: { sites: 2 }, github: { login: '', appareil: false } }, '/api/github': { login: 'moi-gh' }, '/api/github/depots': { depots: [] } })
    const { container } = render(<App />)
    await userEvent.click(await screen.findByRole('button', { name: 'Créer un site' }))
    await userEvent.type(screen.getByLabelText('Nom du site'), 'Mon site')
    await userEvent.click(screen.getByLabelText(/Dans un dépôt GitHub/))
    await userEvent.type(screen.getByLabelText('Jeton GitHub'), 'ghp_x{Enter}')
    expect(await screen.findByText('moi-gh')).toBeInTheDocument()
    expect(screen.getByLabelText('Nom du site')).toHaveValue('Mon site')
    expect(container.querySelector('form form')).toBeNull()
    expect(appels.some((a) => a.method === 'POST' && a.url === '/api/sites')).toBe(false)
  })

  it('lien d’activation : code prérempli et retiré de l’adresse', async () => {
    history.replaceState(null, '', '/#activation=abc123&email=a%40test.fr')
    serveur({ '/api/options': { inscription: true, local: false } })
    render(<App />)
    expect(await screen.findByLabelText('Code d’activation')).toHaveValue('abc123')
    expect(screen.getByLabelText('Adresse email')).toHaveValue('a@test.fr')
    expect(location.hash).toBe('')
  })

  it('inscription proposée seulement si le serveur l’ouvre', async () => {
    serveur({ '/api/options': { inscription: false, local: false } })
    render(<App />)
    await screen.findByRole('heading', { name: 'Connexion' })
    expect(screen.queryByRole('button', { name: 'Créer un compte' })).toBeNull()
  })

  it('aperçu : cadre sans script', async () => {
    serveur({ ...editeur, '/api/moi': { role: 'client' } })
    render(<App />)
    expect((await screen.findByTitle('Aperçu : Accueil')).getAttribute('sandbox')).toBe('allow-same-origin')
  })
})

describe('blocs', () => {
  function Banc() {
    const [content, setContent] = useState(page.content)
    const [view, setView] = useState<string | null>(null)
    return <><BlocEditor data={page} label="Accueil" content={content} view={view} onView={setView} onChange={setContent} onSurvol={() => undefined} /><output>{JSON.stringify(content)}</output></>
  }
  const contenu = () => blocsDe(JSON.parse(document.querySelector('output')!.textContent!))

  it('ajouter, remplir, déplacer, dupliquer et retirer', async () => {
    render(<Banc />)
    await userEvent.click(screen.getByRole('button', { name: 'Ajouter un bloc' }))
    await userEvent.click(screen.getByRole('button', { name: /^Texte\s*Un ou/ }))
    await userEvent.type(screen.getByLabelText('Texte', { selector: 'textarea' }), 'Coucou')
    await userEvent.click(screen.getByRole('button', { name: /Tous les blocs/ }))
    await userEvent.click(screen.getByRole('button', { name: 'Monter « Texte »' }))
    expect(contenu().map((b) => [b.type, b.texte])).toEqual([['texte', 'Coucou'], ['titre', 'Bonjour']])
    await userEvent.click(screen.getByRole('button', { name: /^Titre\s*Bonjour/ }))
    await userEvent.click(screen.getByRole('button', { name: 'Dupliquer' }))
    expect(new Set(contenu().map((b) => b.id)).size).toBe(3)
    await userEvent.click(screen.getByRole('button', { name: 'Retirer ce bloc' }))
    expect(contenu()).toHaveLength(2)
  })

  it('chercher un bloc sans accent', async () => {
    render(<Banc />)
    await userEvent.click(screen.getByRole('button', { name: 'Ajouter un bloc' }))
    await userEvent.type(screen.getByLabelText('Chercher un bloc'), 'etiquettes')
    await waitFor(() => expect(within(screen.getByRole('list')).getAllByRole('button')).toHaveLength(1))
  })

  it('chaque type : identifiant et type cachés, listes déroulantes déjà choisies', () => {
    for (const t of typesDe(schema)) {
      const b = nouveauBloc(t, [])
      expect(b.type).toBe(t.type)
      for (const [k, s] of Object.entries(t.schema.properties ?? {})) if (s.enum) expect(s.enum).toContain(b[k])
      expect(resume(b, t.schema)).toBe('')
    }
  })
})

describe('liens', () => {
  it.each([
    ['exemple.fr', 'https://exemple.fr'], ['exemple.fr/page?x=1', 'https://exemple.fr/page?x=1'], ['a@b.fr', 'mailto:a@b.fr'],
    ['05 57 40 13 87', 'tel:05 57 40 13 87'], ['/contact', '/contact'], ['https://a.fr', 'https://a.fr'], ['', ''], ['javascript:alert(1)', 'javascript:alert(1)'],
  ])('%s → %s', (saisi, attendu) => expect(normaliserLien(saisi)).toBe(attendu))
})

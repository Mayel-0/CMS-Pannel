import { act, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { Editor } from './Editor'
import { field, openSection } from './testing'

const SITE = 'https://site.example'
const pages = [{ id: 'accueil', label: 'Accueil', url: `${SITE}/` }]
const page = {
  ...pages[0],
  schema: { type: 'object', properties: {
    hero: { type: 'object', title: 'Haut de page', properties: { titre: { type: 'string', title: 'Titre' } } },
    infos: { type: 'object', title: 'Infos', properties: { tel: { type: 'string', title: 'Téléphone' } } },
  } },
  content: { hero: { titre: 'Bonjour' }, infos: { tel: '01' } },
}

let calls: { url: string; init?: RequestInit }[]
beforeEach(() => {
  calls = []
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    calls.push({ url, init })
    return Promise.resolve(new Response(JSON.stringify(url === '/api/site' ? { pages } : page)))
  }))
})
afterEach(() => vi.unstubAllGlobals())

// Ouvre l'éditeur et simule le site qui annonce son pont (« cms:pret »).
async function ouvrir() {
  render(<Editor csrf="tok" />)
  const frame = (await screen.findByTitle('Aperçu : Accueil')) as HTMLIFrameElement
  // jsdom remplace la fenêtre du cadre juste après l'avoir posé : attendre qu'elle ne change plus.
  await waitFor(async () => { const w = frame.contentWindow; await new Promise((r) => setTimeout(r, 30)); expect(frame.contentWindow === w).toBe(true) })
  const site = frame.contentWindow!
  const post = vi.spyOn(site, 'postMessage').mockImplementation(() => undefined)
  const fromSite = (data: unknown, origin = SITE, source: Window | null = site) =>
    act(() => { window.dispatchEvent(new MessageEvent('message', { data, origin, source })) })
  fromSite({ type: 'cms:pret' })
  await waitFor(() => expect(post).toHaveBeenCalled())
  return { post, fromSite }
}

describe('aperçu en direct (pont panel → site)', () => {
  it('ouvrir une section fait défiler l’aperçu jusqu’à elle, sans étiquette', async () => {
    const { post } = await ouvrir()
    await openSection('Infos')
    await waitFor(() => expect(post).toHaveBeenCalledWith({ type: 'cms:actif', chemin: 'accueil.infos', libelle: '' }, SITE))
  })

  it('écran étroit : passer à l’onglet Aperçu renvoie le repère pour que le site défile', async () => {
    vi.stubGlobal('matchMedia', (q: string) => ({ matches: q === '(max-width: 899px)', addEventListener: () => undefined, removeEventListener: () => undefined }))
    const { post } = await ouvrir()
    await userEvent.click(await field('Haut de page', 'Titre'))
    post.mockClear()
    await userEvent.click(screen.getByRole('button', { name: 'Aperçu' }))
    await waitFor(() => expect(post).toHaveBeenCalledWith({ type: 'cms:actif', chemin: 'accueil.hero.titre', libelle: 'Titre' }, SITE))
  })

  it('envoie le brouillon au site pendant la frappe, à son origine exacte, sans enregistrer', async () => {
    const { post } = await ouvrir()
    await userEvent.type(await field('Haut de page', 'Titre'), ' !')
    await waitFor(() => expect(post).toHaveBeenCalledWith(
      { type: 'cms:contenu', page: 'accueil', contenu: { hero: { titre: 'Bonjour !' }, infos: { tel: '01' } } }, SITE,
    ))
    expect(post.mock.calls.every((c) => (c as unknown[])[1] === SITE)).toBe(true)
    expect(calls.some((c) => c.init?.method === 'PUT')).toBe(false)
  })

  it('le champ actif est entouré sur le site, avec son libellé', async () => {
    const { post } = await ouvrir()
    await userEvent.click(await field('Haut de page', 'Titre'))
    await waitFor(() => expect(post).toHaveBeenCalledWith({ type: 'cms:actif', chemin: 'accueil.hero.titre', libelle: 'Titre' }, SITE))
  })

  it('clic sur un texte du site : ouvre la section et met le focus dans le bon champ', async () => {
    const { fromSite } = await ouvrir()
    expect(screen.queryByLabelText('Téléphone')).toBeNull()
    fromSite({ type: 'cms:clic', chemin: 'accueil.infos.tel' })
    expect(screen.getByRole('heading', { name: 'Infos' })).toBeInTheDocument()
    expect(screen.getByLabelText('Téléphone')).toHaveFocus()
  })

  it('ignore les messages d’une autre origine, d’une autre fenêtre ou mal formés', async () => {
    const { fromSite } = await ouvrir()
    fromSite({ type: 'cms:clic', chemin: 'accueil.infos.tel' }, 'https://pirate.example')
    fromSite({ type: 'cms:clic', chemin: 'accueil.infos.tel' }, SITE, window)
    fromSite({ type: 'cms:clic', chemin: 'accueil.infos.tel"]' })
    expect(screen.queryByLabelText('Téléphone')).toBeNull()
  })

  it('n’envoie rien tant que le site n’a pas annoncé son pont', async () => {
    render(<Editor csrf="tok" />)
    const frame = (await screen.findByTitle('Aperçu : Accueil')) as HTMLIFrameElement
    const post = vi.spyOn(frame.contentWindow!, 'postMessage').mockImplementation(() => undefined)
    await userEvent.type(await field('Haut de page', 'Titre'), 'x')
    await new Promise((r) => setTimeout(r, 200))
    expect(post).not.toHaveBeenCalled()
  })
})

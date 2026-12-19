import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { Editor } from './Editor'

const page = {
  id: 'accueil', label: 'Accueil', url: '/',
  schema: { type: 'object', properties: {
    title: { type: 'string', title: 'Titre' },
    photo: { type: 'string', title: 'Photo', 'x-widget': 'image' },
  } },
  content: { title: 'Bonjour', photo: 'uploads/old.jpg' },
}

const reads = (url: string) =>
  new Response(JSON.stringify(url === '/api/site' ? { pages: [{ id: 'accueil', label: 'Accueil' }] } : page))

type Handler = (url: string, init?: RequestInit) => Response
let handler: Handler
let calls: { url: string; init?: RequestInit }[]

beforeEach(() => {
  calls = []
  handler = reads
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    calls.push({ url, init })
    return Promise.resolve(handler(url, init))
  }))
  vi.stubGlobal('URL', Object.assign(URL, { createObjectURL: () => 'blob:x', revokeObjectURL: () => undefined }))
})
afterEach(() => vi.unstubAllGlobals())

const writes = () => calls.filter((c) => c.init?.method === 'PUT' || c.init?.method === 'POST')

describe('enregistrement par page', () => {
  it('Enregistrer envoie la page avec le jeton CSRF', async () => {
    render(<Editor csrf="tok" />)
    await userEvent.type(await screen.findByLabelText('Titre'), '!')
    await userEvent.click(screen.getByRole('button', { name: 'Enregistrer' }))
    const put = writes().at(-1)!
    expect(put.url).toBe('/api/pages/accueil')
    expect(put.init?.method).toBe('PUT')
    expect((put.init?.headers as Record<string, string>)['X-CSRF-Token']).toBe('tok')
    expect(JSON.parse(put.init?.body as string).title).toBe('Bonjour!')
  })

  it('refus serveur : message du serveur et erreur transmise à Maël', async () => {
    handler = (url, init) =>
      init?.method === 'PUT'
        ? new Response(JSON.stringify({ message: 'Le contenu n’est pas valide.' }), { status: 422 })
        : reads(url)
    render(<Editor csrf="tok" />)
    await userEvent.type(await screen.findByLabelText('Titre'), '!')
    await userEvent.click(screen.getByRole('button', { name: 'Enregistrer' }))
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('Le contenu n’est pas valide.')
    expect(alert).toHaveTextContent('transmise à Maël par email')
  })
})

describe('Annuler', () => {
  it('rétablit les données actuelles sans aucune écriture', async () => {
    render(<Editor csrf="tok" />)
    await userEvent.type(await screen.findByLabelText('Titre'), 'xyz')
    await userEvent.click(screen.getByRole('button', { name: 'Annuler' }))
    expect(await screen.findByLabelText('Titre')).toHaveValue('Bonjour')
    expect(writes()).toHaveLength(0)
  })
})

describe('widget image', () => {
  const file = new File(['x'], 'a.png', { type: 'image/png' })

  it('envoie le fichier puis stocke le chemin renvoyé', async () => {
    handler = (url) =>
      url === '/api/uploads' ? new Response(JSON.stringify({ path: 'uploads/new.jpg' }), { status: 201 }) : reads(url)
    render(<Editor csrf="tok" />)
    await userEvent.upload(await screen.findByLabelText('Photo'), file)
    expect(await screen.findByAltText('Aperçu : Photo')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Enregistrer' }))
    expect(JSON.parse(writes().at(-1)!.init?.body as string).photo).toBe('uploads/new.jpg')
  })

  it('image refusée : message compréhensible, valeur inchangée', async () => {
    handler = (url) =>
      url === '/api/uploads'
        ? new Response(JSON.stringify({ message: 'Ce fichier n’est pas une image JPEG ou PNG.' }), { status: 415 })
        : reads(url)
    render(<Editor csrf="tok" />)
    await userEvent.upload(await screen.findByLabelText('Photo'), file)
    expect(await screen.findByRole('alert')).toHaveTextContent('pas une image')
    expect(screen.getByAltText('Image actuelle : Photo')).toHaveAttribute('src', '/api/uploads/old.jpg')
  })

  it('image trop lourde : refusée avant envoi', async () => {
    render(<Editor csrf="tok" />)
    const big = new File([new Uint8Array((5 << 20) + 1)], 'big.jpg', { type: 'image/jpeg' })
    await userEvent.upload(await screen.findByLabelText('Photo'), big)
    expect(await screen.findByRole('alert')).toHaveTextContent('5 Mo')
    expect(writes()).toHaveLength(0)
  })
})

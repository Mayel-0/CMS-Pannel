import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { App } from './App'

const pages = [{ id: 'accueil', label: 'Accueil' }, { id: 'contact', label: 'Contact' }]
const page = (id: string) => ({
  id, label: id, schema: { type: 'object', properties: { title: { type: 'string', title: 'Titre' } } }, content: { title: 'Bonjour' },
})

beforeEach(() => {
  vi.stubGlobal('fetch', vi.fn((url: string) => {
    const body =
      url === '/api/session' ? { csrf: 't', email: 'a@b.fr' }
      : url === '/api/site' ? { pages }
      : url === '/api/history' ? { entries: [] }
      : page(url.split('/').pop()!)
    return Promise.resolve(new Response(JSON.stringify(body)))
  }))
})
afterEach(() => vi.unstubAllGlobals())

const edit = async () => userEvent.type(await screen.findByLabelText('Titre'), '!')

describe('avertissement avant perte de données', () => {
  it('aucun message si rien n’a été modifié', async () => {
    render(<App />)
    await screen.findByLabelText('Titre')
    await userEvent.click(screen.getByRole('button', { name: 'Historique' }))
    expect(screen.queryByRole('alertdialog')).toBeNull()
    expect(await screen.findByRole('heading', { name: 'Historique' })).toBeTruthy()
  })

  it('page modifiée : message, Annuler reste sur la page', async () => {
    render(<App />)
    await edit()
    await userEvent.click(screen.getByRole('button', { name: 'Contact' }))
    expect(screen.getByRole('alertdialog').textContent).toMatch(/perdues/)
    await userEvent.click(screen.getByRole('button', { name: /Annuler, rester/ }))
    expect(screen.queryByRole('alertdialog')).toBeNull()
    expect((screen.getByLabelText('Titre') as HTMLInputElement).value).toBe('Bonjour!')
  })

  it('Continuer abandonne les modifications et change de page', async () => {
    render(<App />)
    await edit()
    await userEvent.click(screen.getByRole('button', { name: 'Historique' }))
    await userEvent.click(screen.getByRole('button', { name: /Continuer/ }))
    expect(await screen.findByRole('heading', { name: 'Historique' })).toBeTruthy()
    expect(screen.queryByRole('alertdialog')).toBeNull()
  })

  it('le bouton Annuler du formulaire prévient aussi', async () => {
    render(<App />)
    await edit()
    await userEvent.click(screen.getByRole('button', { name: 'Annuler' }))
    expect(screen.getByRole('alertdialog')).toBeTruthy()
  })
})

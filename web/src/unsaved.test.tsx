import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { App } from './App'
import { field } from './testing'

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

const edit = async () => userEvent.type(await field('Titre', 'Titre'), '!')
const openHistory = async () => {
  await userEvent.click(screen.getByRole('button', { name: 'Menu' }))
  await userEvent.click(screen.getByRole('button', { name: 'Versions enregistrées' }))
}

describe('avertissement avant perte de données', () => {
  it('aucun message si rien n’a été modifié', async () => {
    render(<App />)
    await field('Titre', 'Titre')
    await openHistory()
    expect(screen.queryByRole('alertdialog')).toBeNull()
    expect(await screen.findByRole('heading', { name: 'Versions enregistrées' })).toBeTruthy()
  })

  it('page modifiée : message, Annuler reste sur la page', async () => {
    render(<App />)
    await edit()
    await userEvent.selectOptions(screen.getByLabelText('Page'), 'Contact')
    expect(screen.getByRole('alertdialog').textContent).toMatch(/Votre modification n’est pas en ligne.*elle sera perdue/)
    await userEvent.click(screen.getByRole('button', { name: 'Rester sur la page' }))
    expect(screen.queryByRole('alertdialog')).toBeNull()
    expect((screen.getByLabelText('Titre', { selector: 'input' }) as HTMLInputElement).value).toBe('Bonjour!')
  })

  it('Continuer abandonne les modifications et change de page', async () => {
    render(<App />)
    await edit()
    await openHistory()
    await userEvent.click(screen.getByRole('button', { name: 'Partir sans enregistrer' }))
    expect(await screen.findByRole('heading', { name: 'Versions enregistrées' })).toBeTruthy()
    expect(screen.queryByRole('alertdialog')).toBeNull()
  })

  it('Échap dans le message : on reste sur la page', async () => {
    render(<App />)
    await edit()
    await userEvent.selectOptions(screen.getByLabelText('Page'), 'Contact')
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByRole('alertdialog')).toBeNull()
    expect(screen.getByLabelText('Titre', { selector: 'input' })).toHaveValue('Bonjour!')
  })

  it('Tout annuler (dans Menu) prévient aussi', async () => {
    render(<App />)
    await edit()
    await userEvent.click(screen.getByRole('button', { name: 'Menu' }))
    await userEvent.click(screen.getByRole('button', { name: 'Tout annuler depuis le dernier enregistrement' }))
    expect(screen.getByRole('alertdialog')).toBeTruthy()
  })
})

import { render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { History } from './History'

let history: () => Response

beforeEach(() => {
  vi.stubGlobal('fetch', vi.fn((url: string) =>
    Promise.resolve(url === '/api/site'
      ? new Response(JSON.stringify({ pages: [{ id: 'accueil', label: 'Accueil' }] }))
      : history())))
})
afterEach(() => vi.unstubAllGlobals())

describe('page Historique', () => {
  it('liste date française, libellé de page et auteur', async () => {
    history = () => new Response(JSON.stringify({ entries: [
      { date: '2026-12-03T21:30:00Z', page: 'accueil', by: 'Claire' },
      { date: '2026-12-02T10:00:00Z', page: 'inconnue', by: 'Claire' },
    ] }))
    render(<History />)
    expect(await screen.findByRole('columnheader', { name: 'Auteur' })).toBeTruthy()
    expect(screen.getByText('Accueil')).toBeTruthy()
    expect(screen.getByText('inconnue')).toBeTruthy()
    expect(screen.getByText(/3 décembre 2026 à 22:30/)).toBeTruthy()
    expect(screen.queryByRole('button')).toBeNull()
  })

  it('auteur absent : affiche Maël', async () => {
    history = () => new Response(JSON.stringify({ entries: [{ date: '2026-12-03T21:30:00Z', page: 'accueil' }] }))
    render(<History />)
    expect(await screen.findByText('Maël')).toBeTruthy()
  })

  it('journal vide : message clair', async () => {
    history = () => new Response(JSON.stringify({ entries: [] }))
    render(<History />)
    expect(await screen.findByText('Aucune modification enregistrée pour le moment.')).toBeTruthy()
  })

  it('erreur serveur : message français sans jargon', async () => {
    history = () => new Response('{}', { status: 500 })
    render(<History />)
    expect((await screen.findByRole('alert')).textContent).toMatch(/Impossible d’afficher l’historique/)
  })
})

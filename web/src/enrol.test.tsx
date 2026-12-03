import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { EnrolStep } from './EnrolStep'

afterEach(() => vi.unstubAllGlobals())

describe('EnrolStep', () => {
  async function fill() {
    await userEvent.type(screen.getByLabelText(/adresse email/i), 'a@b.fr')
    await userEvent.type(screen.getByLabelText(/code d’activation/i), 'jeton')
    await userEvent.click(screen.getByRole('button', { name: 'Créer ma clé' }))
  }

  it('affiche le refus du serveur sans détail technique', async () => {
    vi.stubGlobal('fetch', vi.fn(() =>
      Promise.resolve(new Response(JSON.stringify({ message: 'Adresse ou code d’activation invalide.' }), { status: 401 })),
    ))
    render(<EnrolStep onDone={() => {}} onBack={() => {}} />)
    await fill()
    expect(await screen.findByRole('alert')).toHaveTextContent('code d’activation invalide')
  })

  it('propose le téléchargement de la clé après enregistrement', async () => {
    vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response('{"message":"ok"}', { status: 200 }))))
    vi.stubGlobal('URL', { ...URL, createObjectURL: () => 'blob:cle' })
    render(<EnrolStep onDone={() => {}} onBack={() => {}} />)
    await fill()
    expect(await screen.findByRole('link', { name: 'Télécharger ma clé' })).toHaveAttribute('download', 'ma-cle.pem')
  })
})

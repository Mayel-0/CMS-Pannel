import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { CodeStep } from './CodeStep'
import { KeyStep } from './KeyStep'

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status }))

afterEach(() => vi.unstubAllGlobals())

describe('CodeStep', () => {
  const setup = (fetchImpl: () => Promise<Response>) => {
    vi.stubGlobal('fetch', vi.fn(fetchImpl))
    const onDone = vi.fn()
    render(<CodeStep pending="p" email="a@b.fr" onDone={onDone} onRestart={() => {}} />)
    return onDone
  }

  it('garde le bouton désactivé tant que le code n’a pas 6 chiffres', async () => {
    setup(() => json(200, {}))
    await userEvent.type(screen.getByLabelText(/code à 6 chiffres/i), '12a34')
    expect(screen.getByRole('button', { name: 'Se connecter' })).toBeDisabled()
  })

  it('affiche le message d’un code faux ou expiré', async () => {
    setup(() => json(401, { message: 'Code incorrect ou expiré.' }))
    await userEvent.type(screen.getByLabelText(/code à 6 chiffres/i), '123456')
    await userEvent.click(screen.getByRole('button', { name: 'Se connecter' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Code incorrect ou expiré.')
  })

  it('bloque la saisie quand le compte est bloqué', async () => {
    setup(() => json(429, { message: 'Trop d’essais. Réessayez dans 15 minutes.' }))
    await userEvent.type(screen.getByLabelText(/code à 6 chiffres/i), '123456')
    await userEvent.click(screen.getByRole('button', { name: 'Se connecter' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('15 minutes')
    expect(screen.getByLabelText(/code à 6 chiffres/i)).toBeDisabled()
  })

  it('transmet la session quand le code est bon', async () => {
    const onDone = setup(() => json(200, { csrf: 'c', email: 'a@b.fr' }))
    await userEvent.type(screen.getByLabelText(/code à 6 chiffres/i), '123456')
    await userEvent.click(screen.getByRole('button', { name: 'Se connecter' }))
    await waitFor(() => expect(onDone).toHaveBeenCalledWith({ csrf: 'c', email: 'a@b.fr' }))
  })
})

describe('KeyStep', () => {
  it('refuse un fichier qui n’est pas une clé, sans appeler le serveur', async () => {
    const fetchMock = vi.fn()
    vi.stubGlobal('fetch', fetchMock)
    render(<KeyStep onDone={() => {}} onFirstLogin={() => {}} />)
    await userEvent.type(screen.getByLabelText(/adresse email/i), 'a@b.fr')
    await userEvent.upload(
      screen.getByLabelText(/fichier de clé/i),
      new File(['pas une clé'], 'cle.pem', { type: 'text/plain' }),
    )
    await userEvent.click(screen.getByRole('button', { name: 'Continuer' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('pas une clé privée valide')
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('demande un fichier de clé s’il manque', async () => {
    render(<KeyStep onDone={() => {}} onFirstLogin={() => {}} />)
    await userEvent.type(screen.getByLabelText(/adresse email/i), 'a@b.fr')
    await userEvent.click(screen.getByRole('button', { name: 'Continuer' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Choisissez votre fichier')
  })
})

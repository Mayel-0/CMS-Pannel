import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Moi } from './api'
import { Comptes } from './Comptes'
import { generateKeyPair } from './crypto'
import { MaCle } from './MaCle'

const moi = { email: 'mael@test.fr', role: 'admin', local: false, sites: [{ id: 's1', nom: 'Boulangerie', mode: 'fichiers', public: false, pages: 1, constructeur: true }, { id: 's2', nom: 'Mairie', mode: 'fichiers', public: false, pages: 1, constructeur: true }] } as Moi
const comptes = {
  comptes: [
    { email: 'mael@test.fr', role: 'admin', actif: true, revoque: false, cree: '2026-12-01T10:00:00Z' },
    { email: 'client@test.fr', role: 'client', site: 's1', actif: true, revoque: false, cree: '2026-12-02T10:00:00Z', connexion: '2026-12-26T10:00:00Z' },
  ],
  journal: [{ date: '2026-12-26T10:00:00Z', par: 'mael@test.fr', action: 'Compte créé', cible: 'client@test.fr' }], inscription: true,
}

let confirme = false
const envois: { url: string; body: Record<string, unknown> }[] = []
beforeEach(() => {
  confirme = false
  envois.length = 0
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    const rep = (b: unknown, status = 200) => Promise.resolve(new Response(JSON.stringify(b), { status }))
    if (!init?.method || init.method === 'GET') return rep(comptes)
    envois.push({ url, body: JSON.parse(String(init.body ?? '{}')) })
    if (url === '/api/login/confirmer') return rep({ pending: 'p1' })
    if (url === '/api/login/confirmer/code') { confirme = true; return rep({ message: 'ok' }) }
    if (url === '/api/login/challenge') return rep({ nonce: 'n1' })
    if (!confirme) return rep({ message: 'Confirmez que c’est bien vous.', besoin: 'confirmation' }, 403)
    return rep(url === '/api/comptes/code' || url === '/api/comptes' ? { code: 'CODE-NEUF', envoye: false } : { message: 'Fait.' })
  }))
})
afterEach(() => vi.unstubAllGlobals())

const ouvrir = () => render(<Comptes moi={moi} csrf="c" onRetour={() => undefined} onChange={async () => undefined} />)
async function saisirCode() {
  await userEvent.type(await screen.findByLabelText('Code à 6 chiffres'), '123456')
  await waitFor(() => expect(screen.getByRole('button', { name: 'Confirmer' })).toBeEnabled())
  await userEvent.click(screen.getByRole('button', { name: 'Confirmer' }))
}

describe('Comptes', () => {
  it('nouvelle clé : demande, code de confirmation, puis code d’activation', async () => {
    ouvrir()
    await userEvent.click(await screen.findByRole('button', { name: /^Gérer\s*client@test.fr$/ }))
    await userEvent.click(screen.getByRole('button', { name: 'Donner une nouvelle clé' }))
    expect(screen.getByRole('button', { name: 'Annuler' })).toHaveFocus() // le choix sans risque
    await userEvent.click(screen.getByRole('button', { name: 'Donner une nouvelle clé' }))
    await saisirCode()
    expect(await screen.findByText('CODE-NEUF')).toBeInTheDocument()
    expect(envois.filter((e) => e.url === '/api/comptes/code').map((e) => e.body)).toEqual(Array(2).fill({ email: 'client@test.fr', envoyer: false }))
  })

  it('abandonner la confirmation ne fait rien', async () => {
    ouvrir()
    await userEvent.click(await screen.findByLabelText(/Tout le monde peut créer un compte/))
    await screen.findByLabelText('Code à 6 chiffres')
    await userEvent.click(screen.getByRole('button', { name: 'Fermer' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    expect(envois.filter((e) => e.url === '/api/reglages')).toHaveLength(1)
  })

  it('changer le site d’un client ; un administrateur ne se gère pas ici', async () => {
    confirme = true
    ouvrir()
    await userEvent.click(await screen.findByRole('button', { name: /^Gérer\s*client@test.fr$/ }))
    expect(screen.queryByRole('button', { name: /^Gérer\s*mael/ })).toBeNull()
    const d = within(screen.getByRole('dialog'))
    expect(d.getByRole('button', { name: 'Enregistrer' })).toBeDisabled()
    await userEvent.selectOptions(d.getByLabelText('Son site'), 's2')
    await userEvent.click(d.getByRole('button', { name: 'Enregistrer' }))
    expect(await screen.findByText('Fait.')).toBeInTheDocument()
    expect(envois[0].body).toEqual({ email: 'client@test.fr', role: 'client', site: 's2' })
  })
})

describe('Changer ma clé', () => {
  it('ne remplace rien tant que le nouveau fichier n’est pas enregistré, et n’envoie jamais de clé privée', async () => {
    vi.stubGlobal('URL', Object.assign(URL, { createObjectURL: () => 'blob:x', revokeObjectURL: () => undefined }))
    const { privateKey } = await generateKeyPair()
    render(<MaCle email="a@test.fr" csrf="c" local={false} onFermer={() => undefined} onFini={() => undefined} />)
    await userEvent.upload(screen.getByLabelText('Votre clé actuelle (.pem)'), new File([privateKey], 'cle.pem'), { applyAccept: false })
    await userEvent.click(screen.getByRole('button', { name: 'Créer une nouvelle clé' }))
    const bouton = await screen.findByRole('button', { name: 'Remplacer mon ancienne clé' })
    expect(bouton).toBeDisabled()
    await userEvent.click(screen.getByLabelText('J’ai enregistré le nouveau fichier'))
    await userEvent.click(bouton)
    await saisirCode()
    expect(await screen.findByText('Votre clé est changée')).toBeInTheDocument()
    expect(JSON.stringify(envois)).not.toContain('PRIVATE KEY')
    expect(envois.at(-1)!.body.publicKey).toContain('BEGIN PUBLIC KEY')
  })
})

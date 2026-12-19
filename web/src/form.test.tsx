import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { Editor } from './Editor'
import { FormField } from './FormField'
import type { Schema } from './schema'

afterEach(() => vi.unstubAllGlobals())

function Harness({ schema, initial }: { schema: Schema; initial?: unknown }) {
  const [v, setV] = useState<unknown>(initial)
  return (
    <>
      <FormField name="f" schema={schema} value={v} onChange={setV} />
      <output data-testid="out">{JSON.stringify(v)}</output>
    </>
  )
}
const out = () => JSON.parse(screen.getByTestId('out').textContent || 'null')

describe('FormField', () => {
  it('texte : saisie et compteur de caractères', async () => {
    render(<Harness schema={{ type: 'string', title: 'Titre', maxLength: 10 }} initial="ab" />)
    expect(screen.getByText('2 / 10 caractères')).toBeInTheDocument()
    await userEvent.type(screen.getByLabelText('Titre'), 'c')
    expect(out()).toBe('abc')
    expect(screen.getByText('3 / 10 caractères')).toBeInTheDocument()
  })

  it('texte de plus de 60 caractères max : zone de texte', () => {
    render(<Harness schema={{ type: 'string', title: 'Accroche', maxLength: 90 }} initial="" />)
    expect(screen.getByLabelText('Accroche').tagName).toBe('TEXTAREA')
  })

  it('texte long : zone de texte', () => {
    render(<Harness schema={{ type: 'string', title: 'Texte', 'x-widget': 'textarea' }} initial="" />)
    expect(screen.getByLabelText('Texte').tagName).toBe('TEXTAREA')
  })

  it('lien, date et couleur : bon type de champ', () => {
    render(
      <Harness
        schema={{ type: 'object', properties: {
          a: { type: 'string', title: 'Lien', format: 'uri' },
          b: { type: 'string', title: 'Jour', format: 'date' },
          c: { type: 'string', title: 'Teinte', 'x-widget': 'color' },
        } }}
        initial={{ c: '#ff0000' }}
      />,
    )
    expect(screen.getByLabelText('Lien')).toHaveAttribute('type', 'url')
    expect(screen.getByLabelText('Jour')).toHaveAttribute('type', 'date')
    expect(screen.getByLabelText('Teinte')).toHaveAttribute('type', 'color')
  })

  it('oui/non : coche', async () => {
    render(<Harness schema={{ type: 'boolean', title: 'Visible' }} initial={false} />)
    await userEvent.click(screen.getByLabelText('Visible'))
    expect(out()).toBe(true)
  })

  it('choix : liste déroulante', async () => {
    render(<Harness schema={{ type: 'string', title: 'Police', enum: ['Serif', 'Sans'] }} initial="Serif" />)
    await userEvent.selectOptions(screen.getByLabelText('Police'), 'Sans')
    expect(out()).toBe('Sans')
  })

  it('nombre : valeur numérique, vide = null', async () => {
    render(<Harness schema={{ type: 'number', title: 'Prix' }} initial={4.5} />)
    const input = screen.getByLabelText('Prix')
    await userEvent.clear(input)
    expect(out()).toBeNull()
    await userEvent.type(input, '3.5')
    expect(out()).toBe(3.5)
  })

  it('liste répétable : ajout et suppression', async () => {
    render(<Harness schema={{ type: 'array', title: 'Horaires', items: { type: 'string' } }} initial={['lun']} />)
    await userEvent.click(screen.getByRole('button', { name: /Ajouter à « Horaires »/ }))
    expect(out()).toEqual(['lun', ''])
    await userEvent.click(screen.getByRole('button', { name: 'Supprimer Horaires 1' }))
    expect(out()).toEqual([''])
  })

  it('bloc repliable avec titre et aide', () => {
    render(<Harness schema={{ type: 'object', title: 'Bandeau', description: 'En haut de page', properties: { t: { type: 'string', title: 'T' } } }} initial={{}} />)
    expect(screen.getByText('Bandeau')).toBeInTheDocument()
    expect(screen.getByText('En haut de page')).toBeInTheDocument()
  })
})

describe('Editor', () => {
  it('liste seulement les pages du manifeste, génère le formulaire et lie « Voir en ligne »', async () => {
    const pages: Record<string, unknown> = {
      '/api/site': { pages: [{ id: 'accueil', label: 'Accueil', url: '/' }] },
      '/api/pages/accueil': {
        id: 'accueil', label: 'Accueil', url: '/',
        schema: { type: 'object', properties: { hero: { type: 'object', title: 'Bandeau', properties: { title: { type: 'string', title: 'Titre d’accueil' } } } } },
        content: { hero: { title: 'Bonjour' } },
      },
    }
    vi.stubGlobal('fetch', vi.fn((u: string) => Promise.resolve(new Response(JSON.stringify(pages[u]), { status: pages[u] ? 200 : 404 }))))
    render(<Editor csrf="tok" />)
    expect(await screen.findByLabelText('Titre d’accueil')).toHaveValue('Bonjour')
    expect(screen.getAllByRole('option', { name: 'Accueil' })).toHaveLength(1)
    expect(screen.getByRole('link', { name: 'Voir en ligne' })).toHaveAttribute('href', '/')
    expect(screen.getByText(/Aperçu indisponible/)).toBeInTheDocument() // adresse relative : pas de cadre
    expect(screen.getByText('Bandeau').closest('details')).toHaveAttribute('open') // 1re section ouverte
    await waitFor(() => expect(screen.queryByText('Chargement…')).toBeNull())
  })
})

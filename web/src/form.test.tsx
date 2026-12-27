import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { Editor } from './Editor'
import { FormField } from './FormField'
import { field } from './testing'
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
  it('texte : le compteur n’apparaît qu’à 80 % de la limite, relié au champ', async () => {
    render(<Harness schema={{ type: 'string', title: 'Titre', maxLength: 10 }} initial="abcdefg" />)
    const input = screen.getByLabelText('Titre')
    expect(screen.queryByText(/Encore/)).toBeNull()
    await userEvent.type(input, 'h')
    expect(out()).toBe('abcdefgh')
    const counter = screen.getByText('Encore 2 caractères')
    expect(counter).toHaveAttribute('aria-live', 'polite')
    expect(input.getAttribute('aria-describedby')).toContain(counter.id)
    await userEvent.type(input, 'ij')
    expect(screen.getByText('Limite atteinte')).toBeInTheDocument()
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
    await userEvent.click(screen.getByRole('button', { name: 'Supprimer « lun »' }))
    expect(out()).toEqual([''])
  })

  it('liste d’objets : un bloc replié par élément, nommé par son contenu', async () => {
    const schema: Schema = { type: 'array', title: 'Menu de l’en-tête', items: { type: 'object', title: 'Lien', properties: {
      libelle: { type: 'string', title: 'Texte' },
      ancre: { type: 'string', title: 'Section', enum: ['carte', 'infos'], 'x-enumLabels': { carte: 'La carte', infos: 'Horaires et accès' } },
    } } }
    render(<Harness schema={schema} initial={[{ libelle: 'La carte', ancre: 'carte' }, { libelle: '', ancre: 'infos' }]} />)
    const bloc = screen.getByText('La carte', { selector: 'summary' }).closest('details')!
    expect(bloc.open).toBe(false)
    expect(screen.getByText('Horaires et accès', { selector: 'summary' })).toBeInTheDocument() // texte vide : libellé du choix
    expect(screen.getAllByRole('option', { name: 'Horaires et accès', hidden: true })).toHaveLength(2) // vrais libellés, pas « infos »
    await userEvent.click(screen.getByRole('button', { name: 'Supprimer « La carte »', hidden: true }))
    expect(out()).toEqual([{ libelle: '', ancre: 'infos' }])
  })

  it('élément sans aucun texte : nom de repli numéroté', () => {
    render(<Harness schema={{ type: 'array', title: 'Liens', items: { type: 'object', title: 'Lien', properties: { t: { type: 'string', title: 'T' } } } }} initial={[{ t: '' }]} />)
    expect(screen.getByText('Lien 1', { selector: 'summary' })).toBeInTheDocument()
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
    expect(await screen.findByRole('button', { name: 'Bandeau' })).toBeInTheDocument()
    expect(screen.getAllByRole('option', { name: 'Accueil' })).toHaveLength(1)
    expect(screen.getByRole('link', { name: /^Voir cette page en ligne\s*\(nouvel onglet\)$/ })).toHaveAttribute('href', '/')
    expect(screen.getByText(/Aperçu indisponible/)).toBeInTheDocument() // adresse relative : pas de cadre
    expect(await field('Bandeau', 'Titre d’accueil')).toHaveValue('Bonjour')
    await waitFor(() => expect(screen.queryByText('Chargement…')).toBeNull())
  })
})

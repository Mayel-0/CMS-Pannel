import { expect, test, type Page } from '@playwright/test'

// MAEL-461 : aucun élément de l’en-tête ne déborde sur son voisin, de 900 à 1920 px,
// et le bouton Produits garde son icône et son texte dedans (ou passe en icône seule).
const WIDTHS = [900, 1023, 1024, 1100, 1180, 1279, 1280, 1366, 1440, 1512, 1600, 1728, 1920]
const LIENS = '.entete__site, .entete__page > *, .entete__droite > *'
const pages = [
  { id: 'accueil', label: 'Page d’accueil', url: '/vide.html' },
  { id: 'carte', label: 'La carte', url: '/vide.html' },
  { id: 'produits', label: 'Produits', url: '/vide.html', catalogue: true },
  { id: 'global', label: 'Infos du site', url: '/vide.html' },
]
const schema = { type: 'object', properties: { hero: { type: 'object', title: 'Haut de page', properties: { title: { type: 'string', title: 'Titre' } } } } }

async function open(page: Page, width: number, putHangs = false) {
  await page.setViewportSize({ width, height: 900 })
  await page.route('**/vide.html', (r) => r.fulfill({ contentType: 'text/html', body: '<p>aperçu</p>' }))
  await page.route('**/api/**', (r) => {
    const u = new URL(r.request().url()).pathname
    const body = (b: unknown) => r.fulfill({ contentType: 'application/json', body: JSON.stringify(b) })
    if (u === '/api/session') return body({ csrf: 't', email: 'contact@croustill-pizza.fr' })
    if (u === '/api/site') return body({ pages, name: 'Croustill’ Pizza', contact: 'c@example.fr' })
    if (u === '/api/history') return body({ entries: [{ date: new Date().toISOString(), page: 'accueil' }] })
    if (r.request().method() === 'PUT') return putHangs ? undefined : body({ message: 'ok' })
    const id = u.split('/').pop()
    return body({ ...pages.find((p) => p.id === id), schema, content: { hero: { title: 'Bonjour' } } })
  })
  await page.goto('/')
  await expect(page.getByRole('button', { name: 'Produits' })).toBeVisible()
  await page.evaluate(() => document.fonts.ready)
}

// Paires d'éléments visibles de l'en-tête qui se recouvrent, et débordement de l'en-tête lui-même.
function overlaps(page: Page) {
  return page.evaluate((sel) => {
    const els = [...document.querySelectorAll(sel)].filter((e) => e.getBoundingClientRect().width > 2)
    const out: string[] = []
    els.forEach((a, i) => els.slice(i + 1).forEach((b) => {
      const r = a.getBoundingClientRect(), s = b.getBoundingClientRect()
      if (r.left < s.right - 0.5 && s.left < r.right - 0.5 && r.top < s.bottom && s.top < r.bottom) out.push(`${a.className} × ${b.className}`)
    }))
    const h = document.querySelector('.entete')!
    if (h.scrollWidth > h.clientWidth) out.push('l’en-tête déborde')
    return out
  }, LIENS)
}

// L'icône et le texte restent dans le bouton ; le texte n'est jamais tronqué, sinon il est caché à l'écran (icône seule).
function produits(page: Page) {
  return page.locator('.entete__produits').evaluate((b) => {
    const box = b.getBoundingClientRect(), icon = b.querySelector('.i')!.getBoundingClientRect()
    const span = b.querySelector('span')!, text = span.getBoundingClientRect()
    const iconOnly = text.width <= 1
    const inside = (r: DOMRect) => r.left >= box.left - 0.5 && r.right <= box.right + 0.5
    return { iconInside: inside(icon), textOk: iconOnly || (inside(text) && span.scrollWidth <= span.clientWidth && text.left - icon.right >= 4), iconOnly }
  })
}

for (const width of WIDTHS) {
  test(`en-tête sans chevauchement à ${width} px`, async ({ page }) => {
    await open(page, width, true)
    const check = async (etat: string) => {
      expect(await overlaps(page), `${etat} à ${width} px`).toEqual([])
      const p = await produits(page)
      expect(p.iconInside, `${etat} : icône dans le bouton`).toBe(true)
      expect(p.textOk, `${etat} : texte entier ou icône seule`).toBe(true)
    }
    await check('tout est en ligne')
    await page.getByRole('button', { name: /Haut de page/ }).click()
    await page.getByLabel('Titre').fill('Bonjour à tous')
    await check('modifications en attente')
    await page.getByRole('button', { name: /^Enregistrer/ }).click()
    await expect(page.getByRole('status').filter({ hasText: 'Mise en ligne…' })).toBeVisible()
    await check('mise en ligne')
  })
}

test('Produits en icône seule garde son nom accessible', async ({ page }) => {
  await open(page, 1024)
  const bouton = page.getByRole('button', { name: 'Produits', exact: true })
  expect((await produits(page)).iconOnly).toBe(true)
  await expect(bouton).toHaveAttribute('title', 'Produits')
})

test('Produits en entier quand la place suffit', async ({ page }) => {
  await open(page, 1728)
  expect((await produits(page)).iconOnly).toBe(false)
})

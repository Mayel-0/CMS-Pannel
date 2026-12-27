import { useEffect, useId, useState } from 'react'
import { getPage, urlImage, type ManifestPage, type PageData } from './api'
import {
  appearsText, catalogueOf, move, newProduct, placeOf, productFields, usesOf,
  type Catalogue as Contenu, type Categorie, type OtherPage, type Produit, type Use,
} from './produits'
import { Fields, SectionIcon } from './FormField'
import { Icone } from './icones'
import { ProductDelete } from './ProductDelete'

// Vue « Produits » (page catalogue) : liste filtrée par catégorie → fiche d'un produit, ou gestion des catégories.
// La vue ouverte vient de l'éditeur (`view`) : « produits.12 » = fiche n° 12, « categories », ou null = la liste.

type Props = {
  data: PageData
  content: unknown
  pages: ManifestPage[]
  view: string | null
  onView: (v: string | null) => void
  onChange: (next: unknown) => void
}

const TOUT = ''
const PAGE_PIZZA = 'carte' // emplacement dont chaque produit a sa page /carte/<adresse>

export const priceText = (p: Produit): string => {
  const ecrit = typeof p.prixTexte === 'string' ? p.prixTexte.trim() : ''
  if (ecrit) return ecrit
  if (p.prix === null) return 'Prix à remplir'
  const d = Number.isInteger(p.prix) ? 0 : 2
  return `${p.prix.toLocaleString('fr-FR', { minimumFractionDigits: d, maximumFractionDigits: 2 })} €`
}

// Pages qui peuvent choisir un produit : lues une fois, pour « apparaît à N endroits » et l'avertissement de suppression.
function useOtherPages(pages: ManifestPage[], self: string) {
  const [state, setState] = useState<{ state: 'loading' | 'error' } | { state: 'ok'; pages: OtherPage[] }>({ state: 'loading' })
  const ids = pages.filter((p) => p.id !== self).map((p) => p.id).join(',')
  useEffect(() => {
    let alive = true
    Promise.all(ids.split(',').filter(Boolean).map((id) => getPage(id)))
      .then((list) => alive && setState({ state: 'ok', pages: list.map((d) => ({ id: d.id, label: d.label, schema: d.schema, content: d.content })) }))
      .catch(() => alive && setState({ state: 'error' }))
    return () => { alive = false }
  }, [ids])
  return state
}

export function Catalogue({ data, content, pages, view, onView, onChange }: Props) {
  const cat = catalogueOf(content)
  const others = useOtherPages(pages, data.id)
  const raw = (content ?? {}) as Record<string, unknown>
  const setProduits = (produits: Produit[]) => onChange({ ...raw, produits })
  const setCategories = (categories: Categorie[]) => onChange({ ...raw, categories })
  const index = view?.startsWith('produits.') ? Number(view.slice('produits.'.length)) : NaN
  const uses = (slug: string): Use[] | null => (others.state === 'ok' ? usesOf(others.pages, data.id, slug) : null)

  if (view === 'categories') {
    return <Categories data={data} cat={cat} onBack={() => onView(null)} onChange={setCategories} />
  }
  if (Number.isInteger(index) && cat.produits[index]) {
    return (
      <Sheet data={data} cat={cat} i={index} uses={uses(cat.produits[index].slug)} home={data.url}
        onBack={() => onView(null)} onChange={setProduits}
        onDeleted={() => onView(null)} />
    )
  }
  return <List cat={cat} onOpen={(i) => onView(`produits.${i}`)} onCategories={() => onView('categories')} onChange={setProduits} />
}

type ListProps = { cat: Contenu; onOpen: (i: number) => void; onCategories: () => void; onChange: (p: Produit[]) => void }

function List({ cat, onOpen, onCategories, onChange }: ListProps) {
  const [tab, setTab] = useState(TOUT)
  const nomDe = (id: string) => cat.categories.find((c) => c.id === id)?.nom || 'Sans catégorie'
  const rows = cat.produits.map((p, i) => ({ p, i })).filter(({ p }) => tab === TOUT || p.categorie === tab)
  const add = () => {
    const categorie = tab || cat.categories.find((c) => c.id)?.id || ''
    onChange([...cat.produits, newProduct(categorie)])
    onOpen(cat.produits.length)
  }
  // Monter / descendre : échange avec le produit voisin de la même catégorie (ordre d'affichage sur le site).
  const shift = (k: number, dir: -1 | 1) => onChange(move(cat.produits, rows[k].i, rows[k + dir].i))
  const count = (id: string) => cat.produits.filter((p) => p.categorie === id).length

  return (
    <div className="panneau__dedans">
      <div className="panneau__tete"><h1>Produits</h1></div>
      <p className="panneau__aide">Chaque produit est écrit une seule fois. Changez un prix ici : il change partout sur le site.</p>
      <div className="onglets" role="group" aria-label="Catégorie affichée">
        <button type="button" aria-pressed={tab === TOUT} onClick={() => setTab(TOUT)}>Tout <span>{cat.produits.length}</span></button>
        {cat.categories.filter((c) => c.id).map((c) => (
          <button key={c.id} type="button" aria-pressed={tab === c.id} onClick={() => setTab(c.id)}>{c.nom} <span>{count(c.id)}</span></button>
        ))}
      </div>
      <button type="button" className="ajouter" onClick={add}>
        <Icone nom="plus" />
        <span>Ajouter un produit{tab && <small>Dans « {nomDe(tab)} »</small>}</span>
      </button>
      <h2 className="sr-only">Liste des produits</h2>
      <ul className="produits">
        {rows.map(({ p, i }, k) => (
          <li key={i} className="produit">
            <button type="button" className="produit__ouvrir" onClick={() => onOpen(i)}>
              {p.photo?.startsWith('uploads/')
                ? <img src={urlImage(p.photo)} alt="" width="48" height="48" loading="lazy" />
                : <span className="produit__vide"><Icone nom="etiquette" /></span>}
              <span className="produit__nom">{p.nom || 'Produit sans nom'}</span>
              <span className="produit__infos">
                {nomDe(p.categorie)}{!p.visible && <span className="produit__masque"> · Masqué sur le site</span>}
              </span>
              <span className="produit__prix">{priceText(p)}</span>
            </button>
            {tab && (
              <span className="produit__ordre">
                <button type="button" className="icone-bouton" disabled={k === 0} onClick={() => shift(k, -1)} aria-label={`Monter « ${p.nom} »`}><Icone nom="haut" /></button>
                <button type="button" className="icone-bouton" disabled={k === rows.length - 1} onClick={() => shift(k, 1)} aria-label={`Descendre « ${p.nom} »`}><Icone nom="bas" /></button>
              </span>
            )}
          </li>
        ))}
      </ul>
      {rows.length === 0 && <p className="panneau__aide">Aucun produit dans cette catégorie pour l’instant.</p>}
      <p className="panneau__note">
        <Icone nom="reglages" />
        <span>Les catégories rangent les produits dans les parties du site (la carte, le midi, les boissons…).{' '}
          <button type="button" className="lien" onClick={onCategories}>Gérer les catégories</button></span>
      </p>
    </div>
  )
}

type SheetProps = {
  data: PageData; cat: Contenu; i: number; uses: Use[] | null; home?: string
  onBack: () => void; onChange: (p: Produit[]) => void; onDeleted: () => void
}

function Sheet({ data, cat, i, uses, home, onBack, onChange, onDeleted }: SheetProps) {
  const id = useId()
  const [asking, setAsking] = useState(false)
  const p = cat.produits[i]
  const categorie = cat.categories.find((c) => c.id === p.categorie)
  const item = data.schema.properties?.produits?.items ?? {}
  const set = (next: unknown) => onChange(cat.produits.map((e, j) => (j === i ? (next as Produit) : e)))
  const remove = () => { onChange(cat.produits.filter((_, j) => j !== i)); onDeleted() }
  const ownPage = categorie?.emplacement === PAGE_PIZZA
  const pageUrl = home && p.slug ? `${new URL(home).origin}/carte/${p.slug}` : ''
  const places = !p.visible || !categorie ? [] : [
    placeOf(data.schema, categorie.emplacement),
    ...(ownPage && p.slug ? ['sa page à elle'] : []),
  ]
  const all = [...places, ...(uses ?? []).map((u) => u.text)]
  const titre = p.nom || 'Nouveau produit'

  return (
    <section className="reglages" aria-labelledby="reglages-titre">
      <div className="reglages__tete">
        <button type="button" className="retour" onClick={onBack}><Icone nom="retour" />Tous les produits</button>
        <div className="reglages__titre">
          <span className="etiquette__oeillet"><Icone nom="etiquette" /></span>
          <h2 id="reglages-titre" tabIndex={-1}>{titre}</h2>
        </div>
        <p className="reglages__aide" role="status">
          {!p.visible ? 'Ce produit est masqué : il n’apparaît pas sur le site.' : appearsText(all)}
          {uses === null && ' (Les autres pages n’ont pas pu être vérifiées.)'}
        </p>
      </div>
      <div className="champs">
        <div className="champ" data-path={`produits.${i}.categorie`}>
          <label htmlFor={`${id}-cat`}>Catégorie</label>
          <select id={`${id}-cat`} value={p.categorie} onChange={(e) => set({ ...p, categorie: e.target.value })} aria-describedby={`${id}-cat-aide`}>
            {!categorie && <option value={p.categorie}>— Choisir —</option>}
            {cat.categories.filter((c) => c.id).map((c) => <option key={c.id} value={c.id}>{c.nom}</option>)}
          </select>
          <p id={`${id}-cat-aide`} className="champ__aide">Elle décide où le produit s’affiche sur le site. Une catégorie ajoutée apparaît ici une fois enregistrée.</p>
        </div>
        <SectionIcon.Provider value="etiquette">
          <Fields path={`produits.${i}`} schema={productFields(item, categorie?.emplacement)} value={p} onChange={set} />
        </SectionIcon.Provider>
        {ownPage && (
          <p className="champ__aide">
            {pageUrl
              ? <>Sa page : <a className="lien" href={pageUrl} target="_blank" rel="noreferrer">{pageUrl.replace(/^https:\/\//, '')}</a>. Son adresse ne change plus, même si vous renommez le produit.</>
              : 'Sa page sera créée au premier enregistrement, à partir du nom.'}
          </p>
        )}
        <button type="button" className="bouton-clair bouton-danger" onClick={() => ((uses?.length ?? 1) > 0 ? setAsking(true) : remove())}>
          Supprimer « {titre} »
        </button>
      </div>
      {asking && <ProductDelete name={titre} uses={uses} onConfirm={remove} onCancel={() => setAsking(false)} />}
    </section>
  )
}

type CategoriesProps = { data: PageData; cat: Contenu; onBack: () => void; onChange: (c: Categorie[]) => void }

function Categories({ data, cat, onBack, onChange }: CategoriesProps) {
  const [blocked, setBlocked] = useState<string | null>(null)
  const item = data.schema.properties?.categories?.items ?? {}
  const list = cat.categories
  const set = (i: number, v: unknown) => onChange(list.map((c, j) => (j === i ? (v as Categorie) : c)))
  const remove = (i: number) => {
    const n = cat.produits.filter((p) => list[i].id && p.categorie === list[i].id).length
    if (n > 0) return setBlocked(`« ${list[i].nom} » contient ${n} produit${n > 1 ? 's' : ''}. Changez-les de catégorie, ou supprimez-les, avant de supprimer la catégorie.`)
    setBlocked(null)
    onChange(list.filter((_, j) => j !== i))
  }
  return (
    <section className="reglages" aria-labelledby="reglages-titre">
      <div className="reglages__tete">
        <button type="button" className="retour" onClick={onBack}><Icone nom="retour" />Tous les produits</button>
        <div className="reglages__titre">
          <span className="etiquette__oeillet"><Icone nom="reglages" /></span>
          <h2 id="reglages-titre" tabIndex={-1}>Catégories</h2>
        </div>
        <p className="reglages__aide">L’ordre ici est l’ordre des onglets et, sur le site, l’ordre des colonnes et des encadrés.</p>
      </div>
      <div className="champs">
        {blocked && <p role="alert" className="erreur-champ"><Icone nom="alerte" />{blocked}</p>}
        {list.map((c, i) => (
          <fieldset key={i} className="groupe">
            <legend>{c.nom || 'Nouvelle catégorie'}</legend>
            <Fields path={`categories.${i}`} schema={item} value={c} onChange={(v) => set(i, v)} />
            <div className="groupe__actions">
              <button type="button" className="bouton-clair" disabled={i === 0} onClick={() => onChange(move(list, i, i - 1))}><Icone nom="haut" />Monter</button>
              <button type="button" className="bouton-clair" disabled={i === list.length - 1} onClick={() => onChange(move(list, i, i + 1))}><Icone nom="bas" />Descendre</button>
              <button type="button" className="bouton-clair bouton-danger" onClick={() => remove(i)}>Supprimer</button>
            </div>
          </fieldset>
        ))}
        <button type="button" className="ajouter" onClick={() => onChange([...list, { id: '', nom: '', titre: '', emplacement: 'carte-encadre' }])}>
          <Icone nom="plus" />Ajouter une catégorie
        </button>
      </div>
    </section>
  )
}

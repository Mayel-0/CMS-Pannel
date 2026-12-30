import { useEffect, useRef, useState } from 'react'
import type { PageData } from './api'
import { blocsDe, champsDe, nouveauBloc, nouvelId, resume, typesDe, type Bloc, type TypeDeBloc } from './blocs'
import { Apparence } from './Apparence'
import { Fields, FormField, MoreSettings, SectionIcon } from './FormField'
import { Icone, iconeDeBloc } from './icones'
import { move } from './produits'

// Page faite de blocs : la liste dans l'ordre du site, les réglages d'un bloc, ou le choix d'un bloc à ajouter.
// La vue vient de l'éditeur : « blocs.3 » = réglages du 4e bloc, « ajouter.3 » = ajouter à cette place, null = la liste.

type Props = {
  data: PageData
  label: string
  content: unknown
  view: string | null
  onView: (v: string | null) => void
  onChange: (next: unknown) => void
  onSurvol: (i: number | null) => void
  onPages?: () => void // gestion des pages, pour qui gère le site
}

const sansCle = (b: Bloc): Bloc => { if (b.apparence !== undefined) return b; const { apparence: _, ...reste } = b; return reste as Bloc }

export function BlocEditor({ data, label, content, view, onView, onChange, onSurvol, onPages }: Props) {
  const valeur = (content ?? {}) as Record<string, unknown>
  const blocs = blocsDe(content)
  const types = typesDe(data.schema)
  const [mode, rang] = (view ?? '').split('.')
  const i = Number(rang)
  const set = (next: Bloc[]) => onChange({ ...valeur, blocs: next })
  const typeDe = (b: Bloc) => types.find((t) => t.type === b.type)
  const racine = useRef<HTMLDivElement>(null)
  const [onglet, setOnglet] = useState<'contenu' | 'style'>('contenu')
  const avant = useRef(view)

  // Le focus suit la vue : titre du bloc ouvert, ou retour sur la ligne quittée.
  useEffect(() => {
    const quitte = avant.current
    avant.current = view
    if (quitte === view) return
    const cible = view ? racine.current?.querySelector<HTMLElement>('h2') : racine.current?.querySelector<HTMLElement>(`[data-ligne="${(quitte ?? '').split('.')[1]}"]`)
    cible?.focus()
  }, [view])

  const ajouter = (t: TypeDeBloc, place: number) => {
    set([...blocs.slice(0, place), nouveauBloc(t, blocs), ...blocs.slice(place)])
    onView(`blocs.${place}`)
  }

  if (mode === 'ajouter') {
    return <div ref={racine}><Choix types={types} familles={data.schema['x-familles'] ?? {}} onBack={() => onView(null)} onPick={(t) => ajouter(t, Number.isInteger(i) ? Math.min(i, blocs.length) : blocs.length)} /></div>
  }
  if (mode === 'blocs' && blocs[i]) {
    const b = blocs[i], t = typeDe(b)
    const apparence = t?.schema.properties?.apparence ? data.schema.$defs?.style : undefined
    return (
      <div ref={racine}>
        <section className="reglages" aria-labelledby="reglages-titre" key={b.id}>
          <div className="reglages__tete">
            <button type="button" className="retour" onClick={() => onView(null)}><Icone nom="retour" />Tous les blocs</button>
            <div className="reglages__titre">
              <span className="etiquette__oeillet"><Icone nom={iconeDeBloc(t?.icone)} /></span>
              <h2 id="reglages-titre" tabIndex={-1}>{t?.nom ?? 'Bloc inconnu'}</h2>
            </div>
            {t?.aide && onglet === 'contenu' && <p className="reglages__aide">{t.aide}</p>}
            {t && apparence && (
              <div className="volets" role="tablist" aria-label="Réglages du bloc">
                {(['contenu', 'style'] as const).map((o) => (
                  <button key={o} type="button" role="tab" id={`volet-${o}`} aria-selected={onglet === o} aria-controls="volet" tabIndex={onglet === o ? 0 : -1} onClick={() => setOnglet(o)}
                    onKeyDown={(e) => { if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') { const n = o === 'contenu' ? 'style' : 'contenu'; setOnglet(n); document.getElementById(`volet-${n}`)?.focus() } }}>
                    <Icone nom={o === 'contenu' ? 'textes' : 'palette'} />{o === 'contenu' ? 'Contenu' : 'Style'}
                  </button>
                ))}
              </div>
            )}
          </div>
          {t && apparence && onglet === 'style' ? <div role="tabpanel" id="volet" aria-labelledby="volet-style">
            <Apparence path={`blocs.${i}.apparence`} schema={apparence} type={b.type} value={b.apparence} onChange={(v) => set(blocs.map((x, j) => (j === i ? sansCle({ ...x, apparence: v }) : x)))} />
          </div> : <div className="champs" role={t && apparence ? 'tabpanel' : undefined} id="volet" aria-labelledby={t && apparence ? 'volet-contenu' : undefined}>
            {t
              ? <SectionIcon.Provider value={iconeDeBloc(t.icone)}>
                  <Fields path={`blocs.${i}`} schema={champsDe(t.schema)} value={b} onChange={(v) => set(blocs.map((x, j) => (j === i ? (v as Bloc) : x)))} />
                </SectionIcon.Provider>
              : <p className="champ__aide">Ce bloc vient d’une autre version du panel. Il reste sur la page, mais ne se modifie pas ici.</p>}
            <div className="groupe__actions">
              <button type="button" className="bouton-clair" onClick={() => onView(`ajouter.${i + 1}`)}><Icone nom="plus" />Ajouter un bloc après</button>
              <button type="button" className="bouton-clair" onClick={() => { set([...blocs.slice(0, i + 1), { ...b, id: nouvelId(blocs) }, ...blocs.slice(i + 1)]); onView(`blocs.${i + 1}`) }}><Icone nom="copier" />Dupliquer</button>
              <button type="button" className="bouton-clair bouton-danger" onClick={() => { set(blocs.filter((_, j) => j !== i)); onView(null) }}><Icone nom="poubelle" />Retirer ce bloc</button>
            </div>
          </div>}
        </section>
      </div>
    )
  }

  const props = data.schema.properties ?? {}
  return (
    <div ref={racine} className="panneau__dedans">
      <div className="panneau__tete"><h1>{label}</h1></div>
      <p className="panneau__aide">La page se lit de haut en bas, bloc par bloc. Cliquez sur un bloc ici ou dans l’aperçu pour le modifier.</p>
      {blocs.length === 0 && <p className="panneau__aide">Cette page est vide pour l’instant.</p>}
      <ol className="blocs" onMouseLeave={() => onSurvol(null)}>
        {blocs.map((b, k) => {
          const t = typeDe(b), nom = t?.nom ?? 'Bloc inconnu', texte = resume(b, t?.schema)
          return (
            <li key={b.id || k} className="produit" onMouseEnter={() => onSurvol(k)}>
              <button type="button" className="ligne-bloc" data-ligne={k} onClick={() => onView(`blocs.${k}`)} onFocus={() => onSurvol(k)}>
                <span className="etiquette__oeillet"><Icone nom={iconeDeBloc(t?.icone)} /></span>
                <span className="ligne-bloc__nom">{nom}</span>
                {texte && <span className="ligne-bloc__texte">{texte}</span>}
              </button>
              <span className="produit__ordre">
                <button type="button" className="icone-bouton" disabled={k === 0} onClick={() => set(move(blocs, k, k - 1))} aria-label={`Monter « ${nom} »`}><Icone nom="haut" /></button>
                <button type="button" className="icone-bouton" disabled={k === blocs.length - 1} onClick={() => set(move(blocs, k, k + 1))} aria-label={`Descendre « ${nom} »`}><Icone nom="bas" /></button>
              </span>
            </li>
          )
        })}
      </ol>
      <button type="button" className="ajouter" onClick={() => onView('ajouter')}><Icone nom="plus" />Ajouter un bloc</button>
      {(props.titre || props.description) && (
        <MoreSettings labels={['Google', 'onglet du navigateur']} todo={0}>
          {(['titre', 'description'] as const).map((k) => props[k] && (
            <FormField key={k} name={k} schema={props[k]} value={valeur[k]} onChange={(v) => onChange({ ...valeur, [k]: v })} />
          ))}
        </MoreSettings>
      )}
      {onPages && (
        <p className="panneau__note"><Icone nom="pages" />
          <span>Ajouter, renommer ou ranger des pages : <button type="button" className="lien" onClick={onPages}>Gérer les pages</button></span></p>
      )}
    </div>
  )
}

function Choix({ types, familles, onBack, onPick }: { types: TypeDeBloc[]; familles: Record<string, string>; onBack: () => void; onPick: (t: TypeDeBloc) => void }) {
  const [filtre, setFiltre] = useState('')
  const plat = (s: string) => s.normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase()
  const vus = types.filter((t) => plat(`${t.nom} ${t.aide ?? ''}`).includes(plat(filtre)))
  return (
    <section className="reglages" aria-labelledby="choix-titre">
      <div className="reglages__tete">
        <button type="button" className="retour" onClick={onBack}><Icone nom="retour" />Tous les blocs</button>
        <div className="reglages__titre"><h2 id="choix-titre" tabIndex={-1}>Ajouter un bloc</h2></div>
        <div className="champ champ--filtre">
          <label htmlFor="filtre-blocs" className="sr-only">Chercher un bloc</label>
          <input id="filtre-blocs" type="search" placeholder="Chercher" value={filtre} onChange={(e) => setFiltre(e.target.value)} />
        </div>
      </div>
      <div className="champs">
        {vus.length === 0 && <p className="champ__aide" role="status">Aucun bloc ne correspond à « {filtre} ».</p>}
        {Object.entries(familles).map(([f, nom]) => {
          const l = vus.filter((t) => t.famille === f)
          return l.length > 0 && (
            <div key={f} className="famille">
              <h3>{nom}</h3>
              <ul>
                {l.map((t) => (
                  <li key={t.type}>
                    <button type="button" className="ligne-bloc" onClick={() => onPick(t)}>
                      <span className="etiquette__oeillet"><Icone nom={iconeDeBloc(t.icone)} /></span>
                      <span className="ligne-bloc__nom">{t.nom}</span>
                      <span className="ligne-bloc__texte">{t.aide}</span>
                    </button>
                  </li>
                ))}
              </ul>
            </div>
          )
        })}
      </div>
    </section>
  )
}

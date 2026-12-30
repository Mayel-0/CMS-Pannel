import { useContext, useEffect, useRef, useState } from 'react'
import { ApercuBlocs } from './ApercuBlocs'
import { getHistory, getPage, getSite, type Modele, type PageData, type Site } from './api'
import { BlocEditor } from './BlocEditor'
import { estEnBlocs } from './blocs'
import { PagesDuSite } from './champs'
import { CsrfContext } from './csrf'
import { DESIGN_PAGE, DesignContext, type Design } from './design'
import { DesignEditor } from './DesignEditor'
import { EditorHeader, GLOBAL_LABEL, GLOBAL_PAGE, SaveButton, SaveStatus, UndoRedo } from './EditorHeader'
import { Fields, FormField, MoreSettings, PageValues, SectionIcon } from './FormField'
import { GestionPages } from './GestionPages'
import { History } from './History'
import { PhotoRetirable } from './ImageField'
import { Icone, iconeDeSection } from './icones'
import { Preview, SizeToggle, type Active } from './Preview'
import { UnsavedContext } from './unsaved'
import { findSection, kindOf, sectionsOf, type Section } from './schema'
import { messageOf, usePage, type Load, type SaveState } from './usePage'
import { Catalogue } from './Catalogue'
import { isCatalogue } from './produits'

type Props = { csrf: string; email?: string; onLogout?: () => void; modeles?: Modele[]; onSites?: () => void; onCle?: () => void }
type View = 'edit' | 'history'
type Pane = 'modifier' | 'apercu'

const AUCUNE_PAGE: Site['pages'] = []
const NARROW = '(max-width: 899px)'
const TOAST_MS = 4000 // le toast « C'est en ligne » reste 4 s

// Écran étroit, suivi pendant le redimensionnement (même seuil que le CSS ; absent de jsdom : écran large).
function useNarrow() {
  const [narrow, setNarrow] = useState(() => window.matchMedia?.(NARROW).matches ?? false)
  useEffect(() => {
    const mq = window.matchMedia?.(NARROW)
    if (!mq) return
    const on = () => setNarrow(mq.matches)
    mq.addEventListener('change', on)
    return () => mq.removeEventListener('change', on)
  }, [])
  return narrow
}

// Toast de succès : affiché à chaque enregistrement réussi, puis retiré.
function useToast(save: SaveState) {
  const [shown, setShown] = useState(false)
  useEffect(() => {
    if (save.kind !== 'ok') return
    setShown(true)
    const t = setTimeout(() => setShown(false), TOAST_MS)
    return () => clearTimeout(t)
  }, [save])
  return shown
}

// Dernier enregistrement de chaque page, lu une fois dans l'historique (vide si l'historique est indisponible).
function useLastSaves(save: SaveState, current: string | null) {
  const [last, setLast] = useState<Record<string, Date>>({})
  useEffect(() => {
    let alive = true
    getHistory()
      .then(({ entries }) => {
        if (!alive) return
        const byPage: Record<string, Date> = {}
        for (const e of entries) {
          const d = new Date(e.date)
          if (!Number.isNaN(d.getTime()) && !(byPage[e.page] > d)) byPage[e.page] = d
        }
        setLast(byPage)
      })
      .catch(() => undefined) // sans historique, l'état dit seulement « Tout est en ligne »
    return () => { alive = false }
  }, [])
  useEffect(() => {
    if (save.kind === 'ok' && current) setLast((l) => ({ ...l, [current]: save.at }))
  }, [save])
  return current ? last[current] : undefined
}

export function Editor({ csrf, email = '', onLogout = () => undefined, modeles = [], onSites, onCle }: Props) {
  const [site, setSite] = useState<Load<Site>>({ state: 'loading' })
  const [current, setCurrent] = useState<string | null>(null)
  const [view, setView] = useState<View>('edit')
  const [pane, setPane] = useState<Pane>('modifier')
  const narrow = useNarrow()
  // Écran étroit : l'aperçu démarre en mobile, la version ordinateur reste à un clic.
  const [mobile, setMobile] = useState(narrow)
  const { guard } = useContext(UnsavedContext)
  const { page, content, changes, save, update, submit, discard, undo, redo, canUndo, canRedo } = usePage(current, csrf)
  const toast = useToast(save)
  const lastSave = useLastSaves(save, current)
  const [active, setActive] = useState<Active>(null)
  const [hover, setHover] = useState<string | null>(null)
  const [section, setSection] = useState<string | null>(null)
  const [gererPages, setGererPages] = useState(false)
  const [survolBloc, setSurvolBloc] = useState<number | null>(null)
  const [design, setDesign] = useState<Design | null>(null) // design enregistré, repris par les blocs
  const [surPage, setSurPage] = useState<string | null>(null) // dernière page ouverte : le design se règle en la regardant
  const [pending, setPending] = useState<string | null>(null) // champ à ouvrir après le rendu (clic sur le site)

  // Le repère et la section ouverte repartent de zéro à chaque page.
  useEffect(() => { setActive(null); setHover(null); setSection(null); setSurvolBloc(null) }, [current])

  useEffect(() => {
    if (!pending) return
    openField(pending)
    setPending(null)
  }, [pending])

  useEffect(() => {
    getSite()
      .then((data) => {
        setSite({ state: 'ok', data })
        setCurrent(data.pages.find((p) => p.id !== GLOBAL_PAGE && p.id !== DESIGN_PAGE)?.id ?? data.pages[0]?.id ?? null)
      })
      .catch((e) => setSite({ state: 'error', message: messageOf(e) }))
  }, [])

  const aUnDesign = site.state === 'ok' && site.data.constructeur === true && site.data.pages.some((p) => p.id === DESIGN_PAGE)
  useEffect(() => {
    if (!aUnDesign || (current === DESIGN_PAGE && save.kind !== 'ok')) return
    let alive = true
    getPage(DESIGN_PAGE).then((d) => { if (alive) setDesign(d.content as Design) }).catch(() => undefined) // sans lui, les blocs gardent des couleurs neutres
    return () => { alive = false }
  }, [aUnDesign, current === DESIGN_PAGE, save.kind === 'ok'])
  useEffect(() => { if (current && current !== DESIGN_PAGE && current !== GLOBAL_PAGE) setSurPage(current) }, [current])

  // Après un changement de pages : relit la liste, et ouvre la page demandée (ou l'accueil si la page ouverte a disparu).
  async function rechargerPages(ouvrir?: string) {
    const data = await getSite()
    setSite({ state: 'ok', data })
    if (ouvrir) { setView('edit'); setCurrent(ouvrir) }
    else if (!data.pages.some((p) => p.id === current)) setCurrent(data.pages[0]?.id ?? null)
  }

  // Ctrl/Cmd + S enregistre la page ouverte au lieu d'enregistrer la page web.
  const submitRef = useRef(submit)
  submitRef.current = submit
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
        e.preventDefault()
        void submitRef.current()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  useEffect(() => {
    window.addEventListener('editeur:annuler', undo)
    window.addEventListener('editeur:retablir', redo)
    return () => { window.removeEventListener('editeur:annuler', undo); window.removeEventListener('editeur:retablir', redo) }
  }, [undo, redo])

  if (site.state === 'loading') return <main className="attente"><p>Chargement…</p></main>
  if (site.state === 'error') return <main className="attente"><p role="alert" className="erreur-champ">{site.message}</p></main>

  const pages = site.data.pages
  const enBlocs = site.data.constructeur === true
  const prive = enBlocs && !site.data.adresse
  const gerePages = enBlocs && site.data.gerer === true
  const contact = site.data.contact
  const hasGlobal = pages.some((p) => p.id === GLOBAL_PAGE)
  const home = enBlocs ? site.data.adresse : pages.find((p) => p.id === 'accueil')?.url ?? pages.find((p) => p.url)?.url
  const editing = view === 'edit' && page.state === 'ok'
  const openPage = (id: string) => guard(() => { setView('edit'); setCurrent(id) })
  // Ouvrir une section fait défiler l'aperçu jusqu'à elle (chemin de section, sans étiquette).
  const openSection = (id: string | null, path?: string) => { setSection(id); setActive(path ? { path, label: '' } : null) }
  const catalogue = page.state === 'ok' && isCatalogue(page.data.schema)
  // Catalogue : « produits.12.nom » ouvre la fiche n° 12 ; ailleurs, la partie de 1er niveau.
  const pick = (path: string) => { setPane('modifier'); setSection(path.split('.').slice(0, catalogue ? 2 : 1).join('.')); setPending(path) }
  const size = <SizeToggle mobile={mobile} onChange={setMobile} />
  const history = { canUndo: editing && canUndo, canRedo: editing && canRedo, onUndo: undo, onRedo: redo }
  const enDesign = current === DESIGN_PAGE
  const pageLabel = current === GLOBAL_PAGE ? GLOBAL_LABEL : page.state === 'ok' ? page.data.label : ''

  return (
    <CsrfContext.Provider value={csrf}>
      <div className="app">
        <EditorHeader
          pages={pages} current={view === 'edit' ? current : null} email={email} changes={changes} save={save} lastSave={lastSave}
          siteName={site.data.name}
          prive={prive} onSites={onSites} onCle={onCle} onPages={gerePages ? () => guard(() => { discard(); setGererPages(true) }) : undefined}
          canEdit={editing} narrow={narrow} siteUrl={home} {...history}
          onPage={openPage} onSave={() => void submit()} onCancel={() => guard(discard)}
          onHistory={() => guard(() => setView('history'))} onLogout={onLogout}
        >
          {size}
        </EditorHeader>
        {view === 'history' ? (
          <div className="corps corps--plein"><History onRestored={() => { discard(); void rechargerPages() }} /></div>
        ) : (
          <>
            <div className="corps" data-vue={pane}>
              <aside className="panneau" aria-label="Contenu de la page">
                {save.kind === 'error' && (
                  <div className="alerte" role="alert">
                    <Icone nom="alerte" />
                    <div>
                      <strong>{prive ? 'Pas encore enregistré' : 'Pas encore en ligne'}</strong>
                      <p>Vos modifications sont toujours là, rien n’est perdu.</p>
                      <p>{save.text}</p>
                      <div className="alerte__actions">
                        <button type="button" className="bouton-clair" onClick={() => void submit()}>Réessayer</button>
                        {contact && <WriteToMael contact={contact} />}
                      </div>
                    </div>
                  </div>
                )}
                <DesignContext.Provider value={enDesign ? (content as Design) : design}><PagesDuSite.Provider value={enBlocs ? pages : AUCUNE_PAGE}><PhotoRetirable.Provider value={enBlocs}>
                {current === null ? <EmptyPage contact={contact} />
                  : page.state === 'loading' ? <Skeleton />
                  : page.state === 'error' ? <p role="alert" className="erreur-champ panneau__dedans">{page.message}</p>
                  : catalogue ? <Catalogue data={page.data} content={content} pages={pages} view={section} onView={setSection} onChange={update} />
                  : page.data.schema['x-design'] ? <DesignEditor data={page.data} content={content} view={section} onView={setSection} onChange={update} prive={prive}
                      retour={pages.find((p) => p.id === surPage)?.label} onRetour={() => openPage(surPage ?? pages[0].id)} />
                  : estEnBlocs(page.data.schema) ? <BlocEditor data={page.data} label={pageLabel} content={content} view={section} onView={setSection} onChange={update} onSurvol={setSurvolBloc}
                      onPages={gerePages ? () => guard(() => { discard(); setGererPages(true) }) : undefined} />
                  : <PageForm data={page.data} label={pageLabel} content={content} section={section} onSection={openSection}
                      onChange={update} onActive={setActive} onHover={setHover} contact={contact} interne={enBlocs}
                      onGlobal={hasGlobal && current !== GLOBAL_PAGE ? () => openPage(GLOBAL_PAGE) : undefined} />}
                </PhotoRetirable.Provider></PagesDuSite.Provider></DesignContext.Provider>
              </aside>
              {page.state === 'ok' && current && enBlocs && page.data.id === current && (
                <ApercuBlocs key={current} pageId={current} label={pageLabel} content={content} mobile={mobile} survol={survolBloc} tools={narrow ? size : undefined} sur={current === GLOBAL_PAGE || enDesign ? surPage ?? undefined : undefined}
                  actif={section?.startsWith('blocs.') ? Number(section.split('.')[1]) : null}
                  onPick={(i) => { if (current === GLOBAL_PAGE || enDesign) return; setPane('modifier'); setSection(`blocs.${i}`) }} />
              )}
              {page.state === 'ok' && current && !enBlocs && (
                <Preview
                  url={page.data.url} label={pageLabel} mobile={mobile} pageId={current} shown={pane === 'apercu'}
                  content={content} active={active} hover={hover} onPick={pick} tools={narrow ? size : undefined}
                />
              )}
            </div>
            {narrow && (
              <div className="pied">
                <div className="pied__etat">
                  <SaveStatus changes={changes} save={save} lastSave={lastSave} prive={prive} />
                  <UndoRedo {...history} />
                </div>
                <div className="pied__actions">
                  <div className="taille" role="group" aria-label="Affichage">
                    <button type="button" aria-pressed={pane === 'modifier'} onClick={() => setPane('modifier')}>Modifier</button>
                    <button type="button" aria-pressed={pane === 'apercu'} onClick={() => setPane('apercu')}>Aperçu</button>
                  </div>
                  <SaveButton changes={changes} save={save} canEdit={editing} onSave={() => void submit()} prive={prive} />
                </div>
              </div>
            )}
          </>
        )}
        {toast && (
          <div className="toast" role="status">
            <span className="toast__tampon"><Icone nom="coche" /></span>
            {prive
              ? <div><strong>C’est enregistré</strong><p>Vous pourrez revenir à cette version de « {pageLabel} » à tout moment.</p></div>
              : <div><strong>C’est en ligne</strong><p>Vos clients voient déjà la nouvelle version de « {pageLabel} ».</p></div>}
          </div>
        )}
        {gererPages && <GestionPages pages={pages} modeles={modeles} csrf={csrf} onFermer={() => setGererPages(false)} onChange={rechargerPages} />}
      </div>
    </CsrfContext.Provider>
  )
}

function Skeleton() {
  return (
    <div className="squelette" aria-busy="true">
      <p className="sr-only">Chargement…</p>
      {Array.from({ length: 6 }, (_, i) => <div key={i} />)}
    </div>
  )
}

// Adresse prise dans la configuration du panel (sites.yaml), jamais écrite dans le code.
function WriteToMael({ contact }: { contact: string }) {
  return <a className="bouton-clair" href={`mailto:${encodeURIComponent(contact).replace('%40', '@')}`}>Écrire à Maël</a>
}

// Illustration : un crochet libre sur le panneau perforé, une étiquette en pointillés (Léa).
function EmptyPage({ contact }: { contact?: string }) {
  return (
    <div className="vide">
      <svg className="illu" viewBox="0 0 168 132" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <g fill="currentColor" stroke="none" opacity=".25">
          {[[16, 16], [52, 16], [88, 16], [124, 16], [16, 52], [124, 52], [16, 88], [52, 88], [124, 88], [16, 124], [88, 124], [124, 124]].map(([x, y]) => <circle key={`${x}-${y}`} cx={x} cy={y} r="3" />)}
        </g>
        <path d="M70 46v14a8 8 0 0 0 16 0" />
        <path d="M60 80h44l12 12-12 12H60z" strokeDasharray="6 6" />
        <circle className="a" cx="70" cy="92" r="3.5" stroke="none" />
      </svg>
      <h2>Rien à modifier ici pour l’instant</h2>
      <p>Cette page n’a pas encore de partie modifiable. Si vous voulez changer quelque chose dessus, écrivez à Maël : il l’ajoute.</p>
      {contact && <WriteToMael contact={contact} />}
    </div>
  )
}

const fieldOf = (t: EventTarget | null) => (t instanceof Element ? t.closest<HTMLElement>('[data-path]') : null)
const activeOf = (el: HTMLElement | null): Active =>
  el?.dataset.path ? { path: el.dataset.path, label: el.querySelector('label')?.textContent?.trim() ?? '' } : null

// Clic sur un texte du site : ouvre le bloc du champ, le fait défiler et y met le focus (ce qui pose le repère).
function openField(path: string) {
  const field = [...document.querySelectorAll<HTMLElement>('.panneau [data-path]')].find((e) => e.dataset.path === path)
  if (!field) return
  for (let d = field.closest('details'); d; d = d.parentElement?.closest('details') ?? null) d.open = true
  const reduce = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
  field.scrollIntoView?.({ block: 'center', behavior: reduce ? 'auto' : 'smooth' })
  field.querySelector<HTMLElement>('[contenteditable], input:not([tabindex="-1"]), textarea, select, button')?.focus({ preventScroll: true })
}

type FormProps = {
  data: PageData
  label: string
  content: unknown
  section: string | null
  onSection: (id: string | null, path?: string) => void
  onChange: (next: unknown) => void
  onActive: (a: Active) => void
  onHover: (path: string | null) => void
  onGlobal?: () => void
  contact?: string
  interne?: boolean // site en blocs : son adresse est donnée dans le menu
}

// Une page = la liste de ses parties (propriétés de 1er niveau du schéma) ; un clic ouvre les réglages d'une partie.
function PageForm({ data, label, content, section, onSection, onChange, onActive, onHover, onGlobal, contact, interne }: FormProps) {
  const values = (content ?? {}) as Record<string, unknown>
  const sections = kindOf(data.schema) === 'object' ? sectionsOf(data.schema) : []
  const open = findSection(sections, section)
  const root = useRef<HTMLFormElement>(null)
  const previous = useRef<string | null>(section)

  // Focus : sur le titre de la partie ouverte, ou sur son bouton au retour à la liste.
  useEffect(() => {
    const before = previous.current
    previous.current = section
    if (before === section) return
    const back = findSection(sections, before)?.id
    const target = section
      ? root.current?.querySelector<HTMLElement>('.reglages h2')
      : [...(root.current?.querySelectorAll<HTMLElement>('[data-section]') ?? [])].find((b) => b.dataset.section === back)
    target?.focus()
  }, [section])

  if (sections.length === 0) return <EmptyPage contact={contact} />

  const tag = (s: Section) => (
    <li key={s.id}>
      <button type="button" className="etiquette" data-section={s.id} onClick={() => onSection(s.id, s.members[0][0])}>
        <span className="etiquette__oeillet"><Icone nom={iconeDeSection(s.icone)} /></span>
        <span className="etiquette__nom">{s.title}</span>{' '}
        {s.description && <span className="etiquette__aide">{s.description}</span>}
        <Icone nom="chevron" />
      </button>
    </li>
  )
  const plus = sections.filter((s) => s.plus)

  return (
    <PageValues.Provider value={values}>
    <form
      ref={root}
      onSubmit={(e) => e.preventDefault()}
      onFocus={(e) => { const a = activeOf(fieldOf(e.target)); if (a) onActive(a) }}
      onMouseOver={(e) => onHover(fieldOf(e.target)?.dataset.path ?? null)}
      onMouseLeave={() => onHover(null)}
    >
      {open ? (
        <SectionSettings section={open} values={values} onBack={() => onSection(null)} onChange={onChange} />
      ) : (
        <div className="panneau__dedans">
          <div className="panneau__tete">
            <h1>{label}</h1>
            {data.url && !interne && (
              <a className="lien" href={data.url} target="_blank" rel="noreferrer">
                Voir cette page en ligne<Icone nom="dehors" /><span className="sr-only"> (nouvel onglet)</span>
              </a>
            )}
          </div>
          <p className="panneau__aide">Choisissez une partie de la page. Le résultat s’affiche dans l’aperçu avant d’être mis en ligne.</p>
          <h2 className="sr-only">Parties de la page</h2>
          <ul className="sections">{sections.filter((s) => !s.plus).map(tag)}</ul>
          {plus.length > 0 && (
            <MoreSettings labels={plus.map((s) => s.title)} todo={0} initiallyOpen={plus.some((s) => s === findSection(sections, previous.current))}>
              <ul className="sections">{plus.map(tag)}</ul>
            </MoreSettings>
          )}
          {onGlobal && (
            <p className="panneau__note">
              <Icone nom="infos" />
              <span>Téléphone, adresse et horaires d’ouverture se changent dans{' '}
                <button type="button" className="lien" onClick={onGlobal}>{GLOBAL_LABEL}</button>, une seule fois pour tout le site.</span>
            </p>
          )}
        </div>
      )}
    </form>
    </PageValues.Provider>
  )
}

type SectionProps = { section: Section; values: Record<string, unknown>; onBack: () => void; onChange: (next: unknown) => void }

// Réglages d'une section. Groupe : ses champs sont posés comme ceux d'un objet, chacun à son chemin d'origine.
function SectionSettings({ section, values, onBack, onChange }: SectionProps) {
  const [name, schema] = section.members[0]
  const group = section.members.length > 1
  const isObject = !group && kindOf(schema) === 'object' && schema['x-widget'] !== 'image'
  const icone = iconeDeSection(section.icone)
  const setOne = (v: unknown) => onChange({ ...values, [name]: v })
  return (
    <section className="reglages" aria-labelledby="reglages-titre">
      <div className="reglages__tete">
        <button type="button" className="retour" onClick={onBack}>
          <Icone nom="retour" />Toutes les parties
        </button>
        <div className="reglages__titre">
          <span className="etiquette__oeillet"><Icone nom={icone} /></span>
          <h2 id="reglages-titre" tabIndex={-1}>{section.title}</h2>
        </div>
        {section.description && (isObject || group) && <p className="reglages__aide">{section.description}</p>}
      </div>
      <div className="champs">
        <SectionIcon.Provider value={icone}>
          {group
            ? <Fields path="" schema={{ type: 'object', properties: Object.fromEntries(section.members) }} value={values} onChange={onChange} />
            : isObject
              ? <Fields path={name} schema={schema} value={values[name]} onChange={setOne} />
              : <FormField name={name} schema={schema} value={values[name]} onChange={setOne} />}
        </SectionIcon.Provider>
      </div>
    </section>
  )
}

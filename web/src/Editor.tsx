import { useContext, useEffect, useRef, useState } from 'react'
import { getSite, type PageData, type Site } from './api'
import { CsrfContext } from './csrf'
import { EditorHeader } from './EditorHeader'
import { Fields, FormField } from './FormField'
import { History } from './History'
import { Preview, SizeToggle, type Active } from './Preview'
import { UnsavedContext } from './unsaved'
import { kindOf, type Schema } from './schema'
import { messageOf, usePage, type Load } from './usePage'

type Props = { csrf: string; email?: string; onLogout?: () => void }
type View = 'edit' | 'history'
type Pane = 'modifier' | 'apercu'

const NARROW = '(max-width: 899px)'

export function Editor({ csrf, email = '', onLogout = () => undefined }: Props) {
  const [site, setSite] = useState<Load<Site>>({ state: 'loading' })
  const [current, setCurrent] = useState<string | null>(null)
  const [view, setView] = useState<View>('edit')
  const [pane, setPane] = useState<Pane>('modifier')
  // Écran étroit (même seuil que le CSS) : l'aperçu démarre en mobile, la version ordinateur reste à un clic.
  const [mobile, setMobile] = useState(() => window.matchMedia?.(NARROW).matches ?? false)
  const { guard } = useContext(UnsavedContext)
  const { page, content, changes, save, update, submit, discard, undo, redo, canUndo, canRedo } = usePage(current, csrf)
  const [active, setActive] = useState<Active>(null)
  const [hover, setHover] = useState<string | null>(null)
  const [section, setSection] = useState<string | null>(null)
  const [pending, setPending] = useState<string | null>(null) // champ à ouvrir après le rendu (clic sur le site)

  // Le repère et la section ouverte repartent de zéro à chaque page.
  useEffect(() => { setActive(null); setHover(null); setSection(null) }, [current])

  useEffect(() => {
    if (!pending) return
    openField(pending)
    setPending(null)
  }, [pending])

  useEffect(() => {
    getSite()
      .then((data) => {
        setSite({ state: 'ok', data })
        setCurrent(data.pages.find((p) => p.id !== 'global')?.id ?? data.pages[0]?.id ?? null)
      })
      .catch((e) => setSite({ state: 'error', message: messageOf(e) }))
  }, [])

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

  if (site.state === 'loading') return <main><p>Chargement…</p></main>
  if (site.state === 'error') return <main><p role="alert" className="error">{site.message}</p></main>

  const pages = site.data.pages
  const home = pages.find((p) => p.id === 'accueil')?.url ?? pages.find((p) => p.url)?.url
  const editing = view === 'edit' && page.state === 'ok'
  const openPage = (id: string) => guard(() => { setView('edit'); setCurrent(id) })
  // Ouvrir une section fait défiler l'aperçu jusqu'à elle (chemin de section, sans étiquette).
  const openSection = (key: string | null) => { setSection(key); setActive(key ? { path: key, label: '' } : null) }
  const pick = (path: string) => { setPane('modifier'); setSection(path.split('.')[0]); setPending(path) }
  const size = <SizeToggle mobile={mobile} onChange={setMobile} />

  return (
    <CsrfContext.Provider value={csrf}>
      <div className="app">
        <EditorHeader
          pages={pages} current={view === 'edit' ? current : null} email={email} changes={changes} save={save}
          canEdit={editing} canUndo={editing && canUndo} canRedo={editing && canRedo} siteUrl={home}
          onPage={openPage} onSave={() => void submit()} onCancel={() => guard(discard)} onUndo={undo} onRedo={redo}
          onHistory={() => guard(() => setView('history'))} onLogout={onLogout}
        >
          {size}
        </EditorHeader>
        {save.kind === 'error' && (
          <div className="alerte" role="alert">
            <p>{save.text}</p>
            <button type="button" className="bouton" onClick={() => void submit()}>Réessayer</button>
          </div>
        )}
        {view === 'history' ? (
          <div className="corps corps--plein"><History /></div>
        ) : (
          <>
            <div className="corps" data-vue={pane}>
              <aside className="panneau" aria-label="Contenu de la page">
                {current === null ? <p className="panneau__aide">Aucune page à modifier.</p>
                  : page.state === 'loading' ? <Skeleton />
                  : page.state === 'error' ? <p role="alert" className="error panneau__aide">{page.message}</p>
                  : <PageForm data={page.data} content={content} section={section} onSection={openSection}
                      onChange={update} onActive={setActive} onHover={setHover} />}
              </aside>
              {page.state === 'ok' && current && (
                <Preview
                  url={page.data.url} label={page.data.label} mobile={mobile} pageId={current} shown={pane === 'apercu'}
                  content={content} active={active} hover={hover} onPick={pick} tools={size}
                />
              )}
            </div>
            <div className="bascule" role="group" aria-label="Affichage">
              <button type="button" aria-pressed={pane === 'modifier'} onClick={() => setPane('modifier')}>Modifier</button>
              <button type="button" aria-pressed={pane === 'apercu'} onClick={() => setPane('apercu')}>Aperçu</button>
            </div>
          </>
        )}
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
  field.querySelector<HTMLElement>('input, textarea, select')?.focus({ preventScroll: true })
}

const titleOf = (key: string, s: Schema) => s.title ?? key

function countOf(s: Schema, value: unknown): string {
  const kind = kindOf(s)
  if (kind === 'array') {
    const n = Array.isArray(value) ? value.length : 0
    return `${n} élément${n > 1 ? 's' : ''}`
  }
  if (kind !== 'object' || s['x-widget'] === 'image') return ''
  const n = Object.keys(s.properties ?? {}).length
  return `${n} champ${n > 1 ? 's' : ''}`
}

type FormProps = {
  data: PageData
  content: unknown
  section: string | null
  onSection: (key: string | null) => void
  onChange: (next: unknown) => void
  onActive: (a: Active) => void
  onHover: (path: string | null) => void
}

// Une page = la liste de ses sections (propriétés de 1er niveau du schéma) ; un clic ouvre les réglages d'une section.
function PageForm({ data, content, section, onSection, onChange, onActive, onHover }: FormProps) {
  const values = (content ?? {}) as Record<string, unknown>
  const fields = kindOf(data.schema) === 'object' ? Object.entries(data.schema.properties ?? {}) : []
  const open = fields.find(([key]) => key === section)
  const root = useRef<HTMLFormElement>(null)
  const previous = useRef<string | null>(section)

  // Focus : sur le titre de la section ouverte, ou sur son bouton au retour à la liste.
  useEffect(() => {
    const before = previous.current
    previous.current = section
    if (before === section) return
    const target = section
      ? root.current?.querySelector<HTMLElement>('.reglages h2')
      : [...(root.current?.querySelectorAll<HTMLElement>('[data-section]') ?? [])].find((b) => b.dataset.section === before)
    target?.focus()
  }, [section])

  return (
    <form
      ref={root}
      onSubmit={(e) => e.preventDefault()}
      onFocus={(e) => { const a = activeOf(fieldOf(e.target)); if (a) onActive(a) }}
      onMouseOver={(e) => onHover(fieldOf(e.target)?.dataset.path ?? null)}
      onMouseLeave={() => onHover(null)}
    >
      {open ? (
        <SectionSettings name={open[0]} schema={open[1]} value={values[open[0]]} onBack={() => onSection(null)}
          onChange={(v) => onChange({ ...values, [open[0]]: v })} />
      ) : (
        <>
          <div className="panneau__tete">
            <h1>{data.label}</h1>
            {data.url && <a href={data.url} target="_blank" rel="noreferrer">Voir en ligne</a>}
          </div>
          <p className="panneau__aide">Choisissez une section pour modifier ses textes. L’aperçu suit la frappe ; pensez à enregistrer.</p>
          <h2 className="sr-only">Sections</h2>
          <ul className="sections">
            {fields.map(([key, sub]) => (
              <li key={key}>
                <button type="button" data-section={key} onClick={() => onSection(key)}>
                  <span className="sections__titre">{titleOf(key, sub)}</span>{' '}
                  <span className="sections__nombre">{countOf(sub, values[key])}</span>
                </button>
              </li>
            ))}
          </ul>
        </>
      )}
    </form>
  )
}

type SectionProps = { name: string; schema: Schema; value: unknown; onBack: () => void; onChange: (v: unknown) => void }

function SectionSettings({ name, schema, value, onBack, onChange }: SectionProps) {
  const isObject = kindOf(schema) === 'object' && schema['x-widget'] !== 'image'
  return (
    <section className="reglages" aria-labelledby="reglages-titre">
      <div className="reglages__tete">
        <button type="button" className="reglages__retour" onClick={onBack}>
          <span aria-hidden="true">‹</span> Toutes les sections
        </button>
        <h2 id="reglages-titre" tabIndex={-1}>{titleOf(name, schema)}</h2>
      </div>
      <div className="section__champs">
        {schema.description && isObject && <p className="hint">{schema.description}</p>}
        {isObject
          ? <Fields path={name} schema={schema} value={value} onChange={onChange} />
          : <FormField name={name} schema={schema} value={value} onChange={onChange} />}
      </div>
    </section>
  )
}

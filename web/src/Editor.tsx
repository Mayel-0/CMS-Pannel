import { useContext, useEffect, useRef, useState } from 'react'
import { getSite, type PageData, type Site } from './api'
import { CsrfContext } from './csrf'
import { EditorHeader } from './EditorHeader'
import { FormField } from './FormField'
import { History } from './History'
import { Preview, type Active } from './Preview'
import { UnsavedContext } from './unsaved'
import { kindOf, type Schema } from './schema'
import { messageOf, usePage, type Load } from './usePage'

type Props = { csrf: string; email?: string; onLogout?: () => void }
type View = 'edit' | 'history'
type Pane = 'modifier' | 'apercu'

export function Editor({ csrf, email = '', onLogout = () => undefined }: Props) {
  const [site, setSite] = useState<Load<Site>>({ state: 'loading' })
  const [current, setCurrent] = useState<string | null>(null)
  const [view, setView] = useState<View>('edit')
  const [pane, setPane] = useState<Pane>('modifier')
  const [mobile, setMobile] = useState(false)
  const { guard } = useContext(UnsavedContext)
  const { page, content, changes, save, update, submit, discard } = usePage(current, csrf)
  const [active, setActive] = useState<Active>(null)
  const [hover, setHover] = useState<string | null>(null)

  // Le repère repart de zéro à chaque page.
  useEffect(() => { setActive(null); setHover(null) }, [current])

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

  return (
    <CsrfContext.Provider value={csrf}>
      <div className="app">
        <EditorHeader
          pages={pages} current={view === 'edit' ? current : null} email={email} changes={changes} save={save}
          canEdit={editing} siteUrl={home}
          onPage={openPage} onSave={() => void submit()} onCancel={() => guard(discard)}
          onHistory={() => guard(() => setView('history'))} onLogout={onLogout}
        >
          <div className="taille" role="group" aria-label="Taille de l’aperçu">
            <button type="button" aria-pressed={!mobile} onClick={() => setMobile(false)}>Ordinateur</button>
            <button type="button" aria-pressed={mobile} onClick={() => setMobile(true)}>Téléphone</button>
          </div>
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
                  : <PageForm data={page.data} content={content} onChange={update} onActive={setActive} onHover={setHover} />}
              </aside>
              {page.state === 'ok' && current && (
                <Preview
                  url={page.data.url} label={page.data.label} mobile={mobile} pageId={current}
                  content={content} active={active} hover={hover} onPick={(path) => { setPane('modifier'); openField(path) }}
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

type FormProps = {
  data: PageData
  content: unknown
  onChange: (next: unknown) => void
  onActive: (a: Active) => void
  onHover: (path: string | null) => void
}

const fieldOf = (t: EventTarget | null) => (t instanceof Element ? t.closest<HTMLElement>('[data-path]') : null)
const activeOf = (el: HTMLElement | null): Active =>
  el?.dataset.path ? { path: el.dataset.path, label: el.querySelector('label')?.textContent?.trim() ?? '' } : null

// Clic sur un texte du site : ouvre la section du champ, le fait défiler et y met le focus (ce qui pose le repère).
function openField(path: string) {
  const field = [...document.querySelectorAll<HTMLElement>('.panneau [data-path]')].find((e) => e.dataset.path === path)
  if (!field) return
  for (let d = field.closest('details'); d; d = d.parentElement?.closest('details') ?? null) d.open = true
  const reduce = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
  field.scrollIntoView?.({ block: 'center', behavior: reduce ? 'auto' : 'smooth' })
  field.querySelector<HTMLElement>('input, textarea, select')?.focus({ preventScroll: true })
}

// Une section repliable par propriété de 1er niveau du schéma ; seule la 1ʳᵉ est ouverte au chargement.
function PageForm({ data, content, onChange, onActive, onHover }: FormProps) {
  const values = (content ?? {}) as Record<string, unknown>
  const fields = kindOf(data.schema) === 'object' ? Object.entries(data.schema.properties ?? {}) : []
  const set = (key: string, v: unknown) => onChange({ ...values, [key]: v })

  return (
    <form
      onSubmit={(e) => e.preventDefault()}
      onFocus={(e) => onActive(activeOf(fieldOf(e.target)))}
      onMouseOver={(e) => onHover(fieldOf(e.target)?.dataset.path ?? null)}
      onMouseLeave={() => onHover(null)}
    >
      <div className="panneau__tete">
        <h1>{data.label}</h1>
        {data.url && <a href={data.url} target="_blank" rel="noreferrer">Voir en ligne</a>}
      </div>
      <p className="panneau__aide">Modifiez un texte : le site à droite montre la page. Pensez à enregistrer.</p>
      {fields.map(([key, sub], i) => <Section key={key} name={key} schema={sub} value={values[key]} open={i === 0} onChange={(v) => set(key, v)} />)}
    </form>
  )
}

type SectionProps = { name: string; schema: Schema; value: unknown; open: boolean; onChange: (v: unknown) => void }

function Section({ name, schema, value, open, onChange }: SectionProps) {
  const isObject = kindOf(schema) === 'object' && schema['x-widget'] !== 'image'
  const props = isObject ? Object.entries(schema.properties ?? {}) : []
  const obj = (value ?? {}) as Record<string, unknown>
  return (
    <details className="section" open={open}>
      <summary>{schema.title ?? name}{isObject && <span>{props.length} champ{props.length > 1 ? 's' : ''}</span>}</summary>
      <div className="section__champs">
        {schema.description && isObject && <p className="hint">{schema.description}</p>}
        {isObject
          ? props.map(([k, sub]) => <FormField key={k} name={k} path={`${name}.${k}`} schema={sub} value={obj[k]} onChange={(v) => onChange({ ...obj, [k]: v })} />)
          : <FormField name={name} schema={schema} value={value} onChange={onChange} />}
      </div>
    </details>
  )
}

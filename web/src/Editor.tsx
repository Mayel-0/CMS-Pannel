import { useContext, useEffect, useState } from 'react'
import { getPage, getSite, savePage, type PageData, type Site } from './api'
import { CsrfContext } from './csrf'
import { FormField } from './FormField'
import { UnsavedContext } from './unsaved'
import { kindOf } from './schema'

type Load<T> = { state: 'loading' } | { state: 'error'; message: string } | { state: 'ok'; data: T }

const messageOf = (e: unknown) => (e instanceof Error ? e.message : 'Une erreur est survenue.')

export function Editor({ csrf }: { csrf: string }) {
  const [site, setSite] = useState<Load<Site>>({ state: 'loading' })
  const [current, setCurrent] = useState<string | null>(null)
  const { guard } = useContext(UnsavedContext)

  useEffect(() => {
    getSite()
      .then((data) => {
        setSite({ state: 'ok', data })
        setCurrent(data.pages[0]?.id ?? null)
      })
      .catch((e) => setSite({ state: 'error', message: messageOf(e) }))
  }, [])

  if (site.state === 'loading') return <p>Chargement…</p>
  if (site.state === 'error') return <p role="alert" className="error">{site.message}</p>

  return (
    <CsrfContext.Provider value={csrf}>
    <div className="editor">
      <nav aria-label="Pages du site">
        <ul>
          {site.data.pages.map((p) => (
            <li key={p.id}>
              <button type="button" aria-current={p.id === current ? 'page' : undefined} onClick={() => p.id !== current && guard(() => setCurrent(p.id))}>
                {p.label}
              </button>
            </li>
          ))}
        </ul>
      </nav>
      <section>{current ? <PageForm key={current} id={current} /> : <p>Aucune page à modifier.</p>}</section>
    </div>
    </CsrfContext.Provider>
  )
}

const TRANSMITTED = " L'erreur a été transmise à Maël par email, il s'en occupe au plus vite."

function PageForm({ id }: { id: string }) {
  const csrf = useContext(CsrfContext)
  const { setDirty, guard } = useContext(UnsavedContext)
  const [page, setPage] = useState<Load<PageData>>({ state: 'loading' })
  const [content, setContent] = useState<unknown>(null)
  const [reloads, setReloads] = useState(0)
  const [status, setStatus] = useState<{ kind: 'ok' | 'error'; text: string } | null>(null)
  const [saving, setSaving] = useState(false)
  const [edited, setEdited] = useState(false)

  // Remonte l'état « modifié » à l'application ; remis à zéro quand la page se ferme.
  useEffect(() => {
    setDirty(edited)
    return () => setDirty(false)
  }, [edited, setDirty])

  useEffect(() => {
    getPage(id)
      .then((data) => {
        setPage({ state: 'ok', data })
        setContent(data.content)
      })
      .catch((e) => setPage({ state: 'error', message: messageOf(e) }))
  }, [id, reloads])

  if (page.state === 'loading') return <p>Chargement…</p>
  if (page.state === 'error') return <p role="alert" className="error">{page.message}</p>

  async function save() {
    setSaving(true)
    setStatus(null)
    try {
      const res = await savePage(id, content, csrf)
      setStatus({ kind: 'ok', text: res.message })
      setEdited(false)
    } catch (e) {
      setStatus({ kind: 'error', text: messageOf(e) + TRANSMITTED })
    } finally {
      setSaving(false)
    }
  }

  // Annuler : abandonne les modifications non enregistrées, aucune écriture.
  function discard() {
    setEdited(false)
    setStatus(null)
    setPage({ state: 'loading' })
    setReloads((n) => n + 1)
  }

  const { label, url, schema } = page.data
  const values = (content ?? {}) as Record<string, unknown>
  const fields = kindOf(schema) === 'object' ? Object.entries(schema.properties ?? {}) : []
  return (
    <form onSubmit={(e) => { e.preventDefault(); void save() }}>
      <h2>{label}</h2>
      {url && <a className="button" href={url} target="_blank" rel="noreferrer">Voir la page</a>}
      {fields.map(([key, sub]) => (
        <FormField key={key} name={key} schema={sub} value={values[key]} onChange={(v) => { setEdited(true); setContent({ ...values, [key]: v }) }} />
      ))}
      <div className="actions">
        <button type="submit" disabled={saving}>{saving ? 'Enregistrement…' : 'Enregistrer'}</button>
        <button type="button" onClick={() => (edited ? guard(discard) : discard())} disabled={saving}>Annuler</button>
      </div>
      {status && <p role={status.kind === 'error' ? 'alert' : 'status'} className={status.kind === 'error' ? 'error' : 'hint'}>{status.text}</p>}
    </form>
  )
}

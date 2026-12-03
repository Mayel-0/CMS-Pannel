import { useEffect, useState } from 'react'
import { getPage, getSite, type PageData, type Site } from './api'
import { FormField } from './FormField'
import { kindOf } from './schema'

type Load<T> = { state: 'loading' } | { state: 'error'; message: string } | { state: 'ok'; data: T }

const messageOf = (e: unknown) => (e instanceof Error ? e.message : 'Une erreur est survenue.')

export function Editor() {
  const [site, setSite] = useState<Load<Site>>({ state: 'loading' })
  const [current, setCurrent] = useState<string | null>(null)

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
    <div className="editor">
      <nav aria-label="Pages du site">
        <ul>
          {site.data.pages.map((p) => (
            <li key={p.id}>
              <button type="button" aria-current={p.id === current ? 'page' : undefined} onClick={() => setCurrent(p.id)}>
                {p.label}
              </button>
            </li>
          ))}
        </ul>
      </nav>
      <section>{current ? <PageForm key={current} id={current} /> : <p>Aucune page à modifier.</p>}</section>
    </div>
  )
}

function PageForm({ id }: { id: string }) {
  const [page, setPage] = useState<Load<PageData>>({ state: 'loading' })
  const [content, setContent] = useState<unknown>(null)

  useEffect(() => {
    getPage(id)
      .then((data) => {
        setPage({ state: 'ok', data })
        setContent(data.content)
      })
      .catch((e) => setPage({ state: 'error', message: messageOf(e) }))
  }, [id])

  if (page.state === 'loading') return <p>Chargement…</p>
  if (page.state === 'error') return <p role="alert" className="error">{page.message}</p>

  const { label, url, schema } = page.data
  const values = (content ?? {}) as Record<string, unknown>
  const fields = kindOf(schema) === 'object' ? Object.entries(schema.properties ?? {}) : []
  return (
    <form onSubmit={(e) => e.preventDefault()}>
      <h2>{label}</h2>
      {url && <a className="button" href={url} target="_blank" rel="noreferrer">Voir la page</a>}
      {fields.map(([key, sub]) => (
        <FormField key={key} name={key} schema={sub} value={values[key]} onChange={(v) => setContent({ ...values, [key]: v })} />
      ))}
    </form>
  )
}

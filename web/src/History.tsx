import { useEffect, useState } from 'react'
import { getHistory, getSite, type HistoryEntry } from './api'

const DEFAULT_AUTHOR = 'Maël'
const LOAD_ERROR = 'Impossible d’afficher l’historique pour le moment. Réessayez dans un instant.'

const formatDate = (iso: string) =>
  new Intl.DateTimeFormat('fr-FR', { dateStyle: 'long', timeStyle: 'short', timeZone: 'Europe/Paris' }).format(new Date(iso))

type State = { name: 'loading' } | { name: 'error' } | { name: 'ready'; entries: HistoryEntry[]; labels: Record<string, string> }

export function History() {
  const [state, setState] = useState<State>({ name: 'loading' })

  useEffect(() => {
    Promise.all([
      getHistory(),
      getSite().then((s) => Object.fromEntries(s.pages.map((p) => [p.id, p.label]))).catch(() => ({})),
    ])
      .then(([h, labels]) => setState({ name: 'ready', entries: h.entries, labels }))
      .catch(() => setState({ name: 'error' }))
  }, [])

  if (state.name === 'loading') return <main className="versions"><p>Chargement…</p></main>
  if (state.name === 'error') return <main className="versions"><p role="alert" className="erreur-champ">{LOAD_ERROR}</p></main>
  if (state.entries.length === 0) return <main className="versions"><h1>Versions enregistrées</h1><p>Aucune modification enregistrée pour le moment.</p></main>

  return (
    <main className="versions">
      <h1>Versions enregistrées</h1>
      <table>
        <thead>
          <tr><th scope="col">Date</th><th scope="col">Page</th><th scope="col">Auteur</th></tr>
        </thead>
        <tbody>
          {state.entries.map((e) => (
            <tr key={`${e.date}-${e.page}`}>
              <td>{formatDate(e.date)}</td>
              <td>{state.labels[e.page] ?? e.page}</td>
              <td>{e.by || DEFAULT_AUTHOR}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </main>
  )
}

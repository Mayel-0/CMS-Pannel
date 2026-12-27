import { useCallback, useContext, useEffect, useState } from 'react'
import { getHistory, getSite, restaurer, type HistoryEntry } from './api'

import { CsrfContext } from './csrf'
import { Confirmer } from './Dialogue'
import { messageOf } from './usePage'

const SITE_ENTIER = 'site' // version qui touche tout le site (création, pages, retour en arrière)
const DEFAULT_AUTHOR = 'Maël'
const LOAD_ERROR = 'Impossible d’afficher l’historique pour le moment. Réessayez dans un instant.'

const formatDate = (iso: string) =>
  new Intl.DateTimeFormat('fr-FR', { dateStyle: 'long', timeStyle: 'short', timeZone: 'Europe/Paris' }).format(new Date(iso))

type State = { name: 'loading' } | { name: 'error' } | { name: 'ready'; entries: HistoryEntry[]; labels: Record<string, string> }

// onRestored : remet l'éditeur à jour. Le bouton n'apparaît que si le serveur donne un identifiant (qui gère le site).
export function History({ onRestored }: { onRestored?: () => void } = {}) {
  const csrf = useContext(CsrfContext)
  const [demande, setDemande] = useState<HistoryEntry | null>(null)
  const [occupe, setOccupe] = useState(false)
  const [message, setMessage] = useState<{ ok: boolean; texte: string } | null>(null)
  const [state, setState] = useState<State>({ name: 'loading' })

  const charger = useCallback(() => {
    Promise.all([
      getHistory(),
      getSite().then((s) => Object.fromEntries(s.pages.map((p) => [p.id, p.label]))).catch(() => ({})),
    ])
      .then(([h, labels]) => setState({ name: 'ready', entries: h.entries, labels }))
      .catch(() => setState({ name: 'error' }))
  }, [])
  useEffect(charger, [charger])

  async function revenir(e: HistoryEntry) {
    setOccupe(true)
    try {
      setMessage({ ok: true, texte: (await restaurer(e.id!, csrf)).message })
      onRestored?.()
      charger()
    } catch (err) {
      setMessage({ ok: false, texte: messageOf(err) })
    } finally {
      setOccupe(false)
      setDemande(null)
    }
  }

  if (state.name === 'loading') return <main className="versions"><p>Chargement…</p></main>
  if (state.name === 'error') return <main className="versions"><p role="alert" className="erreur-champ">{LOAD_ERROR}</p></main>
  if (state.entries.length === 0) return <main className="versions"><h1>Versions enregistrées</h1><p>Aucune modification enregistrée pour le moment.</p></main>

  const restaurable = state.entries.some((e) => e.id)
  return (
    <main className="versions">
      <h1>Versions enregistrées</h1>
      {message && <p role={message.ok ? 'status' : 'alert'} className={message.ok ? 'versions__ok' : 'erreur-champ'}>{message.texte}</p>}
      <table>
        <thead>
          <tr><th scope="col">Date</th><th scope="col">Page</th><th scope="col">Auteur</th>{restaurable && <th scope="col"><span className="sr-only">Action</span></th>}</tr>
        </thead>
        <tbody>
          {state.entries.map((e, i) => (
            <tr key={e.id ?? `${e.date}-${e.page}`}>
              <td>{formatDate(e.date)}</td>
              <td>{e.page === SITE_ENTIER ? e.note ?? 'Tout le site' : state.labels[e.page] ?? e.page}</td>
              <td>{e.by || DEFAULT_AUTHOR}</td>
              {restaurable && <td>{i === 0 ? 'Version actuelle' : e.id && <button type="button" className="lien" onClick={() => setDemande(e)}>Revenir à cette version<span className="sr-only"> du {formatDate(e.date)}</span></button>}</td>}
            </tr>
          ))}
        </tbody>
      </table>
      {demande && <Confirmer titre="Revenir à cette version ?" action="Revenir à cette version" occupe={occupe} onNon={() => setDemande(null)} onOui={() => void revenir(demande)}
        texte={`Tous les textes et les pages reviennent à leur état du ${formatDate(demande.date)}. La version actuelle reste dans la liste : vous pourrez y revenir.`} />}
    </main>
  )
}

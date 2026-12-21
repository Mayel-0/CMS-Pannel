import { useCallback, useContext, useEffect, useState } from 'react'
import { getPage, savePage, type PageData } from './api'
import { fillAuto } from './produits'
import { UnsavedContext } from './unsaved'
import { edit, redo as redoDraft, startDraft, undo as undoDraft } from './undo'

export type Load<T> = { state: 'loading' } | { state: 'error'; message: string } | { state: 'ok'; data: T }
export type SaveState = { kind: 'idle' } | { kind: 'saving' } | { kind: 'ok'; at: Date } | { kind: 'error'; text: string }

export const messageOf = (e: unknown) => (e instanceof Error ? e.message : 'Une erreur est survenue.')

// Nombre de champs (feuilles) qui diffèrent : c'est ce que voit le client, pas le nombre de frappes.
export function countChanges(a: unknown, b: unknown): number {
  if (a === b) return 0
  const isObj = (v: unknown) => typeof v === 'object' && v !== null
  if (!isObj(a) || !isObj(b) || Array.isArray(a) !== Array.isArray(b)) return 1
  const ra = a as Record<string, unknown>
  const rb = b as Record<string, unknown>
  const keys = new Set([...Object.keys(ra), ...Object.keys(rb)])
  return [...keys].reduce((n, k) => n + countChanges(ra[k], rb[k]), 0)
}

// État d'une page ouverte : chargement, brouillon, enregistrement, annulation.
export function usePage(id: string | null, csrf: string) {
  const { setChanges } = useContext(UnsavedContext)
  const [page, setPage] = useState<Load<PageData>>({ state: 'loading' })
  const [draft, setDraft] = useState(() => startDraft<unknown>(null))
  const content = draft.value
  const [reloads, setReloads] = useState(0)
  const [save, setSave] = useState<SaveState>({ kind: 'idle' })

  const original = page.state === 'ok' ? page.data.content : null
  const changes = page.state === 'ok' ? countChanges(original, content) : 0

  // Remonte l'état « modifié » à l'application ; remis à zéro quand la page se ferme.
  useEffect(() => {
    setChanges(changes)
    return () => setChanges(0)
  }, [changes, setChanges])

  useEffect(() => {
    if (!id) return
    let alive = true
    setPage({ state: 'loading' })
    setSave({ kind: 'idle' })
    getPage(id)
      .then((data) => {
        if (!alive) return
        setPage({ state: 'ok', data })
        setDraft(startDraft(data.content))
      })
      .catch((e) => alive && setPage({ state: 'error', message: messageOf(e) }))
    return () => { alive = false }
  }, [id, reloads])

  const update = useCallback((next: unknown) => {
    setDraft((d) => edit(d, next, Date.now()))
    setSave((s) => (s.kind === 'error' ? { kind: 'idle' } : s))
  }, [])
  const undo = useCallback(() => setDraft(undoDraft), [])
  const redo = useCallback(() => setDraft(redoDraft), [])
  const canUndo = page.state === 'ok' && draft.past.length > 0
  const canRedo = page.state === 'ok' && draft.future.length > 0

  async function submit() {
    if (!id || page.state !== 'ok' || save.kind === 'saving') return
    setSave({ kind: 'saving' })
    // Adresses et identifiants des éléments ajoutés : posés maintenant, puis fixes.
    const filled = fillAuto(page.data.schema, content)
    try {
      await savePage(id, filled, csrf)
      // Même contenu, adresses en plus : pas une étape d’annulation (sauf si le client a retapé entre-temps).
      setDraft((d) => (d.value === content ? { ...d, value: filled } : d))
      setPage({ state: 'ok', data: { ...page.data, content: filled } })
      setSave({ kind: 'ok', at: new Date() })
    } catch (e) {
      // Le serveur dit lui-même quand l'erreur a été transmise à Maël : ne rien ajouter (sinon la phrase apparaît deux fois).
      setSave({ kind: 'error', text: messageOf(e) })
    }
  }

  // Annuler : abandonne les modifications non enregistrées, aucune écriture.
  const discard = () => setReloads((n) => n + 1)

  return { page, content, changes, save, update, submit, discard, undo, redo, canUndo, canRedo }
}

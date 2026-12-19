// Brouillon d'une page avec annuler / rétablir. Fonctions pures : chaque appel renvoie un nouveau brouillon.
export const UNDO_GROUP_MS = 800 // frappes plus rapprochées = une seule étape à annuler
const UNDO_LIMIT = 100

export type Draft<T> = { value: T; past: readonly T[]; future: readonly T[]; last: number }

export const startDraft = <T>(value: T): Draft<T> => ({ value, past: [], future: [], last: 0 })

export function edit<T>(d: Draft<T>, next: T, now: number): Draft<T> {
  const grouped = d.past.length > 0 && now - d.last <= UNDO_GROUP_MS
  return { value: next, past: grouped ? d.past : [...d.past, d.value].slice(-UNDO_LIMIT), future: [], last: now }
}

export function undo<T>(d: Draft<T>): Draft<T> {
  if (d.past.length === 0) return d
  return { value: d.past[d.past.length - 1], past: d.past.slice(0, -1), future: [d.value, ...d.future], last: 0 }
}

export function redo<T>(d: Draft<T>): Draft<T> {
  if (d.future.length === 0) return d
  return { value: d.future[0], past: [...d.past, d.value], future: d.future.slice(1), last: 0 }
}

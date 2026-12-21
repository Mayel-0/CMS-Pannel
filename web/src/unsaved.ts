import { createContext } from 'react'

// setChanges(n) : nombre de modifications non enregistrées (0 = rien à perdre).
// guard(action) : exécute l'action tout de suite, ou demande confirmation si des modifications non enregistrées seraient perdues.
export type Unsaved = { setChanges: (changes: number) => void; guard: (action: () => void) => void }

export const UnsavedContext = createContext<Unsaved>({ setChanges: () => undefined, guard: (action) => action() })

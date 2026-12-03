import { createContext } from 'react'

// guard(action) : exécute l'action tout de suite, ou demande confirmation si des modifications non enregistrées seraient perdues.
export type Unsaved = { setDirty: (dirty: boolean) => void; guard: (action: () => void) => void }

export const UnsavedContext = createContext<Unsaved>({ setDirty: () => undefined, guard: (action) => action() })

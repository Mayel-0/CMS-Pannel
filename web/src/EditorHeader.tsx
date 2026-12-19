import { useEffect, useRef, useState, type ReactNode } from 'react'
import type { ManifestPage } from './api'
import type { SaveState } from './usePage'

export const GLOBAL_PAGE = 'global'

type Props = {
  pages: ManifestPage[]
  current: string | null
  email: string
  changes: number
  save: SaveState
  canEdit: boolean
  canUndo: boolean
  canRedo: boolean
  onPage: (id: string) => void
  onSave: () => void
  onCancel: () => void
  onUndo: () => void
  onRedo: () => void
  onHistory: () => void
  onLogout: () => void
  siteUrl?: string
  children?: ReactNode // réglages d'aperçu, placés avant les actions
}

// Flèche courbe dessinée pour le panel ; retournée horizontalement pour « Rétablir ».
function Arrow({ flip = false }: { flip?: boolean }) {
  return (
    <svg viewBox="0 0 20 20" width="18" height="18" aria-hidden="true" focusable="false" style={flip ? { transform: 'scaleX(-1)' } : undefined}>
      <path d="M7 4 3 8l4 4M3.5 8H12a5 5 0 0 1 0 10H9" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  )
}

const time = (d: Date) => `${d.getHours()} h ${String(d.getMinutes()).padStart(2, '0')}`

function stateOf(changes: number, save: SaveState): { mod: string; text: string } {
  if (save.kind === 'saving') return { mod: '', text: 'Enregistrement…' }
  if (save.kind === 'error') return { mod: 'erreur', text: 'Non enregistré' }
  if (changes > 0) {
    return { mod: 'attente', text: `${changes} modification${changes > 1 ? 's' : ''} non enregistrée${changes > 1 ? 's' : ''}` }
  }
  if (save.kind === 'ok') return { mod: 'ok', text: `Enregistré à ${time(save.at)}` }
  return { mod: '', text: 'Tout est enregistré' }
}

export function EditorHeader(p: Props) {
  const state = stateOf(p.changes, p.save)
  const idle = !p.canEdit || p.changes === 0 || p.save.kind === 'saving'
  const choices = p.pages.filter((pg) => pg.id !== GLOBAL_PAGE)
  const hasGlobal = p.pages.some((pg) => pg.id === GLOBAL_PAGE)
  // aria-disabled plutôt que disabled : le bouton reste focusable et lisible.
  const guarded = (fn: () => void) => () => { if (!idle) fn() }

  return (
    <header className="entete">
      <div className="entete__page">
        <label htmlFor="choix-page">Page</label>
        <select id="choix-page" value={p.current ?? ''} onChange={(e) => p.onPage(e.target.value)}>
          {p.current === GLOBAL_PAGE && <option value={GLOBAL_PAGE}>Informations générales</option>}
          {p.current === null && <option value="">— Choisir —</option>}
          {choices.map((pg) => <option key={pg.id} value={pg.id}>{pg.label}</option>)}
        </select>
      </div>
      <p className={`entete__etat${state.mod ? ` entete__etat--${state.mod}` : ''}`} role="status">
        <span>{state.text}</span>
      </p>
      {p.children}
      <div className="entete__actions">
        <div className="historique-edition" role="group" aria-label="Historique des modifications">
          <button type="button" className="bouton bouton--icone" aria-label="Annuler la dernière modification" title="Annuler la dernière modification"
            aria-disabled={!p.canUndo} onClick={() => { if (p.canUndo) p.onUndo() }}><Arrow /></button>
          <button type="button" className="bouton bouton--icone" aria-label="Rétablir la modification" title="Rétablir la modification"
            aria-disabled={!p.canRedo} onClick={() => { if (p.canRedo) p.onRedo() }}><Arrow flip /></button>
        </div>
        <button type="button" className="bouton bouton--annuler" aria-disabled={idle} onClick={guarded(p.onCancel)}>Tout annuler</button>
        <button type="button" className="bouton bouton--principal" aria-disabled={idle} aria-keyshortcuts="Control+S Meta+S" onClick={guarded(p.onSave)}>
          Enregistrer
        </button>
        <Menu email={p.email} siteUrl={p.siteUrl} hasGlobal={hasGlobal} canCancel={!idle}
          onGlobal={() => p.onPage(GLOBAL_PAGE)} onHistory={p.onHistory} onLogout={p.onLogout} onCancel={p.onCancel} />
      </div>
    </header>
  )
}

type MenuProps = {
  email: string
  siteUrl?: string
  hasGlobal: boolean
  canCancel: boolean
  onGlobal: () => void
  onHistory: () => void
  onLogout: () => void
  onCancel: () => void
}

// Bouton de divulgation (pas de role="menu") : Échap ferme et rend le focus au bouton.
function Menu({ email, siteUrl, hasGlobal, canCancel, onGlobal, onHistory, onLogout, onCancel }: MenuProps) {
  const [open, setOpen] = useState(false)
  const button = useRef<HTMLButtonElement>(null)
  const root = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return
      setOpen(false)
      button.current?.focus()
    }
    const onClick = (e: MouseEvent) => { if (!root.current?.contains(e.target as Node)) setOpen(false) }
    document.addEventListener('keydown', onKey)
    document.addEventListener('mousedown', onClick)
    return () => {
      document.removeEventListener('keydown', onKey)
      document.removeEventListener('mousedown', onClick)
    }
  }, [open])

  const pick = (fn: () => void) => () => { setOpen(false); fn() }

  return (
    <div className="menu" ref={root}>
      <button type="button" ref={button} className="bouton" aria-expanded={open} aria-controls="menu-liste" onClick={() => setOpen(!open)}>
        Menu
      </button>
      <ul id="menu-liste" className="menu__liste" hidden={!open}>
        <li className="menu__compte">Connecté : {email}</li>
        {canCancel && <li className="menu__annuler"><button type="button" onClick={pick(onCancel)}>Tout annuler</button></li>}
        {hasGlobal && <li><button type="button" onClick={pick(onGlobal)}>Informations générales du site</button></li>}
        <li><button type="button" onClick={pick(onHistory)}>Historique</button></li>
        {siteUrl && <li><a href={siteUrl} target="_blank" rel="noreferrer">Voir le site en ligne</a></li>}
        <li className="menu__sep" aria-hidden="true" />
        <li><button type="button" onClick={pick(onLogout)}>Se déconnecter</button></li>
      </ul>
    </div>
  )
}

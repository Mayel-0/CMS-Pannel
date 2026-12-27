import { useEffect, useId, useRef, type ReactNode } from 'react'
import { Icone } from './icones'

type Props = { titre: string; onFermer: () => void; large?: boolean; children: ReactNode }

const FOCUSABLES = 'button:not([disabled]), a[href], input:not([disabled]):not([tabindex="-1"]), select, textarea, summary'

// Fenêtre au-dessus de l'écran : le focus y entre, y reste, et revient au bouton d'origine. Échap ferme.
export function Dialogue({ titre, onFermer, large, children }: Props) {
  const id = useId()
  const boite = useRef<HTMLDivElement>(null)
  const fermer = useRef(onFermer)
  fermer.current = onFermer

  useEffect(() => {
    const avant = document.activeElement as HTMLElement | null
    boite.current?.focus()
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') { e.stopPropagation(); return fermer.current() }
      if (e.key !== 'Tab') return
      const l = [...(boite.current?.querySelectorAll<HTMLElement>(FOCUSABLES) ?? [])]
      if (l.length === 0) return
      const premier = l[0], dernier = l[l.length - 1], ici = document.activeElement
      if (e.shiftKey && (ici === premier || ici === boite.current)) { e.preventDefault(); dernier.focus() }
      else if (!e.shiftKey && ici === dernier) { e.preventDefault(); premier.focus() }
    }
    document.addEventListener('keydown', onKey)
    return () => { document.removeEventListener('keydown', onKey); avant?.focus?.() }
  }, [])

  return (
    <div className="voile">
      <div ref={boite} tabIndex={-1} role="dialog" aria-modal="true" aria-labelledby={id} className={`dialogue dialogue--defile${large ? ' dialogue--large' : ''}`}>
        <div className="dialogue__tete">
          <h2 id={id}>{titre}</h2>
          <button type="button" className="icone-bouton" aria-label="Fermer" onClick={onFermer}><Icone nom="fermer" /></button>
        </div>
        {children}
      </div>
    </div>
  )
}

type ConfirmProps = { titre: string; texte: ReactNode; action: string; occupe?: boolean; onOui: () => void; onNon: () => void }

// Demande avant une action qui retire quelque chose. Le choix sans risque a le focus.
export function Confirmer({ titre, texte, action, occupe, onOui, onNon }: ConfirmProps) {
  const id = useId()
  const non = useRef<HTMLButtonElement>(null)
  useEffect(() => non.current?.focus(), [])
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') { e.stopPropagation(); onNon() } }
    document.addEventListener('keydown', onKey, true)
    return () => document.removeEventListener('keydown', onKey, true)
  }, [onNon])
  return (
    <div className="voile">
      <div role="alertdialog" aria-modal="true" aria-labelledby={id} aria-describedby={`${id}-t`} className="dialogue">
        <h2 id={id}>{titre}</h2>
        <p id={`${id}-t`}>{texte}</p>
        <div className="dialogue__actions">
          <button type="button" className="bouton-clair bouton-danger" disabled={occupe} onClick={onOui}>{action}</button>
          <button type="button" className="bouton-plein" ref={non} onClick={onNon}>Annuler</button>
        </div>
      </div>
    </div>
  )
}

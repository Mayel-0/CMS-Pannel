import { useEffect, useRef } from 'react'

type Props = { changes: number; onContinue: () => void; onCancel: () => void }

// « Vos 2 modifications ne sont pas en ligne… », accordé au singulier pour une seule.
export function warningText(changes: number): string {
  return changes > 1
    ? `Vos ${changes} modifications ne sont pas en ligne. Si vous partez maintenant, elles seront perdues.`
    : 'Votre modification n’est pas en ligne. Si vous partez maintenant, elle sera perdue.'
}

// Avertissement affiché chaque fois que des données non enregistrées risquent d'être perdues.
export function LeaveWarning({ changes, onContinue, onCancel }: Props) {
  const cancelRef = useRef<HTMLButtonElement>(null)
  // Le focus part sur « Rester sur la page », le choix sans risque ; Échap = rester.
  useEffect(() => cancelRef.current?.focus(), [])
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') onCancel() }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [onCancel])

  return (
    <div className="voile">
      <div role="alertdialog" aria-modal="true" aria-labelledby="warn-title" aria-describedby="warn-text" className="dialogue">
        <h2 id="warn-title">Partir sans enregistrer ?</h2>
        <p id="warn-text">{warningText(changes)}</p>
        <div className="dialogue__actions">
          <button type="button" className="bouton-clair bouton-danger" onClick={onContinue}>Partir sans enregistrer</button>
          <button type="button" className="bouton-plein" ref={cancelRef} onClick={onCancel}>Rester sur la page</button>
        </div>
      </div>
    </div>
  )
}

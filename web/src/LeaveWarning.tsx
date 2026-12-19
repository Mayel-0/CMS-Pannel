import { useEffect, useRef } from 'react'

type Props = { onContinue: () => void; onCancel: () => void }

// Avertissement rouge affiché chaque fois que des données non enregistrées risquent d'être perdues.
export function LeaveWarning({ onContinue, onCancel }: Props) {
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
        <h2 id="warn-title">Attention : vos modifications seront perdues</h2>
        <p id="warn-text">
          Vous avez modifié cette page sans l’enregistrer. Si vous quittez, ces modifications seront définitivement perdues.
          Restez sur la page pour cliquer sur « Enregistrer ».
        </p>
        <div className="dialogue__actions">
          <button type="button" className="bouton" ref={cancelRef} onClick={onCancel}>Rester sur la page</button>
          <button type="button" className="bouton bouton--danger" onClick={onContinue}>Quitter sans enregistrer</button>
        </div>
      </div>
    </div>
  )
}

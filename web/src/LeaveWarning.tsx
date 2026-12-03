import { useEffect, useRef } from 'react'

type Props = { onContinue: () => void; onCancel: () => void }

// Avertissement rouge affiché chaque fois que des données non enregistrées risquent d'être perdues.
export function LeaveWarning({ onContinue, onCancel }: Props) {
  const cancelRef = useRef<HTMLButtonElement>(null)
  // Le focus part sur « Annuler », le choix sans risque.
  useEffect(() => cancelRef.current?.focus(), [])

  return (
    <div className="warning-backdrop">
      <div role="alertdialog" aria-modal="true" aria-labelledby="warn-title" aria-describedby="warn-text" className="warning">
        <h2 id="warn-title">Attention : vos modifications seront perdues</h2>
        <p id="warn-text">
          Vous avez modifié cette page sans l’enregistrer. Si vous continuez, ces modifications seront définitivement perdues.
          Si vous annulez, vous restez sur la page et pouvez cliquer sur « Enregistrer ».
        </p>
        <div className="actions">
          <button type="button" ref={cancelRef} onClick={onCancel}>Annuler, rester sur la page</button>
          <button type="button" className="danger" onClick={onContinue}>Continuer et perdre mes modifications</button>
        </div>
      </div>
    </div>
  )
}

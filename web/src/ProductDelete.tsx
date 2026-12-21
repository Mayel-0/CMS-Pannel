import { useEffect, useRef } from 'react'
import type { Use } from './produits'

type Props = { name: string; uses: Use[] | null; onConfirm: () => void; onCancel: () => void }

// Avant de supprimer un produit encore choisi ailleurs : dire où, en clair, et proposer de le garder.
export function deleteText(name: string, uses: Use[] | null): string {
  if (uses === null) return `Les autres pages n’ont pas pu être vérifiées : « ${name} » y est peut-être encore choisi. Si c’est le cas, ces endroits resteront vides.`
  const n = uses.length
  return `« ${name} » est encore choisi à ${n} endroit${n > 1 ? 's' : ''}. Si vous le supprimez, ${n > 1 ? 'ces endroits resteront vides' : 'cet endroit restera vide'} jusqu’à ce que vous y choisissiez un autre produit.`
}

export function ProductDelete({ name, uses, onConfirm, onCancel }: Props) {
  const keep = useRef<HTMLButtonElement>(null)
  // Le focus part sur « Garder le produit », le choix sans risque ; Échap = garder.
  useEffect(() => keep.current?.focus(), [])
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') onCancel() }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [onCancel])

  return (
    <div className="voile">
      <div role="alertdialog" aria-modal="true" aria-labelledby="suppr-titre" aria-describedby="suppr-texte" className="dialogue">
        <h2 id="suppr-titre">Supprimer « {name} » ?</h2>
        <p id="suppr-texte">{deleteText(name, uses)}</p>
        {uses && uses.length > 0 && <ul className="dialogue__liste">{uses.map((u) => <li key={u.text}>{u.text}</li>)}</ul>}
        <div className="dialogue__actions">
          <button type="button" className="bouton-clair bouton-danger" onClick={onConfirm}>Supprimer quand même</button>
          <button type="button" className="bouton-plein" ref={keep} onClick={onCancel}>Garder le produit</button>
        </div>
      </div>
    </div>
  )
}

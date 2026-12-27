import { useEffect, useId, useState } from 'react'
import { getDepots } from './api'
import { slugify } from './produits'
import { messageOf } from './usePage'

export type Depot = { nouveau: boolean; nom: string }

// Dépôt du site : un nouveau, privé, ou un de ceux où le jeton peut écrire.
export function ChoixDepot({ nomSite, value, onChange, existantSeulement }: { nomSite: string; value: Depot; onChange: (d: Depot) => void; existantSeulement?: boolean }) {
  const id = useId()
  const [depots, setDepots] = useState<{ nom: string; prive: boolean }[] | null>(null)
  const [erreur, setErreur] = useState('')
  useEffect(() => {
    let alive = true
    getDepots().then((r) => alive && setDepots(r.depots)).catch((e) => alive && setErreur(messageOf(e)))
    return () => { alive = false }
  }, [])
  const nouveau = value.nouveau && !existantSeulement
  const propose = slugify(nomSite) || 'mon-site'
  return (
    <div className="depot">
      {!existantSeulement && (
        <div className="onglets" role="group" aria-label="Dépôt GitHub">
          <button type="button" aria-pressed={nouveau} onClick={() => onChange({ nouveau: true, nom: '' })}>Nouveau dépôt privé</button>
          <button type="button" aria-pressed={!nouveau} onClick={() => onChange({ nouveau: false, nom: '' })}>Dépôt existant</button>
        </div>
      )}
      {nouveau ? (
        <div className="champ">
          <label htmlFor={id}>Nom du dépôt</label>
          <input id={id} value={value.nom} placeholder={propose} maxLength={100} onChange={(e) => onChange({ nouveau: true, nom: e.target.value.replace(/[^A-Za-z0-9._-]/g, '-') })} />
          <p className="champ__aide">Vide : « {propose} ».</p>
        </div>
      ) : (
        <div className="champ">
          <label htmlFor={id}>Dépôt</label>
          <select id={id} value={value.nom} disabled={!depots} onChange={(e) => onChange({ nouveau: false, nom: e.target.value })}>
            <option value="">{depots ? 'Choisir un dépôt' : 'Chargement…'}</option>
            {depots?.map((d) => <option key={d.nom} value={d.nom}>{d.nom}{d.prive ? '' : ' (public)'}</option>)}
          </select>
          {depots?.length === 0 && <p className="champ__aide">Ce jeton n’ouvre aucun dépôt en écriture.</p>}
        </div>
      )}
      {erreur && !nouveau && <p role="alert" className="erreur-champ">{erreur}</p>}
    </div>
  )
}

/** Dépôt à envoyer au serveur ; null tant que rien n'est choisi. */
export function depotChoisi(d: Depot, nomSite: string): { depot?: string; nouveau?: string } | null {
  if (d.nouveau) return { nouveau: d.nom || slugify(nomSite) || 'mon-site' }
  return d.nom ? { depot: d.nom } : null
}

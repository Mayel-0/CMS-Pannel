import { useState } from 'react'
import { creerPage, reglerPage, supprimerPage, type ManifestPage, type Modele } from './api'
import { Confirmer, Dialogue } from './Dialogue'
import { Icone } from './icones'
import { messageOf } from './usePage'

type Props = { pages: ManifestPage[]; modeles: Modele[]; csrf: string; onFermer: () => void; onChange: (ouvrir?: string) => Promise<void> }

const ACCUEIL = 'accueil'

// Pages d'un site en blocs : ajouter, renommer, ranger, cacher du menu, supprimer. Chaque action est enregistrée tout de suite.
export function GestionPages({ pages, modeles, csrf, onFermer, onChange }: Props) {
  const liste = pages.filter((p) => p.blocs)
  const [nom, setNom] = useState('')
  const [modele, setModele] = useState('vide')
  const [edite, setEdite] = useState<{ id: string; nom: string } | null>(null)
  const [aSupprimer, setASupprimer] = useState<ManifestPage | null>(null)
  const [erreur, setErreur] = useState('')
  const [occupe, setOccupe] = useState(false)

  async function agir(f: () => Promise<unknown>, ouvrir?: () => string) {
    setOccupe(true)
    setErreur('')
    try {
      await f()
      await onChange(ouvrir?.())
      return true
    } catch (e) {
      setErreur(messageOf(e))
      return false
    } finally {
      setOccupe(false)
    }
  }

  async function ajouter() {
    let id = ''
    const titre = nom.trim() || modeles.find((m) => m.id === modele)?.nom || ''
    if (!titre) return setErreur('Donnez un nom à la page.')
    if (await agir(async () => { id = (await creerPage({ nom: titre, modele }, csrf)).id }, () => id)) onFermer()
  }

  if (aSupprimer) {
    return (
      <Confirmer titre={`Supprimer « ${aSupprimer.label} » ?`} action="Supprimer la page" occupe={occupe}
        texte="Ses textes quittent le site. Vous pourrez les retrouver dans « Versions enregistrées »."
        onNon={() => setASupprimer(null)} onOui={() => void agir(() => supprimerPage(aSupprimer.id, csrf)).then(() => setASupprimer(null))} />
    )
  }

  return (
    <Dialogue titre="Pages du site" onFermer={onFermer} large>
      <ul className="pages">
        {liste.map((p, i) => (
          <li key={p.id}>
            {edite?.id === p.id ? (
              <form className="ligne-champ" onSubmit={(e) => { e.preventDefault(); void agir(() => reglerPage(p.id, { nom: edite.nom }, csrf)).then((ok) => ok && setEdite(null)) }}>
                <input aria-label="Nom de la page" autoFocus maxLength={60} value={edite.nom} onChange={(e) => setEdite({ ...edite, nom: e.target.value })} />
                <button type="submit" className="bouton-plein" disabled={occupe}>Renommer</button>
                <button type="button" className="bouton-clair" onClick={() => setEdite(null)}>Annuler</button>
              </form>
            ) : (
              <>
                <span className="pages__nom">{p.label}{p.masque && <small>Hors du menu, lien en pied de page</small>}</span>
                <span className="pages__actions">
                  <button type="button" className="bouton-clair" disabled={occupe} onClick={() => setEdite({ id: p.id, nom: p.label })}>Renommer<span className="sr-only"> « {p.label} »</span></button>
                  {p.id !== ACCUEIL && (
                    <>
                      <button type="button" className="bouton-clair" disabled={occupe} onClick={() => void agir(() => reglerPage(p.id, { masque: !p.masque }, csrf))}>{p.masque ? 'Mettre au menu' : 'Sortir du menu'}<span className="sr-only"> « {p.label} »</span></button>
                      <button type="button" className="icone-bouton" disabled={occupe || i <= 1} aria-label={`Monter « ${p.label} »`} onClick={() => void agir(() => reglerPage(p.id, { place: i - 2 }, csrf))}><Icone nom="haut" /></button>
                      <button type="button" className="icone-bouton" disabled={occupe || i === liste.length - 1} aria-label={`Descendre « ${p.label} »`} onClick={() => void agir(() => reglerPage(p.id, { place: i }, csrf))}><Icone nom="bas" /></button>
                      <button type="button" className="icone-bouton" disabled={occupe} aria-label={`Supprimer « ${p.label} »`} onClick={() => setASupprimer(p)}><Icone nom="poubelle" /></button>
                    </>
                  )}
                </span>
              </>
            )}
          </li>
        ))}
      </ul>
      {erreur && <p role="alert" className="erreur-champ"><Icone nom="alerte" />{erreur}</p>}
      <form className="pages__ajout" onSubmit={(e) => { e.preventDefault(); void ajouter() }}>
        <h3>Ajouter une page</h3>
        <div className="champ">
          <label htmlFor="page-modele">Partir de</label>
          <select id="page-modele" value={modele} onChange={(e) => setModele(e.target.value)}>
            <option value="vide">Une page vide</option>
            {modeles.map((m) => <option key={m.id} value={m.id}>{m.nom}</option>)}
          </select>
        </div>
        <div className="champ">
          <label htmlFor="page-nom">Nom</label>
          <input id="page-nom" maxLength={60} value={nom} placeholder={modeles.find((m) => m.id === modele)?.nom} onChange={(e) => setNom(e.target.value)} />
        </div>
        <button type="submit" className="bouton-plein" disabled={occupe}><Icone nom="plus" />Ajouter la page</button>
      </form>
    </Dialogue>
  )
}

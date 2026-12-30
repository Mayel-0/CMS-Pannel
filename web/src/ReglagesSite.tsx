import { useState } from 'react'
import { delierGitHub, getMoi, lierGitHub, recupererGitHub, reglerSite, supprimerSite, urlExport, type Moi, type SiteVu } from './api'
import { ChoixDepot, depotChoisi, type Depot } from './ChoixDepot'
import { ConnexionGitHub } from './ConnexionGitHub'
import { Confirmer, Dialogue } from './Dialogue'
import { Icone } from './icones'
import { messageOf } from './usePage'

type Props = { site: SiteVu; moi: Moi; csrf: string; onFermer: () => void; onChange: () => Promise<void>; onGitHub: (login: string) => void }

// Réglages d'un site créé dans le panel : nom, mise en ligne, téléchargement, GitHub, suppression.
export function ReglagesSite({ site, moi, csrf, onFermer, onChange, onGitHub }: Props) {
  const [nom, setNom] = useState(site.nom)
  const [depot, setDepot] = useState<Depot>({ nouveau: true, nom: '' })
  const [message, setMessage] = useState('')
  const [erreur, setErreur] = useState('')
  const [occupe, setOccupe] = useState(false)
  const [demande, setDemande] = useState<'supprimer' | 'recuperer' | 'remplacer' | null>(null)
  const admin = moi.role === 'admin'
  const choisi = depotChoisi(depot, site.nom)

  async function agir(f: () => Promise<{ message: string }>) {
    setOccupe(true)
    setErreur('')
    setMessage('')
    try {
      setMessage((await f()).message)
      await onChange()
      return true
    } catch (e) {
      setErreur(messageOf(e))
      return false
    } finally {
      setOccupe(false)
      setDemande(null)
    }
  }

  if (demande === 'supprimer') {
    return <Confirmer titre={`Supprimer « ${site.nom} » ?`} action="Supprimer le site" occupe={occupe}
      texte={<>Le site et ses versions sont retirés du panel.{site.depot ? ' Le dépôt GitHub, lui, n’est pas touché.' : ' Téléchargez-le avant si vous voulez en garder une copie.'}</>}
      onNon={() => setDemande(null)} onOui={() => void agir(() => supprimerSite(site.id, csrf)).then((ok) => ok && onFermer())} />
  }
  if (demande === 'recuperer' || demande === 'remplacer') {
    const f = demande === 'recuperer' ? () => recupererGitHub(site.id, csrf) : () => lierGitHub(site.id, { ...choisi, sens: 'recuperer' }, csrf)
    return <Confirmer titre="Reprendre le site du dépôt ?" action="Remplacer par la version GitHub" occupe={occupe}
      texte="Les textes d’ici sont remplacés par ceux du dépôt. La version actuelle reste dans « Versions enregistrées »."
      onNon={() => setDemande(null)} onOui={() => void agir(f)} />
  }

  return (
    <Dialogue titre={`Réglages de « ${site.nom} »`} onFermer={onFermer} large>
      <div className="reglages-site">
        <form className="champ" onSubmit={(e) => { e.preventDefault(); void agir(() => reglerSite(site.id, { nom }, csrf)) }}>
          <label htmlFor="site-nom">Nom dans le panel</label>
          <div className="ligne-champ">
            <input id="site-nom" value={nom} maxLength={80} onChange={(e) => setNom(e.target.value)} />
            <button type="submit" className="bouton-plein" disabled={occupe || nom.trim() === '' || nom === site.nom}>Renommer</button>
          </div>
          {site.constructeur && <p className="champ__aide">Le nom montré aux visiteurs se change dans « Infos du site ».</p>}
        </form>

        {site.constructeur && (
          <section>
            <h3>Mise en ligne</h3>
            {admin ? (
              <label className="check">
                <input type="checkbox" checked={site.public} disabled={occupe} onChange={(e) => void agir(() => reglerSite(site.id, { public: e.target.checked }, csrf))} />
                Visible par tout le monde
              </label>
            ) : !site.public && <p className="champ__aide">Votre site est visible seulement par vous. Pour le publier, téléchargez-le et déposez-le chez l’hébergeur de votre choix : les pages sont prêtes.</p>}
            {site.public && site.adresse && <p><a className="lien" href={site.adresse} target="_blank" rel="noreferrer">Voir le site<Icone nom="dehors" /></a></p>}
          </section>
        )}

        <section>
          <h3>Copie du site</h3>
          <p className="champ__aide">{site.constructeur ? 'Les pages HTML, les photos et les textes, dans une archive .zip.' : 'Les textes et les photos, dans une archive .zip.'}</p>
          <a className="bouton-clair" href={urlExport(site.id)} download onClick={(e) => { e.preventDefault(); void getMoi().then(() => window.location.assign(urlExport(site.id))).catch(() => undefined) }}><Icone nom="telecharger" />Télécharger le site</a>
        </section>

        <section>
          <h3>GitHub</h3>
          {site.mode === 'github' ? (
            <>
              <p>Relié à <a className="lien" href={`https://github.com/${site.depot}`} target="_blank" rel="noreferrer">{site.depot}<Icone nom="dehors" /></a>, branche {site.branche}.</p>
              <div className="groupe__actions">
                <button type="button" className="bouton-clair" disabled={occupe} onClick={() => setDemande('recuperer')}>Récupérer depuis GitHub</button>
                <button type="button" className="bouton-clair" disabled={occupe} onClick={() => void agir(() => delierGitHub(site.id, csrf))}>Ne plus relier</button>
              </div>
            </>
          ) : (
            <>
              <p className="champ__aide">Le site s’enregistre en fichiers{moi.local ? ' sur cet ordinateur' : ' sur le serveur'}. Reliez un dépôt pour que chaque enregistrement y soit aussi un commit.</p>
              <ConnexionGitHub login={moi.github?.login ?? ''} appareil={moi.github?.appareil ?? false} csrf={csrf} onChange={onGitHub} />
              {moi.github?.login && (
                <>
                  <ChoixDepot nomSite={site.nom} value={depot} onChange={setDepot} />
                  <div className="groupe__actions">
                    <button type="button" className="bouton-plein" disabled={occupe || !choisi} onClick={() => void agir(() => lierGitHub(site.id, { ...choisi, sens: 'envoyer' }, csrf))}>Envoyer ce site dans le dépôt</button>
                    {!depot.nouveau && <button type="button" className="bouton-clair" disabled={occupe || !choisi} onClick={() => setDemande('remplacer')}>Reprendre le site du dépôt</button>}
                  </div>
                </>
              )}
            </>
          )}
        </section>

        <p role="status" className="reglages-site__message">{occupe ? 'Un instant…' : message}</p>
        {erreur && <p role="alert" className="erreur-champ"><Icone nom="alerte" />{erreur}</p>}
        <button type="button" className="bouton-clair bouton-danger" onClick={() => setDemande('supprimer')}><Icone nom="poubelle" />Supprimer le site</button>
      </div>
    </Dialogue>
  )
}

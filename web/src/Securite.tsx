import { useCallback, useEffect, useState } from 'react'
import { ajouterAppareil, defiAppareil, fermerSessions, getAppareils, type AppareilVu, type Moi } from './api'
import { useConfirmation } from './Confirmation'
import { Icone } from './icones'
import { messageOf } from './usePage'
import { creer, possible } from './webauthn'

const jour = (iso: string) => new Intl.DateTimeFormat('fr-FR', { dateStyle: 'medium', timeStyle: 'short', timeZone: 'Europe/Paris' }).format(new Date(iso))
const nomProbable = () => (/Mac/.test(navigator.userAgent) ? 'MacBook' : /iPhone/.test(navigator.userAgent) ? 'iPhone' : /Windows/.test(navigator.userAgent) ? 'PC' : 'Ordinateur')

type Props = { moi: Moi; csrf: string; onRetour: () => void; onLogout: () => void }

// Appareils de l'administrateur. Le panel ne fait que proposer : seul le terminal du serveur accepte ou retire un appareil.
export function Securite({ moi, csrf, onRetour, onLogout }: Props) {
  const [liste, setListe] = useState<AppareilVu[] | null>(null)
  const [nom, setNom] = useState(nomProbable)
  const [erreur, setErreur] = useState('')
  const [occupe, setOccupe] = useState(false)
  const { sur, fenetre } = useConfirmation(csrf, moi.local)
  const charger = useCallback(() => getAppareils().then((r) => setListe(r.appareils)).catch((e) => setErreur(messageOf(e))), [])
  useEffect(() => { void charger() }, [charger])

  async function agir(f: () => Promise<unknown>) {
    setErreur('')
    setOccupe(true)
    try { await f() } catch (e) { setErreur(messageOf(e)) } finally { setOccupe(false) }
  }
  const ajouter = () => agir(async () => {
    const d = await defiAppareil('ajouter', csrf)
    const preuve = await creer(d, moi.email)
    await sur(() => ajouterAppareil(nom, d.defi, preuve, csrf))
    await charger()
  })

  const attente = liste?.filter((a) => !a.approuve) ?? []
  const admis = liste?.filter((a) => a.approuve) ?? []
  return (
    <main className="studio">
      <button type="button" className="retour" onClick={onRetour}><Icone nom="retour" />Vos sites</button>
      <h1>Sécurité</h1>
      <p className={`verdict${admis.length ? ' verdict--ok' : ''}`}><Icone nom={admis.length ? 'coche' : 'alerte'} />
        {admis.length ? 'Votre compte ne s’ouvre qu’avec vos appareils.' : 'Votre compte s’ouvre depuis n’importe quel ordinateur, avec votre clé et un code.'}</p>

      {admis.length > 0 && (
        <section>
          <h2 className="studio__h2">Vos appareils</h2>
          <ul className="appareils">
            {admis.map((a) => (
              <li key={a.empreinte}><Icone nom="ordi" /><div><strong>{a.nom}</strong><small>{a.vu ? `Utilisé le ${jour(a.vu)}` : 'Pas encore utilisé'}</small>
                <small>{a.synchro ? 'Sa clé suit votre compte Apple ou Google : vos autres appareils reliés à ce compte marchent aussi.' : 'Sa clé ne sort pas de cet ordinateur.'}</small></div><code>{a.empreinte}</code></li>
            ))}
          </ul>
          <p className="champ__aide">Pour retirer un appareil : <code>sudo cms-appareil retirer</code> suivi de son code, dans le terminal du serveur.</p>
        </section>
      )}

      {attente.map((a) => <Approuver key={a.empreinte} a={a} premier={admis.length === 0} onVerifier={onLogout} />)}

      {attente.length === 0 && (
        <section className="carte-studio">
          <h2>{admis.length ? 'Ajouter un autre appareil' : 'Enregistrer cet ordinateur'}</h2>
          <p>Touch ID crée une clé dans la puce de l’ordinateur. Personne ne peut la lire ni la copier, contrairement à une adresse MAC, qui se change en une commande.</p>
          {!possible() ? <p className="erreur-champ"><Icone nom="alerte" />Ce navigateur ne sait pas faire. Ouvrez le panel dans Safari ou Chrome à jour.</p> : (
            <div className="comptes__regler">
              <div className="champ"><label htmlFor="appareil-nom">Son nom</label><input id="appareil-nom" value={nom} maxLength={40} onChange={(e) => setNom(e.target.value)} /></div>
              <button type="button" className="bouton-plein" disabled={occupe || !nom.trim()} onClick={() => void ajouter()}><Icone nom="doigt" />{occupe ? 'J’attends…' : 'Enregistrer avec Touch ID'}</button>
            </div>
          )}
        </section>
      )}
      {erreur && <p role="alert" className="erreur-champ"><Icone nom="alerte" />{erreur}</p>}

      <h2 className="studio__h2">Sessions ouvertes</h2>
      <p className="champ__aide">Un doute, un ordinateur prêté ? Tout se ferme, ici compris, et vous vous reconnectez.</p>
      <button type="button" className="bouton-clair" disabled={occupe} onClick={() => void agir(async () => { if (await sur(() => fermerSessions(csrf))) onLogout() })}><Icone nom="sortir" />Me déconnecter partout</button>
      {fenetre}
    </main>
  )
}

function Approuver({ a, premier, onVerifier }: { a: AppareilVu; premier: boolean; onVerifier: () => void }) {
  const [copie, setCopie] = useState(false)
  const commande = `sudo cms-appareil approuver ${a.empreinte}`
  return (
    <section className="carte-studio code-activation">
      <h2>Dernière étape pour « {a.nom} »</h2>
      <p>Collez cette ligne dans le terminal du serveur. C’est ce qui empêche quelqu’un d’autre d’ajouter son ordinateur.</p>
      <p className="commande"><code>{commande}</code>
        <button type="button" className="bouton-clair" onClick={() => void navigator.clipboard?.writeText(commande).then(() => setCopie(true))}><Icone nom={copie ? 'coche' : 'copier'} />{copie ? 'Copié' : 'Copier'}</button></p>
      <p>Ensuite, reconnectez-vous{premier ? ' : le verrou sera en place' : ' depuis cet appareil'}.</p>
      <button type="button" className="bouton-plein" onClick={onVerifier}>C’est fait, me reconnecter</button>
      <p className="champ__aide">Sans approbation, la demande disparaît au bout de 24 heures.</p>
    </section>
  )
}

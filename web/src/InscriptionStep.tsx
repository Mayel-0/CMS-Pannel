import { useId, useState, type FormEvent } from 'react'
import { demanderCompte } from './api'
import { Icone } from './icones'
import { messageOf } from './usePage'

type Props = { local: boolean; onCode: (email: string) => void; onBack: () => void }

// Création d'un compte pour essayer : l'adresse reçoit un code d'activation, puis la clé est créée dans le navigateur.
export function InscriptionStep({ local, onCode, onBack }: Props) {
  const id = useId()
  const [email, setEmail] = useState('')
  const [message, setMessage] = useState('')
  const [erreur, setErreur] = useState('')
  const [busy, setBusy] = useState(false)

  async function submit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setErreur('')
    try { setMessage((await demanderCompte(email)).message) } catch (err) { setErreur(messageOf(err)) } finally { setBusy(false) }
  }

  if (message) {
    return (
      <section>
        <h1>{local ? 'Regardez votre terminal' : 'Regardez vos emails'}</h1>
        <p className="etapes" role="status">{local ? 'Le code d’activation s’affiche dans la fenêtre où le panel tourne.' : message}</p>
        <button type="button" className="enregistrer bouton-large" onClick={() => onCode(email)}>J’ai mon code</button>
        <button type="button" className="retour" onClick={() => setMessage('')}><Icone nom="retour" />Changer d’adresse</button>
      </section>
    )
  }
  return (
    <form onSubmit={submit} noValidate>
      <h1>Créer un compte</h1>
      <p className="etapes">Pour créer votre propre site et essayer le panel. Pas de mot de passe : vous vous connectez avec un fichier de clé et un code.</p>
      <div className="champ">
        <label htmlFor={id}>Adresse email</label>
        <input id={id} type="email" autoComplete="username" required value={email} onChange={(e) => setEmail(e.target.value)} aria-describedby={`${id}-aide`} />
        <p id={`${id}-aide`} className="champ__aide">{local ? 'Sert seulement à vous reconnaître : aucun email n’est envoyé.' : 'Sert seulement à recevoir vos codes. L’administrateur du panel peut voir les sites créés ici. Vous pouvez effacer votre compte et vos sites à tout moment.'}</p>
      </div>
      {erreur && <p role="alert" className="erreur-champ"><Icone nom="alerte" />{erreur}</p>}
      <button type="submit" className="enregistrer bouton-large" disabled={busy || !email}>{busy ? 'Envoi…' : 'Recevoir mon code'}</button>
      <button type="button" className="retour" onClick={onBack}><Icone nom="retour" />Retour à la connexion</button>
    </form>
  )
}

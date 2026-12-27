import { useId, useState, type FormEvent } from 'react'
import { ApiError, enrol } from './api'
import { generateKeyPair } from './crypto'
import { Icone } from './icones'

type Props = { email?: string; token?: string; libre?: boolean; onDone: () => void; onBack: () => void }

export function EnrolStep({ email: emailRecu = '', token: codeRecu = '', libre = false, onDone, onBack }: Props) {
  const emailId = useId()
  const tokenId = useId()
  const [email, setEmail] = useState(emailRecu)
  const [token, setToken] = useState(codeRecu)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [keyUrl, setKeyUrl] = useState('')

  async function submit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      const pair = await generateKeyPair()
      await enrol(email, token.trim(), pair.publicKey)
      setKeyUrl(URL.createObjectURL(new Blob([pair.privateKey], { type: 'application/x-pem-file' })))
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Votre navigateur ne permet pas de créer la clé. Mettez-le à jour.')
    } finally {
      setBusy(false)
    }
  }

  if (keyUrl) {
    return (
      <section>
        <h1>Votre clé est prête</h1>
        <p className="etapes">Téléchargez votre fichier de clé et gardez-le précieusement : il vous sera demandé à chaque connexion.</p>
        <a className="enregistrer bouton-large" href={keyUrl} download="ma-cle.pem">Télécharger ma clé</a>
        <button type="button" className="retour" onClick={onDone}>J’ai enregistré mon fichier, me connecter</button>
      </section>
    )
  }

  return (
    <form onSubmit={submit} noValidate>
      <h1>Première connexion</h1>
      <p className="etapes">{libre ? 'Saisissez votre adresse email et le code d’activation reçu.' : 'Saisissez l’adresse email et le code d’activation que Maël vous a transmis.'} Votre clé sera créée pour vous.</p>
      <div className="champ">
        <label htmlFor={emailId}>Adresse email</label>
        <input id={emailId} type="email" autoComplete="username" required value={email} onChange={(e) => setEmail(e.target.value)} />
      </div>
      <div className="champ">
        <label htmlFor={tokenId}>Code d’activation</label>
        <input id={tokenId} autoComplete="off" required value={token} onChange={(e) => setToken(e.target.value)} />
      </div>
      {error && <p role="alert" className="erreur-champ"><Icone nom="alerte" />{error}</p>}
      <button type="submit" className="enregistrer bouton-large" disabled={busy || !email || !token}>{busy ? 'Création…' : 'Créer ma clé'}</button>
      <button type="button" className="retour" onClick={onBack}><Icone nom="retour" />Retour à la connexion</button>
    </form>
  )
}

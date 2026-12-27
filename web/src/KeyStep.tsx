import { useId, useState, type FormEvent } from 'react'
import { ApiError, requestChallenge, sendSignature } from './api'
import { importPrivateKey, KeyError, signChallenge } from './crypto'
import { Icone } from './icones'

export function readText(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(String(reader.result))
    reader.onerror = () => reject(new KeyError('Ce fichier n’a pas pu être lu.'))
    reader.readAsText(file)
  })
}

type Props = { onDone: (email: string, pending: string) => void; onFirstLogin: () => void; onInscription?: () => void }

export function KeyStep({ onDone, onFirstLogin, onInscription }: Props) {
  const emailId = useId()
  const fileId = useId()
  const [email, setEmail] = useState('')
  const [file, setFile] = useState<File | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function submit(e: FormEvent) {
    e.preventDefault()
    if (!file) {
      setError('Choisissez votre fichier de clé.')
      return
    }
    setBusy(true)
    setError('')
    try {
      const key = await importPrivateKey(await readText(file))
      const { nonce } = await requestChallenge(email)
      const { pending } = await sendSignature(email, nonce, await signChallenge(key, nonce))
      onDone(email, pending)
    } catch (err) {
      setError(err instanceof ApiError || err instanceof KeyError ? err.message : 'Une erreur est survenue.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <form onSubmit={submit} noValidate>
      <h1>Connexion</h1>
      <p className="etapes">Étape 1 sur 2 : votre email et votre fichier de clé.</p>
      <div className="champ">
        <label htmlFor={emailId}>Adresse email</label>
        <input
          id={emailId}
          type="email"
          autoComplete="username"
          required
          value={email}
          onChange={(e) => setEmail(e.target.value)}
        />
      </div>
      <div className="champ">
        <label htmlFor={fileId}>Fichier de clé (.pem)</label>
        <div className="fichier">
          <input id={fileId} type="file" accept=".pem" aria-describedby={`${fileId}-aide`} onChange={(e) => setFile(e.target.files?.[0] ?? null)} />
        </div>
        <p className="champ__aide" id={`${fileId}-aide`}>Ce fichier reste sur votre ordinateur. Il n’est jamais envoyé.</p>
      </div>
      {error && <p role="alert" className="erreur-champ"><Icone nom="alerte" />{error}</p>}
      <button type="submit" className="enregistrer bouton-large" disabled={busy || !email}>{busy ? 'Vérification…' : 'Continuer'}</button>
      <button type="button" className="retour" onClick={onFirstLogin}>Première connexion ?</button>
      {onInscription && (
        <div className="essai">
          <p>Vous voulez essayer le panel et créer votre site ?</p>
          <button type="button" className="bouton-clair" onClick={onInscription}>Créer un compte</button>
        </div>
      )}
    </form>
  )
}

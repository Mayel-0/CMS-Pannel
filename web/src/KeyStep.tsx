import { useId, useState, type FormEvent } from 'react'
import { ApiError, requestChallenge, sendSignature } from './api'
import { importPrivateKey, KeyError, signChallenge } from './crypto'

function readText(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(String(reader.result))
    reader.onerror = () => reject(new KeyError('Ce fichier n’a pas pu être lu.'))
    reader.readAsText(file)
  })
}

type Props = { onDone: (email: string, pending: string) => void; onFirstLogin: () => void }

export function KeyStep({ onDone, onFirstLogin }: Props) {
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
      <p>Étape 1 sur 2 : votre adresse email et votre fichier de clé.</p>
      <label htmlFor={emailId}>Adresse email</label>
      <input
        id={emailId}
        type="email"
        autoComplete="username"
        required
        value={email}
        onChange={(e) => setEmail(e.target.value)}
      />
      <label htmlFor={fileId}>Fichier de clé (.pem)</label>
      <input id={fileId} type="file" accept=".pem" onChange={(e) => setFile(e.target.files?.[0] ?? null)} />
      <p className="hint">Ce fichier reste sur votre ordinateur, il n’est jamais envoyé.</p>
      {error && <p role="alert" className="error">{error}</p>}
      <button type="submit" disabled={busy || !email}>{busy ? 'Vérification…' : 'Continuer'}</button>
      <button type="button" className="link" onClick={onFirstLogin}>Première connexion ?</button>
    </form>
  )
}

import { useId, useState, type FormEvent } from 'react'
import { ApiError, verifyCode, type Session } from './api'
import { Icone } from './icones'

type Props = { pending: string; email: string; local?: boolean; onDone: (s: Session) => void; onRestart: () => void }

export function CodeStep({ pending, email, local, onDone, onRestart }: Props) {
  const codeId = useId()
  const [code, setCode] = useState('')
  const [error, setError] = useState('')
  const [locked, setLocked] = useState(false)
  const [busy, setBusy] = useState(false)

  async function submit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      onDone(await verifyCode(pending, code))
    } catch (err) {
      const apiErr = err instanceof ApiError ? err : null
      setLocked(apiErr?.status === 429)
      setError(apiErr?.message ?? 'Une erreur est survenue.')
      setCode('')
    } finally {
      setBusy(false)
    }
  }

  return (
    <form onSubmit={submit} noValidate>
      <h1>{local ? 'Code affiché dans le terminal' : 'Code reçu par email'}</h1>
      <p className="etapes">Étape 2 sur 2 : {local ? 'un code à 6 chiffres vient de s’afficher dans la fenêtre où le panel tourne.' : `un code à 6 chiffres vient d’arriver sur ${email}.`} Il marche 10 minutes.</p>
      <div className="champ">
        <label htmlFor={codeId}>Code à 6 chiffres</label>
        <input
          id={codeId}
          className="code"
          inputMode="numeric"
          autoComplete="one-time-code"
          maxLength={6}
          pattern="[0-9]{6}"
          value={code}
          disabled={locked}
          aria-describedby={error ? `${codeId}-erreur` : undefined}
          onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))}
        />
        {error && <p role="alert" id={`${codeId}-erreur`} className="erreur-champ"><Icone nom="alerte" />{error}</p>}
      </div>
      <button type="submit" className="enregistrer bouton-large" disabled={busy || locked || code.length !== 6}>
        {busy ? 'Vérification…' : 'Se connecter'}
      </button>
      <button type="button" className="retour" onClick={onRestart}><Icone nom="retour" />Recommencer la connexion</button>
    </form>
  )
}

import { useCallback, useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { ApiError, confirmer, demanderConfirmation } from './api'
import { Dialogue } from './Dialogue'
import { Icone } from './icones'
import { messageOf } from './usePage'

// Actions sensibles (comptes, clés) : le serveur exige un code saisi il y a moins de 15 minutes. S'il manque, une fenêtre
// le demande, puis l'action est refaite toute seule. Renvoie null si la personne abandonne.
export function useConfirmation(csrf: string, local: boolean): { sur: <T>(f: () => Promise<T>) => Promise<T | null>; fenetre: ReactNode } {
  const [suite, setSuite] = useState<((ok: boolean) => void) | null>(null)
  const sur = useCallback(async <T,>(f: () => Promise<T>): Promise<T | null> => {
    try {
      return await f()
    } catch (e) {
      if (!(e instanceof ApiError) || e.besoin !== 'confirmation') throw e
    }
    const ok = await new Promise<boolean>((r) => setSuite(() => r))
    setSuite(null)
    return ok ? f() : null
  }, [])
  return { sur, fenetre: suite && <SaisieCode csrf={csrf} local={local} onOk={() => suite(true)} onNon={() => suite(false)} /> }
}

function SaisieCode({ csrf, local, onOk, onNon }: { csrf: string; local: boolean; onOk: () => void; onNon: () => void }) {
  const [pending, setPending] = useState('')
  const [code, setCode] = useState('')
  const [erreur, setErreur] = useState('')
  const [occupe, setOccupe] = useState(false)
  const parti = useRef(false)

  const envoyer = useCallback(() => {
    setErreur('')
    demanderConfirmation(csrf).then((r) => setPending(r.pending)).catch((e) => setErreur(messageOf(e)))
  }, [csrf])
  useEffect(() => { if (!parti.current) { parti.current = true; envoyer() } }, [envoyer])

  async function submit(e: FormEvent) {
    e.preventDefault()
    setOccupe(true)
    setErreur('')
    try { await confirmer(pending, code, csrf); onOk() } catch (err) { setErreur(messageOf(err)); setCode('') } finally { setOccupe(false) }
  }

  return (
    <Dialogue titre="Confirmez que c’est vous" onFermer={onNon}>
      <form onSubmit={submit} className="confirmation">
        <p>{local ? 'Un code vient de s’afficher dans la fenêtre où le panel tourne.' : 'Un code vient de partir par email.'} Il est demandé avant de toucher aux comptes et aux clés, puis plus pendant 15 minutes.</p>
        <div className="champ">
          <label htmlFor="code-confirmation">Code à 6 chiffres</label>
          <input id="code-confirmation" className="code" inputMode="numeric" autoComplete="one-time-code" maxLength={6} value={code} onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))} />
        </div>
        {erreur && <p role="alert" className="erreur-champ"><Icone nom="alerte" />{erreur}</p>}
        <div className="dialogue__actions">
          <button type="button" className="bouton-clair" onClick={envoyer}>Renvoyer un code</button>
          <button type="submit" className="bouton-plein" disabled={occupe || !pending || code.length !== 6}>Confirmer</button>
        </div>
      </form>
    </Dialogue>
  )
}

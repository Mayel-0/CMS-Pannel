import { useCallback, useEffect, useRef, useState } from 'react'
import { brancherPorte, defiAppareil, ouvrirAppareil } from './api'
import { Dialogue } from './Dialogue'
import { Icone } from './icones'
import { messageOf } from './usePage'
import { signer } from './webauthn'

// Le serveur demande l'appareil ? Cette fenêtre s'ouvre, et l'action reprend toute seule. Plusieurs appels en même temps
// partagent la même demande : un seul doigt suffit.
export function VerrouAppareil({ csrf }: { csrf: string }) {
  const [suite, setSuite] = useState<((ok: boolean) => void) | null>(null)
  const enCours = useRef<Promise<boolean> | null>(null)
  useEffect(() => {
    brancherPorte(() => (enCours.current ??= new Promise<boolean>((r) => setSuite(() => r)).finally(() => { enCours.current = null; setSuite(null) })))
    return () => brancherPorte(null)
  }, [])
  return suite && <Demande csrf={csrf} onFin={suite} />
}

function Demande({ csrf, onFin }: { csrf: string; onFin: (ok: boolean) => void }) {
  const [erreur, setErreur] = useState('')
  const [occupe, setOccupe] = useState(false)
  const essayer = useCallback(async () => {
    setOccupe(true)
    setErreur('')
    try {
      const d = await defiAppareil('ouvrir', csrf)
      await ouvrirAppareil(d.defi, await signer(d), csrf)
      onFin(true)
    } catch (e) { setErreur(messageOf(e)) } finally { setOccupe(false) }
  }, [csrf, onFin])
  return (
    <Dialogue titre="C’est bien votre ordinateur ?" onFermer={() => onFin(false)}>
      <div className="confirmation">
        <p>Posez votre doigt sur Touch ID, ou tapez le code de l’ordinateur. Rien ne s’ouvre sans lui.</p>
        {erreur && <p role="alert" className="erreur-champ"><Icone nom="alerte" />{erreur}</p>}
        <div className="dialogue__actions">
          <button type="button" className="bouton-clair" onClick={() => onFin(false)}>Pas maintenant</button>
          <button type="button" className="bouton-plein" disabled={occupe} onClick={() => void essayer()}><Icone nom="doigt" />{occupe ? 'J’attends…' : 'Utiliser cet appareil'}</button>
        </div>
      </div>
    </Dialogue>
  )
}

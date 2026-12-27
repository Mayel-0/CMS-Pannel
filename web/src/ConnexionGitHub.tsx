import { useEffect, useId, useState } from 'react'
import { connecterGitHub, demarrerAppareil, etatAppareil, oublierGitHub } from './api'
import { Icone } from './icones'
import { messageOf } from './usePage'

type Props = { login: string; appareil: boolean; csrf: string; onChange: (login: string) => void }

// Connexion du compte GitHub : par code sur github.com quand elle est activée, ou par jeton collé ici.
export function ConnexionGitHub({ login, appareil, csrf, onChange }: Props) {
  const id = useId()
  const [jeton, setJeton] = useState('')
  const [erreur, setErreur] = useState('')
  const [occupe, setOccupe] = useState(false)
  const [code, setCode] = useState<{ code: string; adresse: string; pause: number } | null>(null)

  const essayer = async (f: () => Promise<void>) => {
    setOccupe(true)
    setErreur('')
    try { await f() } catch (e) { setErreur(messageOf(e)) } finally { setOccupe(false) }
  }

  const envoyer = () => {
    if (jeton.trim() === '' || occupe) return
    void essayer(async () => { const r = await connecterGitHub(jeton, csrf); setJeton(''); onChange(r.login) })
  }

  // Attend la validation sur github.com, au rythme demandé par GitHub.
  useEffect(() => {
    if (!code) return
    let alive = true
    const t = setInterval(() => {
      etatAppareil(csrf)
        .then((r) => { if (alive && r.etat === 'ok') { setCode(null); onChange(r.login ?? '') } })
        .catch((e) => { if (alive) { setCode(null); setErreur(messageOf(e)) } })
    }, (code.pause + 1) * 1000)
    return () => { alive = false; clearInterval(t) }
  }, [code, csrf, onChange])

  if (login) {
    return (
      <div className="github">
        <p className="github__etat"><Icone nom="coche" />Connecté à GitHub avec le compte <strong>{login}</strong></p>
        <button type="button" className="lien" disabled={occupe} onClick={() => void essayer(async () => { await oublierGitHub(csrf); onChange('') })}>Déconnecter</button>
        {erreur && <p role="alert" className="erreur-champ"><Icone nom="alerte" />{erreur}</p>}
      </div>
    )
  }

  return (
    <div className="github github--form">
      {appareil && (code ? (
        <div role="status">
          <p>Ouvrez <a className="lien" href={code.adresse} target="_blank" rel="noreferrer">github.com/login/device<Icone nom="dehors" /></a> et tapez ce code :</p>
          <p className="code-affiche">{code.code}</p>
          <p className="champ__aide">Cette page se met à jour toute seule dès que c’est validé.</p>
        </div>
      ) : (
        <>
          <button type="button" className="bouton-plein" disabled={occupe} onClick={() => void essayer(async () => setCode(await demarrerAppareil(csrf)))}><Icone nom="branche" />Se connecter avec GitHub</button>
          <p className="champ__aide">Donne accès à tous vos dépôts. Pour n’en ouvrir qu’un, collez plutôt un jeton limité.</p>
        </>
      ))}
      {/* Pas de <form> : ce bloc est aussi posé dans le formulaire de création de site. */}
      <div className="champ">
        <label htmlFor={id}>Jeton GitHub</label>
        <div className="ligne-champ">
          <input id={id} type="password" autoComplete="off" spellCheck={false} value={jeton} onChange={(e) => setJeton(e.target.value)}
            onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); envoyer() } }} aria-describedby={`${id}-aide`} />
          <button type="button" className="bouton-plein" disabled={occupe || jeton.trim() === ''} onClick={envoyer}>{occupe ? 'Vérification…' : 'Connecter'}</button>
        </div>
        <div id={`${id}-aide`} className="champ__aide">
          <p><a className="lien" href="https://github.com/settings/personal-access-tokens/new" target="_blank" rel="noreferrer">Créer un jeton sur GitHub<Icone nom="dehors" /></a></p>
          <p>Choisissez seulement le dépôt du site, avec le droit « Contents » en lecture et écriture. Pour que le panel crée le dépôt à votre place, ajoutez « Administration » en écriture sur tous les dépôts.</p>
          <p>Le jeton est chiffré sur le serveur et n’est plus jamais affiché.</p>
        </div>
      </div>
      {erreur && <p role="alert" className="erreur-champ"><Icone nom="alerte" />{erreur}</p>}
    </div>
  )
}

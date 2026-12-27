import { useEffect, useState } from 'react'
import { ApiError, changerMaCle, requestChallenge } from './api'
import { useConfirmation } from './Confirmation'
import { generateKeyPair, importPrivateKey, KeyError, signChallenge, type KeyPairPem } from './crypto'
import { Dialogue } from './Dialogue'
import { Icone } from './icones'
import { readText } from './KeyStep'

type Props = { email: string; csrf: string; local: boolean; onFermer: () => void; onFini: () => void }

// Changer sa propre clé : la nouvelle est créée ici et téléchargée AVANT de remplacer l'ancienne, pour ne jamais rester dehors.
export function MaCle({ email, csrf, local, onFermer, onFini }: Props) {
  const [ancienne, setAncienne] = useState<File | null>(null)
  const [paire, setPaire] = useState<KeyPairPem | null>(null)
  const [url, setUrl] = useState('')
  const [gardee, setGardee] = useState(false)
  const [erreur, setErreur] = useState('')
  const [occupe, setOccupe] = useState(false)
  const [fini, setFini] = useState(false)
  const { sur, fenetre } = useConfirmation(csrf, local)
  useEffect(() => () => { if (url) URL.revokeObjectURL(url) }, [url])

  const essayer = async (f: () => Promise<void>) => {
    setOccupe(true)
    setErreur('')
    try { await f() } catch (e) { setErreur(e instanceof ApiError || e instanceof KeyError ? e.message : 'Une erreur est survenue. Votre clé actuelle marche toujours.') } finally { setOccupe(false) }
  }
  const creer = () => essayer(async () => {
    await importPrivateKey(await readText(ancienne!)) // fichier illisible : dit tout de suite
    const p = await generateKeyPair()
    setPaire(p)
    setUrl(URL.createObjectURL(new Blob([p.privateKey], { type: 'application/x-pem-file' })))
  })
  const remplacer = () => essayer(async () => {
    const r = await sur(async () => {
      const cle = await importPrivateKey(await readText(ancienne!))
      const { nonce } = await requestChallenge(email)
      return changerMaCle({ nonce, signature: await signChallenge(cle, nonce), publicKey: paire!.publicKey }, csrf)
    })
    if (r) setFini(true)
  })

  if (fenetre) return fenetre
  if (fini) {
    return (
      <Dialogue titre="Votre clé est changée" onFermer={onFini}>
        <p>L’ancien fichier ne marche plus. Vous êtes déconnecté partout : reconnectez-vous avec le nouveau.</p>
        <div className="dialogue__actions"><button type="button" className="bouton-plein" onClick={onFini}>Me reconnecter</button></div>
      </Dialogue>
    )
  }
  return (
    <Dialogue titre="Changer ma clé" onFermer={onFermer}>
      <p>À faire si votre fichier a pu être copié, ou pour en changer de temps en temps.</p>
      <div className="confirmation">
        <div className="champ">
          <label htmlFor="cle-actuelle">Votre clé actuelle (.pem)</label>
          <div className="fichier"><input id="cle-actuelle" type="file" accept=".pem" disabled={paire !== null} onChange={(e) => setAncienne(e.target.files?.[0] ?? null)} /></div>
        </div>
        {!paire && <button type="button" className="bouton-plein" disabled={!ancienne || occupe} onClick={() => void creer()}><Icone nom="cle" />Créer une nouvelle clé</button>}
        {paire && (
          <>
            <a className="bouton-plein" href={url} download="ma-nouvelle-cle.pem"><Icone nom="telecharger" />Télécharger la nouvelle clé</a>
            <label className="check"><input type="checkbox" checked={gardee} onChange={(e) => setGardee(e.target.checked)} />J’ai enregistré le nouveau fichier</label>
            <button type="button" className="bouton-plein" disabled={!gardee || occupe} onClick={() => void remplacer()}>Remplacer mon ancienne clé</button>
          </>
        )}
        {erreur && <p role="alert" className="erreur-champ"><Icone nom="alerte" />{erreur}</p>}
      </div>
    </Dialogue>
  )
}

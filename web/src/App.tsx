import { useCallback, useEffect, useMemo, useState } from 'react'
import { ApiError, currentSession, getMoi, getOptions, logout, ouvrirSite, type Moi, type Options, type Session } from './api'
import { CodeStep } from './CodeStep'
import { Editor } from './Editor'
import { EnrolStep } from './EnrolStep'
import { InscriptionStep } from './InscriptionStep'
import { LeaveWarning } from './LeaveWarning'
import { UnsavedContext } from './unsaved'
import { ed25519Supported } from './crypto'
import { KeyStep } from './KeyStep'
import { MaCle } from './MaCle'
import { Icone, Marque } from './icones'
import { VerrouAppareil } from './VerrouAppareil'
import { VosSites } from './VosSites'

type Step = { name: 'loading' } | { name: 'key' } | { name: 'enrol'; email?: string; token?: string } | { name: 'inscription' } | { name: 'code'; email: string; pending: string }

const SITE = /^#\/site\/([a-z0-9-]+)$/
const siteDuLien = () => SITE.exec(location.hash)?.[1] ?? ''

// Lien reçu par email : « #activation=…&email=… ». Retiré aussitôt de la barre d'adresse et de l'historique.
function activation(): { email: string; token: string } | null {
  if (!location.hash.startsWith('#activation=')) return null
  const p = new URLSearchParams(location.hash.slice(1))
  history.replaceState(null, '', location.pathname)
  return { token: p.get('activation') ?? '', email: p.get('email') ?? '' }
}

// Rôle inconnu ou route absente : écran du client, le plus restreint. Le serveur vérifie de toute façon chaque droit.
const CLIENT = { role: 'client' } as Moi

export function App() {
  const [moi, setMoi] = useState<Moi | null>(null)
  const [cle, setCle] = useState(false)
  const [ferme, setFerme] = useState(false) // compte ouvert, mais l'appareil n'a pas encore été reconnu
  const [site, setSite] = useState('')
  const [options, setOptions] = useState<Options>({ inscription: false, local: false })
  const [step, setStep] = useState<Step>({ name: 'loading' })
  const [session, setSession] = useState<Session | null>(null)
  const [supported, setSupported] = useState(true)
  const [changes, setChanges] = useState(0)
  const dirty = changes > 0
  const [pendingAction, setPendingAction] = useState<(() => void) | null>(null)

  useEffect(() => {
    ed25519Supported().then(setSupported)
    getOptions().then((o) => setOptions({ inscription: o.inscription === true, local: o.local === true })).catch(() => undefined)
    const code = activation()
    currentSession().then((s) => {
      setSession(s)
      setStep(code && !s ? { name: 'enrol', ...code } : { name: 'key' })
    })
  }, [])

  const recharger = useCallback(async () => {
    let sansAppareil = false
    const m = await getMoi().catch((e) => { sansAppareil = e instanceof ApiError && e.besoin === 'appareil'; return null })
    setFerme(sansAppareil)
    if (sansAppareil) return null
    setMoi((avant) => (m?.role ? m : avant ?? CLIENT))
    return m
  }, [])
  useEffect(() => {
    if (!session) { setFerme(false); return setMoi(null) }
    void recharger().then((m) => { if (m?.sites?.some((s) => s.id === siteDuLien())) ouvrir(siteDuLien()) })
  }, [session, recharger])

  function ouvrir(id: string) {
    ouvrirSite(id)
    setSite(id)
    history.replaceState(null, '', id ? `#/site/${id}` : location.pathname)
    if (!id) void recharger()
  }

  // Ferme l'onglet ou recharge : le navigateur affiche sa propre confirmation.
  useEffect(() => {
    if (!dirty) return
    const warn = (e: BeforeUnloadEvent) => e.preventDefault()
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [dirty])

  const unsaved = useMemo(
    () => ({ setChanges, guard: (action: () => void) => (dirty ? setPendingAction(() => action) : action()) }),
    [dirty],
  )

  async function leave() {
    if (session) await logout(session.csrf).catch(() => undefined)
    setChanges(0)
    ouvrirSite('')
    setSite('')
    history.replaceState(null, '', location.pathname)
    setSession(null)
  }

  function continueAnyway() {
    const action = pendingAction
    setPendingAction(null)
    setChanges(0)
    action?.()
  }

  if (step.name === 'loading') return <main className="attente"><p>Chargement…</p></main>

  const verrou = session && <VerrouAppareil csrf={session.csrf} />
  if (session && ferme) {
    return (
      <div className="connexion">
        <Etabli />
        <main className="connexion__form">
          <h1>Il manque votre appareil</h1>
          <p className="etapes">Ce compte ne s’ouvre qu’avec un ordinateur enregistré.</p>
          <button type="button" className="enregistrer bouton-large" onClick={() => void recharger()}><Icone nom="doigt" />Utiliser cet appareil</button>
          <button type="button" className="retour" onClick={() => void leave()}><Icone nom="retour" />Se déconnecter</button>
          <p className="champ__aide">Ordinateur perdu ou changé ? Dans le terminal du serveur : <code>sudo cms-appareil liste</code></p>
        </main>
        {verrou}
      </div>
    )
  }
  if (session && !moi) return <><main className="attente"><p>Chargement…</p></main>{verrou}</>

  const gere = moi?.role === 'admin' || moi?.role === 'createur'
  if (session && moi && gere && !site) {
    return <>{verrou}<VosSites moi={moi} csrf={session.csrf} onLogout={() => void leave()} onRecharger={async () => { await recharger() }}
      onOuvrir={ouvrir} onGitHub={(login) => { setMoi({ ...moi, github: { appareil: moi.github?.appareil ?? false, login } }) }} /></>
  }

  if (session) {
    return (
      <UnsavedContext.Provider value={unsaved}>
        <Editor key={site} csrf={session.csrf} email={session.email} modeles={moi?.modeles} onSites={gere ? () => unsaved.guard(() => ouvrir('')) : undefined} onCle={() => unsaved.guard(() => setCle(true))} onLogout={() => unsaved.guard(() => void leave())} />
        {cle && <MaCle email={session.email} csrf={session.csrf} local={options.local} onFermer={() => setCle(false)} onFini={() => { setCle(false); void leave() }} />}
        {verrou}
        {pendingAction && <LeaveWarning changes={changes} onContinue={continueAnyway} onCancel={() => setPendingAction(null)} />}
      </UnsavedContext.Provider>
    )
  }

  return (
    <div className="connexion">
      <Etabli />
      <main className="connexion__form">
        {!supported && (
          <p role="alert" className="erreur-champ">
            <Icone nom="alerte" />Votre navigateur est trop ancien pour la connexion sécurisée. Mettez-le à jour (Chrome 137, Firefox 129 ou Safari 17 minimum).
          </p>
        )}
        {step.name === 'enrol' ? (
          <EnrolStep email={step.email} token={step.token} libre={options.inscription} onDone={() => setStep({ name: 'key' })} onBack={() => setStep({ name: 'key' })} />
        ) : step.name === 'inscription' ? (
          <InscriptionStep local={options.local} onBack={() => setStep({ name: 'key' })} onCode={(email) => setStep({ name: 'enrol', email })} />
        ) : step.name === 'key' ? (
          <KeyStep
            onDone={(email, pending) => setStep({ name: 'code', email, pending })}
            onFirstLogin={() => setStep({ name: 'enrol' })}
            onInscription={options.inscription ? () => setStep({ name: 'inscription' }) : undefined}
          />
        ) : (
          <CodeStep
            email={step.email}
            local={options.local}
            pending={step.pending}
            onDone={(s) => { setStep({ name: 'key' }); setSession(s) }}
            onRestart={() => setStep({ name: 'key' })}
          />
        )}
      </main>
    </div>
  )
}

// Moitié « établi » de l'écran de connexion : la marque, une phrase, l'illustration de la clé accrochée (Léa).
function Etabli() {
  return (
    <div className="connexion__etabli">
      <Marque />
      <div>
        <p className="connexion__phrase">Vos textes et vos photos, à portée de main.</p>
        <p className="connexion__sous">Changez un prix, une photo ou vos horaires. Vous voyez le résultat avant de le mettre en ligne.</p>
      </div>
      <svg className="illu" viewBox="0 0 220 170" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <g fill="currentColor" stroke="none" opacity=".35">
          {PERFORATIONS.map(([x, y]) => <circle key={`${x}-${y}`} cx={x} cy={y} r="3" />)}
        </g>
        <path d="M60 60v14a8 8 0 0 0 16 0" />
        <circle cx="80" cy="104" r="20" /><circle cx="80" cy="104" r="7" />
        <path d="m94 118 34 34M116 140l8-8M124 148l6-6" />
        <path className="illu__metre" d="M100 60h30l10 10-10 10h-30z" />
        <circle className="illu__trou" cx="108" cy="70" r="3" />
        <path d="M76 74 100 70" />
      </svg>
    </div>
  )
}

const PERFORATIONS = [[20, 20], [60, 20], [100, 20], [140, 20], [180, 20], [20, 60], [140, 60], [180, 60], [20, 100], [180, 100], [20, 140], [60, 140], [180, 140]]

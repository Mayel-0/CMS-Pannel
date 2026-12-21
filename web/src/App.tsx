import { useEffect, useMemo, useState } from 'react'
import { currentSession, logout, type Session } from './api'
import { CodeStep } from './CodeStep'
import { Editor } from './Editor'
import { EnrolStep } from './EnrolStep'
import { LeaveWarning } from './LeaveWarning'
import { UnsavedContext } from './unsaved'
import { ed25519Supported } from './crypto'
import { KeyStep } from './KeyStep'
import { Icone, Marque } from './icones'

type Step = { name: 'loading' } | { name: 'key' } | { name: 'enrol' } | { name: 'code'; email: string; pending: string }

export function App() {
  const [step, setStep] = useState<Step>({ name: 'loading' })
  const [session, setSession] = useState<Session | null>(null)
  const [supported, setSupported] = useState(true)
  const [changes, setChanges] = useState(0)
  const dirty = changes > 0
  const [pendingAction, setPendingAction] = useState<(() => void) | null>(null)

  useEffect(() => {
    ed25519Supported().then(setSupported)
    currentSession().then((s) => {
      setSession(s)
      setStep({ name: 'key' })
    })
  }, [])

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
    setSession(null)
  }

  function continueAnyway() {
    const action = pendingAction
    setPendingAction(null)
    setChanges(0)
    action?.()
  }

  if (step.name === 'loading') return <main className="attente"><p>Chargement…</p></main>

  if (session) {
    return (
      <UnsavedContext.Provider value={unsaved}>
        <Editor csrf={session.csrf} email={session.email} onLogout={() => unsaved.guard(() => void leave())} />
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
          <EnrolStep onDone={() => setStep({ name: 'key' })} onBack={() => setStep({ name: 'key' })} />
        ) : step.name === 'key' ? (
          <KeyStep
            onDone={(email, pending) => setStep({ name: 'code', email, pending })}
            onFirstLogin={() => setStep({ name: 'enrol' })}
          />
        ) : (
          <CodeStep
            email={step.email}
            pending={step.pending}
            onDone={setSession}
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

import { useEffect, useMemo, useState } from 'react'
import { currentSession, logout, type Session } from './api'
import { CodeStep } from './CodeStep'
import { Editor } from './Editor'
import { EnrolStep } from './EnrolStep'
import { LeaveWarning } from './LeaveWarning'
import { UnsavedContext } from './unsaved'
import { ed25519Supported } from './crypto'
import { KeyStep } from './KeyStep'

type Step = { name: 'loading' } | { name: 'key' } | { name: 'enrol' } | { name: 'code'; email: string; pending: string }

export function App() {
  const [step, setStep] = useState<Step>({ name: 'loading' })
  const [session, setSession] = useState<Session | null>(null)
  const [supported, setSupported] = useState(true)
  const [dirty, setDirty] = useState(false)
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
    () => ({ setDirty, guard: (action: () => void) => (dirty ? setPendingAction(() => action) : action()) }),
    [dirty],
  )

  async function leave() {
    if (session) await logout(session.csrf).catch(() => undefined)
    setDirty(false)
    setSession(null)
  }

  function continueAnyway() {
    const action = pendingAction
    setPendingAction(null)
    setDirty(false)
    action?.()
  }

  if (step.name === 'loading') return <main><p>Chargement…</p></main>

  if (session) {
    return (
      <UnsavedContext.Provider value={unsaved}>
        <Editor csrf={session.csrf} email={session.email} onLogout={() => unsaved.guard(() => void leave())} />
        {pendingAction && <LeaveWarning onContinue={continueAnyway} onCancel={() => setPendingAction(null)} />}
      </UnsavedContext.Provider>
    )
  }

  return (
    <main>
      {!supported && (
        <p role="alert" className="error">
          Votre navigateur est trop ancien pour la connexion sécurisée. Mettez-le à jour (Chrome 137, Firefox 129 ou Safari 17 minimum).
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
  )
}

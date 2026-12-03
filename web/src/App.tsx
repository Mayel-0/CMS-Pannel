import { useEffect, useState } from 'react'
import { currentSession, logout, type Session } from './api'
import { CodeStep } from './CodeStep'
import { Editor } from './Editor'
import { EnrolStep } from './EnrolStep'
import { ed25519Supported } from './crypto'
import { KeyStep } from './KeyStep'

type Step = { name: 'loading' } | { name: 'key' } | { name: 'enrol' } | { name: 'code'; email: string; pending: string }

export function App() {
  const [step, setStep] = useState<Step>({ name: 'loading' })
  const [session, setSession] = useState<Session | null>(null)
  const [supported, setSupported] = useState(true)

  useEffect(() => {
    ed25519Supported().then(setSupported)
    currentSession().then((s) => {
      setSession(s)
      setStep({ name: 'key' })
    })
  }, [])

  async function leave() {
    if (session) await logout(session.csrf).catch(() => undefined)
    setSession(null)
  }

  if (step.name === 'loading') return <main><p>Chargement…</p></main>

  if (session) {
    return (
      <>
        <header className="bar">
          <span>{session.email}</span>
          <button type="button" className="link" onClick={leave}>Se déconnecter</button>
        </header>
        <Editor csrf={session.csrf} />
      </>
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

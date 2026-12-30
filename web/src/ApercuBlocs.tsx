import { useContext, useEffect, useRef, useState, type ReactNode } from 'react'
import { apercu, type Rendu } from './api'
import { CsrfContext } from './csrf'
import { desktopStyle, useSize } from './Preview'

const DELAI = 200 // ms après la dernière frappe

type Props = {
  pageId: string
  label: string
  content: unknown
  mobile: boolean
  sur?: string // page montrée quand on règle le design ou les infos du site
  actif: number | null // bloc ouvert dans le panneau
  survol: number | null
  tools?: ReactNode
  onPick: (i: number) => void
}

// Cadre sans aucun script (`sandbox` sans allow-scripts) : même un contenu malveillant ne peut rien exécuter.
// allow-same-origin sert à charger la feuille et les photos du site avec la session, et à écrire dedans d'ici.
const CADRE = '<!doctype html><html lang="fr"><head><meta charset="utf-8"><link rel="stylesheet" href="/apercu/style.css"></head><body></body></html>'

// Feuille du design et des blocs, construite d'ici : la politique de sécurité du panel interdit les <style> en ligne.
function poserStyle(doc: Document, css: string) {
  const vue = doc.defaultView as (Window & typeof globalThis) | null
  if (!vue?.CSSStyleSheet?.prototype.replaceSync) return
  const [ancienne] = doc.adoptedStyleSheets
  if (ancienne) return ancienne.replaceSync(css)
  const f = new vue.CSSStyleSheet()
  f.replaceSync(css)
  doc.adoptedStyleSheets = [f]
}

export function ApercuBlocs({ pageId, label, content, mobile, sur, actif, survol, tools, onPick }: Props) {
  const csrf = useContext(CsrfContext)
  const frame = useRef<HTMLIFrameElement>(null)
  const cadre = useRef<HTMLDivElement>(null)
  const { w, h } = useSize(cadre)
  const [charge, setCharge] = useState(false)
  const [rendu, setRendu] = useState<Rendu | null>(null)
  const [erreur, setErreur] = useState(false)
  const pick = useRef(onPick)
  pick.current = onPick
  const premier = useRef(true)

  useEffect(() => {
    let alive = true
    const t = setTimeout(() => {
      premier.current = false
      apercu(pageId, content, csrf, sur)
        .then((r) => { if (alive) { setRendu(r); setErreur(false) } })
        .catch(() => alive && setErreur(true))
    }, premier.current ? 0 : DELAI)
    return () => { alive = false; clearTimeout(t) }
  }, [pageId, content, csrf, sur])

  // Pose le HTML et le design dans le cadre ; la position de lecture est gardée.
  useEffect(() => {
    const doc = frame.current?.contentDocument
    if (!charge || !rendu || !doc?.body) return
    const neuf = new DOMParser().parseFromString(rendu.html, 'text/html')
    doc.body.replaceChildren(...[...neuf.body.childNodes].map((n) => doc.importNode(n, true)))
    poserStyle(doc, rendu.css)
  }, [rendu, charge])

  useEffect(() => {
    const doc = frame.current?.contentDocument
    if (!charge || !doc?.body) return
    doc.querySelectorAll<HTMLElement>('[data-bloc]').forEach((e) => {
      const i = Number(e.dataset.bloc)
      e.style.outline = i === actif ? '3px solid #0B57D0' : i === survol ? '2px dashed #0B57D0' : ''
      e.style.outlineOffset = '-3px'
      e.style.cursor = 'pointer'
    })
  }, [rendu, charge, actif, survol])

  // Bloc ouvert : amené à l'écran, seulement quand on en change (pas à chaque frappe).
  useEffect(() => {
    if (!charge || actif === null) return
    const reduce = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
    frame.current?.contentDocument?.querySelector(`[data-bloc="${actif}"]`)?.scrollIntoView?.({ block: 'start', behavior: reduce ? 'auto' : 'smooth' })
  }, [actif, charge])

  function pret() {
    const doc = frame.current?.contentDocument
    if (!doc) return
    // Un clic choisit un bloc : les liens du site ne sont pas suivis dans l'aperçu.
    doc.addEventListener('click', (e) => {
      e.preventDefault()
      const bloc = (e.target as Element | null)?.closest?.('[data-bloc]') as HTMLElement | null
      if (bloc?.dataset.bloc) pick.current(Number(bloc.dataset.bloc))
    })
    setCharge(true)
  }

  return (
    <div className={`apercu${mobile ? ' apercu--mobile' : ''}`}>
      {tools && <div className="apercu__outils">{tools}</div>}
      <div className="apercu__cadre" ref={cadre}>
        {!rendu && <p className="apercu__chargement">{erreur ? 'L’aperçu ne répond pas. Vos modifications sont gardées.' : 'Chargement de la page…'}</p>}
        <iframe ref={frame} srcDoc={CADRE} title={`Aperçu : ${label}`} sandbox="allow-same-origin" style={desktopStyle(mobile, w, h)} onLoad={pret} />
      </div>
      {rendu && erreur && <p role="status" className="apercu__retard">L’aperçu n’est plus à jour, il reprendra à la prochaine modification.</p>}
    </div>
  )
}

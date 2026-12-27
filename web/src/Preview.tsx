import { useEffect, useRef, useState, type CSSProperties, type ReactNode, type RefObject } from 'react'
import { Icone } from './icones'

const DRAFT_DELAY = 150 // ms : le site suit la frappe sans se redessiner à chaque touche
const DESKTOP_WIDTH = 1280 // px : en mode Ordinateur, un cadre plus étroit affiche la version ordinateur réduite
const PATH = /^[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+)*$/

// Seule une adresse complète http(s) est affichée : une adresse relative chargerait le panel lui-même dans le cadre.
// `?cms-preview` réveille le pont d'aperçu du site (MAEL-443) ; le visiteur normal ne l'a jamais.
export function previewUrl(url?: string): string | null {
  if (!url) return null
  try {
    const u = new URL(url)
    if (u.protocol !== 'https:' && u.protocol !== 'http:') return null
    u.searchParams.set('cms-preview', '1')
    return u.href
  } catch {
    return null
  }
}

export type Active = { path: string; label: string } | null

type Props = {
  url?: string
  label: string
  mobile: boolean
  pageId: string
  content: unknown
  active: Active
  hover: string | null
  shown?: boolean // écran étroit : vrai quand l'onglet Aperçu est affiché
  tools?: ReactNode // réglages affichés au-dessus du cadre sur écran étroit
  onPick: (path: string) => void
}

type SizeProps = { mobile: boolean; onChange: (mobile: boolean) => void }

export function SizeToggle({ mobile, onChange }: SizeProps) {
  return (
    <div className="taille" role="group" aria-label="Taille de l’aperçu">
      <button type="button" aria-pressed={!mobile} title="Ordinateur" onClick={() => onChange(false)}><Icone nom="ordi" />Ordinateur</button>
      <button type="button" aria-pressed={mobile} title="Mobile" onClick={() => onChange(true)}><Icone nom="mobile" />Mobile</button>
    </div>
  )
}

// Largeur et hauteur du cadre, suivies pendant le redimensionnement (absent de jsdom : aucune mise à l'échelle).
export function useSize(el: RefObject<HTMLElement | null>) {
  const [size, setSize] = useState({ w: 0, h: 0 })
  useEffect(() => {
    if (!el.current || typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(([e]) => setSize({ w: e.contentRect.width, h: e.contentRect.height }))
    ro.observe(el.current)
    return () => ro.disconnect()
  }, [el])
  return size
}

// Mode Ordinateur dans un cadre étroit : la page est rendue à 1280 px puis réduite, comme sur un vrai écran.
export function desktopStyle(mobile: boolean, w: number, h: number): CSSProperties | undefined {
  if (mobile || w <= 0 || w >= DESKTOP_WIDTH) return undefined
  const scale = w / DESKTOP_WIDTH
  return { width: DESKTOP_WIDTH, height: h / scale, transform: `scale(${scale})`, transformOrigin: '0 0' }
}

// Chemins côté site : « <page>.<champ> » (ex. accueil.hero.titre).
export function Preview({ url, label, mobile, pageId, content, active, hover, shown = false, tools, onPick }: Props) {
  const src = previewUrl(url)
  const origin = src ? new URL(src).origin : null
  const frame = useRef<HTMLIFrameElement>(null)
  const cadre = useRef<HTMLDivElement>(null)
  const { w, h } = useSize(cadre)
  const [loadedSrc, setLoadedSrc] = useState<string | null>(null)
  const [ready, setReady] = useState(0) // incrémenté à chaque « cms:pret » : le site (re)chargé reçoit tout l'état
  const onPickRef = useRef(onPick)
  onPickRef.current = onPick

  // Jamais '*' : le message ne part que vers l'origine exacte du site affiché.
  const send = (message: object) => {
    if (origin) frame.current?.contentWindow?.postMessage(message, origin)
  }

  useEffect(() => {
    const onMessage = (e: MessageEvent) => {
      if (!origin || e.origin !== origin || e.source !== frame.current?.contentWindow) return
      const d = e.data as { type?: unknown; chemin?: unknown } | null
      if (d?.type === 'cms:pret') setReady((n) => n + 1)
      if (d?.type !== 'cms:clic' || typeof d.chemin !== 'string' || !PATH.test(d.chemin)) return
      if (d.chemin.startsWith(`${pageId}.`)) onPickRef.current(d.chemin.slice(pageId.length + 1))
    }
    window.addEventListener('message', onMessage)
    return () => window.removeEventListener('message', onMessage)
  }, [origin, pageId])

  useEffect(() => {
    if (!ready || typeof content !== 'object' || content === null) return
    const t = setTimeout(() => send({ type: 'cms:contenu', page: pageId, contenu: content }), DRAFT_DELAY)
    return () => clearTimeout(t)
  }, [content, pageId, ready])

  // Renvoyé aussi quand l'onglet Aperçu s'affiche : un cadre masqué ne peut pas défiler jusqu'à l'élément.
  useEffect(() => {
    if (ready) send({ type: 'cms:actif', chemin: active ? `${pageId}.${active.path}` : null, libelle: active?.label ?? '' })
  }, [active, pageId, ready, shown])

  useEffect(() => {
    if (ready) send({ type: 'cms:survol', chemin: hover ? `${pageId}.${hover}` : null })
  }, [hover, pageId, ready])

  return (
    <div className={`apercu${mobile ? ' apercu--mobile' : ''}`}>
      {tools && <div className="apercu__outils">{tools}</div>}
      <div className="apercu__cadre" ref={cadre}>
        {src ? (
          <>
            {loadedSrc !== src && <p className="apercu__chargement">Chargement de la page…</p>}
            {/* sandbox : le site garde ses scripts, mais ne peut ni ouvrir de pop-up ni naviguer le panel. */}
            <iframe ref={frame} key={src} src={src} title={`Aperçu : ${label}`} sandbox="allow-scripts allow-same-origin" style={desktopStyle(mobile, w, h)} onLoad={() => setLoadedSrc(src)} />
          </>
        ) : (
          <p className="apercu__vide">Aperçu indisponible : l’adresse de cette page n’est pas renseignée. Maël peut l’ajouter.</p>
        )}
      </div>
    </div>
  )
}

import { useEffect, useRef, useState } from 'react'

const DRAFT_DELAY = 150 // ms : le site suit la frappe sans se redessiner à chaque touche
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
  onPick: (path: string) => void
}

// Chemins côté site : « <page>.<champ> » (ex. accueil.hero.titre).
export function Preview({ url, label, mobile, pageId, content, active, hover, onPick }: Props) {
  const src = previewUrl(url)
  const origin = src ? new URL(src).origin : null
  const frame = useRef<HTMLIFrameElement>(null)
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

  useEffect(() => {
    if (ready) send({ type: 'cms:actif', chemin: active ? `${pageId}.${active.path}` : null, libelle: active?.label ?? '' })
  }, [active, pageId, ready])

  useEffect(() => {
    if (ready) send({ type: 'cms:survol', chemin: hover ? `${pageId}.${hover}` : null })
  }, [hover, pageId, ready])

  return (
    <div className={`apercu${mobile ? ' apercu--mobile' : ''}`}>
      <div className="apercu__cadre">
        {src ? (
          <>
            {loadedSrc !== src && <p className="apercu__chargement">Chargement de la page…</p>}
            {/* sandbox : le site garde ses scripts, mais ne peut ni ouvrir de pop-up ni naviguer le panel. */}
            <iframe ref={frame} key={src} src={src} title={`Aperçu : ${label}`} sandbox="allow-scripts allow-same-origin" onLoad={() => setLoadedSrc(src)} />
          </>
        ) : (
          <p className="apercu__vide">Aperçu indisponible : l’adresse de cette page n’est pas renseignée. Maël peut l’ajouter.</p>
        )}
      </div>
    </div>
  )
}

import { useState } from 'react'

// Seule une adresse complète http(s) est affichée : une adresse relative chargerait le panel lui-même dans le cadre.
export function previewUrl(url?: string): string | null {
  if (!url) return null
  try {
    const u = new URL(url)
    return u.protocol === 'https:' || u.protocol === 'http:' ? u.href : null
  } catch {
    return null
  }
}

type Props = { url?: string; label: string; mobile: boolean }

export function Preview({ url, label, mobile }: Props) {
  const src = previewUrl(url)
  const [loadedSrc, setLoadedSrc] = useState<string | null>(null)

  return (
    <div className={`apercu${mobile ? ' apercu--mobile' : ''}`}>
      <div className="apercu__cadre">
        {src ? (
          <>
            {loadedSrc !== src && <p className="apercu__chargement">Chargement de la page…</p>}
            {/* sandbox : le site garde ses scripts, mais ne peut ni ouvrir de pop-up ni naviguer le panel. */}
            <iframe key={src} src={src} title={`Aperçu : ${label}`} sandbox="allow-scripts allow-same-origin" onLoad={() => setLoadedSrc(src)} />
          </>
        ) : (
          <p className="apercu__vide">Aperçu indisponible : l’adresse de cette page n’est pas renseignée. Maël peut l’ajouter.</p>
        )}
      </div>
    </div>
  )
}

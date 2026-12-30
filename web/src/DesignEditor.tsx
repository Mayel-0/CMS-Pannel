import { useEffect, useRef } from 'react'
import type { PageData } from './api'
import { ChampDesign, IconeGroupe } from './Controles'
import { ECRITURES, GRAISSES, soucis, surCouleur, type Couleurs, type Design } from './design'
import { Icone } from './icones'
import type { Schema } from './schema'

type Props = {
  data: PageData; content: unknown; view: string | null; onView: (v: string | null) => void
  onChange: (v: unknown) => void; retour?: string; onRetour: () => void; prive: boolean
}

const AIDES: Record<string, string> = {
  couleurs: 'Fond, texte et couleur principale.', textes: 'Écritures, taille et épaisseur.', formes: 'Coins, bordure et ombre.', boutons: 'Forme et taille.', page: 'Largeur, espaces, haut et bas.',
}

// Design du site : un design tout prêt pour partir, puis cinq familles de réglages. Même navigation que les pages.
export function DesignEditor({ data, content, view, onView, onChange, retour, onRetour, prive }: Props) {
  const d = content as Design
  const groupes = Object.entries(data.schema.properties ?? {})
  const ouvert = groupes.find(([k]) => k === view)
  const racine = useRef<HTMLDivElement>(null)
  const avant = useRef(view)
  useEffect(() => {
    const quitte = avant.current
    avant.current = view
    if (quitte === view) return
    racine.current?.querySelector<HTMLElement>(view ? 'h2' : `[data-section="${quitte}"]`)?.focus()
  }, [view])

  if (ouvert) {
    const [cle, schema] = ouvert
    return (
      <div ref={racine}>
        <section className="reglages" aria-labelledby="reglages-titre" key={cle}>
          <div className="reglages__tete">
            <button type="button" className="retour" onClick={() => onView(null)}><Icone nom="retour" />Tout le design</button>
            <div className="reglages__titre"><span className="etiquette__oeillet"><Icone nom={IconeGroupe[cle as keyof typeof IconeGroupe]} /></span><h2 id="reglages-titre" tabIndex={-1}>{schema.title}</h2></div>
          </div>
          <div className="champs"><Famille cle={cle} schema={schema} value={(d as unknown as Record<string, Record<string, unknown>>)[cle] ?? {}} onChange={(v) => onChange({ ...d, [cle]: v })} /></div>
        </section>
      </div>
    )
  }

  const modeles = data.schema['x-modeles'] ?? []
  return (
    <div ref={racine} className="panneau__dedans">
      <button type="button" className="retour retour--haut" onClick={onRetour}><Icone nom="retour" />{retour ? `Page « ${retour} »` : 'Vos pages'}</button>
      <div className="panneau__tete"><h1>Design du site</h1></div>
      <p className="panneau__aide">Ces réglages changent toutes les pages d’un coup. Essayez sans risque : {prive ? 'rien n’est gardé' : 'vos visiteurs ne voient rien'} avant « Enregistrer ».</p>
      <h2 className="design__titre">Partir d’un design prêt</h2>
      <ul className="modeles">
        {modeles.map((m) => (
          <li key={m.id}><button type="button" className="modele" aria-pressed={memes(m.design, d)} onClick={() => onChange(m.design)}><Vignette d={m.design} /><span>{m.nom}</span></button></li>
        ))}
      </ul>
      <h2 className="design__titre">Puis le mettre à votre goût</h2>
      <ul className="sections">
        {groupes.map(([k, s]) => (
          <li key={k}>
            <button type="button" className="etiquette" data-section={k} onClick={() => onView(k)}>
              <span className="etiquette__oeillet"><Icone nom={IconeGroupe[k as keyof typeof IconeGroupe]} /></span>
              <span className="etiquette__nom">{s.title}</span>
              <span className="etiquette__aide">{k === 'couleurs' && d?.couleurs ? <Nuancier c={d.couleurs} /> : AIDES[k]}</span>
              <Icone nom="chevron" />
            </button>
          </li>
        ))}
      </ul>
      <p className="panneau__note"><Icone nom="reglages" /><span>Pour changer un seul endroit de la page, ouvrez son bloc puis l’onglet « Style ».</span></p>
    </div>
  )
}

const memes = (a: Design, b: Design) => JSON.stringify(Object.entries(a).map(([, g]) => Object.entries(g).sort())) === JSON.stringify(Object.keys(a).map((k) => Object.entries((b as unknown as Record<string, object>)?.[k] ?? {}).sort()))

function Nuancier({ c }: { c: Couleurs }) {
  return <span className="nuancier">{[c.fond, c.surface, c.accent, c.texte].map((x, i) => <i key={i} style={{ background: x }} />)}</span>
}

type FamilleProps = { cle: string; schema: Schema; value: Record<string, unknown>; onChange: (v: Record<string, unknown>) => void }
const PLUS = new Set(['doux', 'trait'])

function Famille({ cle, schema, value, onChange }: FamilleProps) {
  const props = Object.entries(schema.properties ?? {})
  const champ = ([k, s]: [string, Schema]) => <ChampDesign key={k} nom={k} path={`${cle}.${k}`} schema={s} value={value[k]} onChange={(v) => onChange({ ...value, [k]: v })} />
  if (cle !== 'couleurs') return <>{props.map(champ)}</>
  const pb = soucis(value as Couleurs)
  return (
    <>
      <div className="couleurs">{props.filter(([k]) => !PLUS.has(k)).map(champ)}</div>
      <Lisibilite soucis={pb} onCorriger={() => onChange(pb.reduce((v, s) => ({ ...v, [s.cle]: s.mieux }), value))} />
      <details className="plus"><summary><Icone nom="reglages" /><span><span className="plus__titre">Couleurs en plus</span><span className="plus__liste">Texte discret, traits</span></span><Icone nom="chevron" /></summary>
        <div className="plus__champs couleurs">{props.filter(([k]) => PLUS.has(k)).map(champ)}</div></details>
    </>
  )
}

export function Lisibilite({ soucis: l, onCorriger }: { soucis: { quoi: string }[]; onCorriger: () => void }) {
  return (
    <div role="status">
      {l.length === 0
        ? <p className="lisible"><Icone nom="coche" />Ces couleurs se lisent bien ensemble.</p>
        : <div className="alerte alerte--douce"><Icone nom="alerte" /><div>{l.map((s) => <p key={s.quoi}>{s.quoi}</p>)}<button type="button" className="bouton-clair" onClick={onCorriger}>Rendre lisible</button></div></div>}
    </div>
  )
}

// Un vrai petit bout de site : c'est le design lui-même qui se montre, pas un carré de couleur.
export function Vignette({ d }: { d: Design }) {
  const c = d.couleurs, sur = surCouleur(c.accent), haut = d.page.haut === 'inverse' ? c.texte : d.page.haut === 'doux' ? c.surface : d.page.haut === 'accent' ? c.accent : c.fond
  const plein = d.boutons.forme === 'plein'
  return (
    <span className="vignette" aria-hidden="true" style={{ background: c.fond, color: c.texte }}>
      <span className="vignette__haut" style={{ background: haut }} />
      <span className="vignette__titre" style={{ fontFamily: ECRITURES[d.textes.titres], fontWeight: GRAISSES[d.textes.graisse], textTransform: d.textes.majuscules ? 'uppercase' : 'none', fontSize: `${(d.textes.titres === 'caveat' ? 1.35 : 1.1) * Math.min(1.2, d.textes.titre / 100)}rem` }}>Bonjour</span>
      <span className="vignette__bas">
        <i style={{ background: plein ? c.accent : 'none', border: `${Math.max(plein ? 0 : 1, Math.min(2, d.boutons.bordure))}px solid ${c.accent}`, borderRadius: Math.min(9, d.boutons.arrondi), color: sur }} />
        <i style={{ background: c.surface, border: d.formes.bordure ? `${Math.min(2, d.formes.bordure)}px solid ${c.trait}` : 'none', borderRadius: Math.min(9, d.formes.arrondi / 2) }} />
      </span>
    </span>
  )
}

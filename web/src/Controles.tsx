import { useContext, useId, useState, type ReactNode } from 'react'
import { DesignContext, ECRITURES } from './design'
import { HEX } from './riche'
import { kindOf, type Schema } from './schema'

// Contrôles du design : une réglette, un choix parmi quelques-uns, une couleur. Ils suivent le schéma (bornes, libellés).
// Une valeur absente se lit « comme le site » : on voit la valeur suivie, et un seul bouton pour y revenir.

type Props = { nom: string; path: string; schema: Schema; value: unknown; onChange: (v: unknown) => void; facultatif?: boolean; suivi?: number }

export function ChampDesign(p: Props) {
  const kind = kindOf(p.schema)
  if (p.schema['x-widget'] === 'police') return <Ecriture {...p} />
  if (p.schema.enum) return <Segments {...p} />
  if (kind === 'integer') return <Reglette {...p} />
  if (kind === 'boolean') return (
    <div className="champ" data-path={p.path}><label className="check"><input type="checkbox" checked={p.value === true} onChange={(e) => p.onChange(e.target.checked)} />{p.schema.title}</label></div>
  )
  return <Couleur {...p} />
}

export function Revenir({ quoi, onClick }: { quoi: string; onClick: () => void }) {
  return <button type="button" className="revenir" onClick={onClick}>Comme le site<span className="sr-only"> : {quoi}</span></button>
}

export function Reglette({ path, schema, value, onChange, facultatif, suivi }: Props) {
  const id = useId()
  const min = schema.minimum ?? 0, max = schema.maximum ?? 100, unite = schema['x-unite'] ?? 'px'
  const pose = typeof value === 'number'
  const v = pose ? value : suivi ?? schema['x-defaut'] ?? min
  const [saisie, setSaisie] = useState<string | null>(null)
  const borne = (n: number) => Math.round(Math.max(min, Math.min(max, n)))
  const finir = () => { if (saisie !== null && saisie !== '' && Number.isFinite(Number(saisie))) onChange(borne(Number(saisie))); setSaisie(null) }
  return (
    <div className={`champ reglette${pose || !facultatif ? '' : ' reglette--suit'}`} data-path={path}>
      <div className="reglette__tete">
        <label htmlFor={id}>{schema.title}</label>
        {facultatif && pose && <Revenir quoi={schema.title ?? ''} onClick={() => onChange(null)} />}
      </div>
      <div className="reglette__ligne">
        <input id={id} type="range" min={min} max={max} step={1} value={v} onChange={(e) => onChange(Number(e.target.value))} aria-valuetext={`${v} ${unite === '%' ? 'pour cent' : 'pixels'}${pose || !facultatif ? '' : ', comme le site'}`} />
        <span className="reglette__valeur">
          <input type="text" inputMode="numeric" aria-label={`${schema.title}, valeur exacte`} value={saisie ?? String(v)} onChange={(e) => setSaisie(e.target.value.replace(/\D/g, '').slice(0, 4))} onBlur={finir}
            onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); finir() } }} />
          <span aria-hidden="true">{unite}</span>
        </span>
      </div>
    </div>
  )
}

export function Segments({ nom, path, schema, value, onChange, facultatif }: Props) {
  const id = useId()
  const pose = typeof value === 'string' && value !== ''
  const choisi = pose ? value : facultatif ? '' : schema.enum![0]
  return (
    <fieldset className="champ segments" data-path={path}>
      <legend>{schema.title}{facultatif && pose && <Revenir quoi={schema.title ?? ''} onClick={() => onChange(null)} />}</legend>
      <div className="segments__choix" data-n={schema.enum!.length}>
        {schema.enum!.map((o) => (
          <label key={o} className="segment">
            <input type="radio" className="sr-only" name={`${id}-${nom}`} checked={choisi === o} onChange={() => onChange(o)} />
            <Dessin nom={nom} valeur={o} />
            <span>{schema['x-enumLabels']?.[o] ?? o}</span>
          </label>
        ))}
      </div>
    </fieldset>
  )
}

function Ecriture({ nom, path, schema, value, onChange }: Props) {
  const id = useId()
  return (
    <fieldset className="champ segments" data-path={path}>
      <legend>{schema.title}</legend>
      <div className="ecritures">
        {schema.enum!.map((o) => {
          const [titre, reste] = (schema['x-enumLabels']?.[o] ?? o).split(', ')
          return (
            <label key={o} className="ecriture">
              <input type="radio" className="sr-only" name={`${id}-${nom}`} checked={value === o} onChange={() => onChange(o)} />
              <span className="ecriture__essai" style={{ fontFamily: ECRITURES[o], fontWeight: nom === 'titres' ? 650 : 400 }}>{titre}</span>
              {reste && <small>{reste}</small>}
            </label>
          )
        })}
      </div>
    </fieldset>
  )
}

// Couleur : la palette du site d'abord, puis n'importe laquelle, puis le code pour qui l'a déjà.
export function Couleur({ path, schema, value, onChange, facultatif }: Props) {
  const id = useId()
  const design = useContext(DesignContext)
  const v = typeof value === 'string' && HEX.test(value) ? value : ''
  const [saisie, setSaisie] = useState<string | null>(null)
  const finir = () => {
    const c = saisie === null ? '' : saisie.trim().startsWith('#') ? saisie.trim() : `#${saisie.trim()}`
    if (HEX.test(c)) onChange(c.toUpperCase())
    setSaisie(null)
  }
  const palette = facultatif && design ? [...new Set([design.couleurs.fond, design.couleurs.surface, design.couleurs.accent, design.couleurs.texte].map((c) => c.toUpperCase()))] : []
  return (
    <div className="champ" data-path={path}>
      <div className="teinte">
        <input id={id} type="color" value={v || '#ffffff'} onChange={(e) => onChange(e.target.value.toUpperCase())} className={v ? '' : 'teinte--vide'} aria-describedby={schema.description ? `${id}-aide` : undefined} />
        <span className="teinte__nom"><label htmlFor={id}>{schema.title}</label>{schema.description && <small id={`${id}-aide`}>{schema.description}</small>}</span>
        <input type="text" className="teinte__code" aria-label={`${schema.title}, code couleur`} value={saisie ?? v} placeholder="auto" maxLength={7} onChange={(e) => setSaisie(e.target.value)} onBlur={finir} onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); finir() } }} />
      </div>
      {palette.length > 0 && (
        <div className="teinte__palette" role="group" aria-label={`${schema.title} : couleurs du site`}>
          {palette.map((c) => <button key={c} type="button" style={{ background: c }} aria-label={c} aria-pressed={v.toUpperCase() === c} onClick={() => onChange(c)} />)}
          {v && <button type="button" className="revenir" onClick={() => onChange('')}>Automatique</button>}
        </div>
      )}
    </div>
  )
}

export function Groupe({ titre, aide, children }: { titre: string; aide?: string; children: ReactNode }) {
  return <fieldset className="groupe"><legend>{titre}</legend>{aide && <p className="champ__aide">{aide}</p>}{children}</fieldset>
}

const L = (y: number, x: number, w: number) => <path key={`${y}${x}`} d={`M${x} ${y}h${w}`} />
const boite = (x: number, w: number, rond = 0) => <rect x={x} y={5} width={w} height={14} rx={rond} />
// Petits dessins : on choisit une forme en la voyant, pas en lisant un mot de métier.
const DESSINS: Record<string, Record<string, ReactNode>> = {
  alignement: { gauche: <>{L(7, 5, 18)}{L(12, 5, 12)}{L(17, 5, 16)}</>, centre: <>{L(7, 9, 18)}{L(12, 12, 12)}{L(17, 10, 16)}</>, droite: <>{L(7, 13, 18)}{L(12, 19, 12)}{L(17, 15, 16)}</> },
  largeur: { etroite: <>{boite(2, 32)}{L(12, 13, 10)}</>, normale: <>{boite(2, 32)}{L(12, 9, 18)}</>, large: <>{boite(2, 32)}{L(12, 5, 26)}</> },
  cadre: { bande: <rect x="0" y="6" width="36" height="12" className="plein" />, boite: <rect x="6" y="5" width="24" height="14" rx="3" className="plein" /> },
  ombre: { aucune: boite(9, 18, 2), legere: <><rect x="10.500" y="7.500" width="18" height="13" rx="2" className="ombre" />{boite(9, 18, 2)}</>, marquee: <><rect x="12.500" y="10" width="19" height="13" rx="2" className="ombre" />{boite(9, 18, 2)}</> },
  forme: { plein: <rect x="5" y="7" width="26" height="10" rx="2" className="plein" />, contour: <rect x="5" y="7" width="26" height="10" rx="2" />, souligne: <>{L(12, 10, 16)}{L(16.5, 9, 18)}</> },
  taille: { petite: <rect x="11" y="9" width="14" height="6" rx="1.500" className="plein" />, normale: <rect x="8" y="7.500" width="20" height="9" rx="2" className="plein" />, grande: <rect x="4" y="5.500" width="28" height="13" rx="2.500" className="plein" /> },
  trait: { plein: L(12, 4, 28), tirets: <path d="M4 12h28" strokeDasharray="6 4" />, points: <path d="M5 12h28" strokeDasharray=".1 5" strokeWidth="3" /> },
  cote: { tour: boite(6, 24), haut: <>{L(5, 6, 24)}<rect x="6" y="5" width="24" height="14" className="fantome" /></>, bas: <>{L(19, 6, 24)}<rect x="6" y="5" width="24" height="14" className="fantome" /></>, 'haut-bas': <>{L(5, 6, 24)}{L(19, 6, 24)}<rect x="6" y="5" width="24" height="14" className="fantome" /></> },
  interligne: { serre: <>{L(8, 7, 22)}{L(12, 7, 22)}{L(16, 7, 22)}</>, normal: <>{L(6.5, 7, 22)}{L(12, 7, 22)}{L(17.5, 7, 22)}</>, aere: <>{L(4.5, 7, 22)}{L(12, 7, 22)}{L(19.5, 7, 22)}</> },
  placement: { gauche: <>{boite(2, 32)}{L(12, 5, 7)}{L(12, 21, 10)}</>, centre: <>{boite(2, 32)}{L(10, 14, 8)}{L(15, 10, 16)}</> },
}
function Dessin({ nom, valeur }: { nom: string; valeur: string }) {
  const d = DESSINS[nom]?.[valeur]
  return d ? <svg viewBox="0 0 36 24" aria-hidden="true" className="dessin">{d}</svg> : null
}

export const IconeGroupe = { couleurs: 'palette', textes: 'textes', formes: 'photo', boutons: 'bouton', page: 'vitrine' } as const

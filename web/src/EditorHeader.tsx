import { useEffect, useRef, useState, type ReactNode } from 'react'
import type { ManifestPage } from './api'
import { DESIGN_PAGE } from './design'
import { Icone, Marque } from './icones'
import type { SaveState } from './usePage'

export const GLOBAL_PAGE = 'global'
export const GLOBAL_LABEL = 'Infos du site'

const PARIS = 'Europe/Paris' // heure du commerce, quel que soit le fuseau de l'ordinateur
const hm = new Intl.DateTimeFormat('fr-FR', { hour: 'numeric', minute: '2-digit', timeZone: PARIS })
const day = new Intl.DateTimeFormat('fr-FR', { day: 'numeric', month: 'long', timeZone: PARIS })
const ymd = new Intl.DateTimeFormat('en-CA', { timeZone: PARIS })

// « 14 h 32 », à l'heure de Paris.
export function time(d: Date): string {
  const parts = hm.formatToParts(d)
  const get = (t: string) => parts.find((p) => p.type === t)?.value ?? ''
  return `${Number(get('hour'))} h ${get('minute')}`
}

// Depuis quand c'est en ligne : l'heure si c'est aujourd'hui (à Paris), sinon le jour.
export function since(d: Date, now = new Date()): string {
  return ymd.format(d) === ymd.format(now) ? `depuis ${time(d)}` : `depuis le ${day.format(d)}`
}

export const plural = (n: number, word: string) => `${n} ${word}${n > 1 ? 's' : ''}`

// prive : site pas encore en ligne, on parle d'enregistrement et non de mise en ligne.
type StateProps = { changes: number; save: SaveState; lastSave?: Date; prive?: boolean }

// État d'enregistrement, lu avec le bouton Enregistrer posé juste après. La fin des phrases longues se cache sous 1280 px.
export function SaveStatus({ changes, save, lastSave, prive }: StateProps) {
  let mod = 'propre'
  let body: ReactNode = (
    <><Icone nom="coche" /><span>{prive ? 'Tout est enregistré' : 'Tout est en ligne'}{lastSave && <span className="etat__long"> {since(lastSave)}</span>}</span></>
  )
  if (save.kind === 'saving') {
    mod = 'enregistrement'
    body = <span>{prive ? 'Enregistrement…' : 'Mise en ligne…'}</span>
  } else if (save.kind === 'error') {
    mod = 'erreur'
    body = <><Icone nom="alerte" /><span>Pas enregistré</span></>
  } else if (changes > 0) {
    mod = 'modifie'
    body = <span>{plural(changes, 'modification')}<span className="etat__long"> {prive ? 'à enregistrer' : 'pas encore en ligne'}</span></span>
  } else if (save.kind === 'ok') {
    mod = 'succes'
    body = <><Icone nom="coche" /><span>{prive ? 'Enregistré' : 'En ligne'} à {time(save.at)}</span></>
  }
  return <p className={`etat etat--${mod}`} role="status">{body}</p>
}

type SaveProps = StateProps & { canEdit: boolean; onSave: () => void }

// La seule touche jaune de l'écran. Rien à enregistrer : « Enregistré », en creux (aria-disabled, reste lisible au clavier).
export function SaveButton({ changes, save, canEdit, onSave, prive }: SaveProps) {
  const saving = save.kind === 'saving'
  const idle = !canEdit || changes === 0 || saving
  const stamp = save.kind === 'ok' && changes === 0
  return (
    <button type="button" className={`enregistrer${stamp ? ' is-tampon' : ''}`} aria-disabled={idle}
      aria-keyshortcuts="Control+S Meta+S" onClick={() => { if (!idle) onSave() }}>
      {idle ? <><Icone nom="coche" />{saving ? (prive ? 'Enregistrement…' : 'Mise en ligne…') : 'Enregistré'}</>
        : <>Enregistrer<span className="enregistrer__nombre" aria-hidden="true">{changes}</span></>}
    </button>
  )
}

type HistoryProps = { canUndo: boolean; canRedo: boolean; onUndo: () => void; onRedo: () => void }

export function UndoRedo({ canUndo, canRedo, onUndo, onRedo }: HistoryProps) {
  return (
    <div className="historique-edition" role="group" aria-label="Historique des modifications">
      <button type="button" className="bouton-sombre" aria-label="Annuler la dernière modification" title="Annuler la dernière modification"
        aria-disabled={!canUndo} onClick={() => { if (canUndo) onUndo() }}><Icone nom="annuler" /></button>
      <button type="button" className="bouton-sombre" aria-label="Rétablir la modification" title="Rétablir la modification"
        aria-disabled={!canRedo} onClick={() => { if (canRedo) onRedo() }}><Icone nom="annuler" style={{ transform: 'scaleX(-1)' }} /></button>
    </div>
  )
}

type Props = StateProps & HistoryProps & {
  pages: ManifestPage[]
  siteName?: string // nom du client (configuration du panel)
  current: string | null
  email: string
  canEdit: boolean
  narrow: boolean // écran < 900 px : état, annuler/rétablir et Enregistrer passent dans le pied
  onPage: (id: string) => void
  onSave: () => void
  onCancel: () => void
  onHistory: () => void
  onLogout: () => void
  siteUrl?: string
  onPages?: () => void // site en blocs, pour qui le gère
  onCle?: () => void
  onSites?: () => void // comptes qui ont plusieurs sites
  children?: ReactNode // réglages d'aperçu, placés avant les actions
}

export function EditorHeader(p: Props) {
  const hasGlobal = p.pages.some((pg) => pg.id === GLOBAL_PAGE)
  const catalogue = p.pages.find((pg) => pg.catalogue)
  const design = p.pages.some((pg) => pg.id === DESIGN_PAGE)
  const onDesign = p.current === DESIGN_PAGE
  const choices = p.pages.filter((pg) => pg.id !== GLOBAL_PAGE && pg.id !== DESIGN_PAGE && !pg.catalogue)
  const onCatalogue = catalogue !== undefined && p.current === catalogue.id
  const canCancel = p.canEdit && p.changes > 0 && p.save.kind !== 'saving'

  return (
    <header className="entete">
      <div className="entete__site">
        {p.narrow ? <span className="marque-tuile"><Marque court /></span> : <Marque />}
        {p.siteName && !p.narrow && <span className="entete__client" title={p.siteName}>{p.siteName}</span>}
      </div>
      <div className="entete__page">
        <label htmlFor="choix-page">Page</label>
        <select id="choix-page" className="select-sombre" value={onCatalogue || onDesign ? '' : p.current ?? ''} onChange={(e) => e.target.value && p.onPage(e.target.value)}>
          {(p.current === null || onCatalogue || onDesign) && <option value="">{onDesign ? 'Choisir' : '— Choisir —'}</option>}
          {choices.map((pg) => <option key={pg.id} value={pg.id}>{pg.label}</option>)}
          {hasGlobal && <option value={GLOBAL_PAGE}>{GLOBAL_LABEL}</option>}
        </select>
        {catalogue && (
          <button type="button" className="bouton-sombre bouton-sombre--cadre entete__produits" aria-pressed={onCatalogue}
            title={catalogue.label} onClick={() => p.onPage(catalogue.id)}>
            <Icone nom="etiquette" /><span>{catalogue.label}</span>
          </button>
        )}
        {p.onPages && !catalogue && (
          <button type="button" className="bouton-sombre bouton-sombre--cadre entete__produits" title="Gérer les pages" onClick={p.onPages}><Icone nom="pages" /><span>Pages</span></button>
        )}
        {design && <button type="button" className="bouton-sombre bouton-sombre--cadre entete__produits" title="Design du site" aria-pressed={onDesign} onClick={() => p.onPage(DESIGN_PAGE)}><Icone nom="palette" /><span>Design</span></button>}
      </div>
      <div className="entete__droite">
        {!p.narrow && (
          <>
            {p.children}
            <UndoRedo canUndo={p.canUndo} canRedo={p.canRedo} onUndo={p.onUndo} onRedo={p.onRedo} />
            <SaveStatus changes={p.changes} save={p.save} lastSave={p.lastSave} prive={p.prive} />
            <SaveButton changes={p.changes} save={p.save} canEdit={p.canEdit} onSave={p.onSave} prive={p.prive} />
          </>
        )}
        <Menu email={p.email} siteUrl={p.siteUrl} hasGlobal={hasGlobal} canCancel={canCancel}
          onGlobal={() => p.onPage(GLOBAL_PAGE)} onHistory={p.onHistory} onLogout={p.onLogout} onCancel={p.onCancel} onSites={p.onSites} onCle={p.onCle} />
      </div>
    </header>
  )
}

type MenuProps = {
  email: string
  siteUrl?: string
  hasGlobal: boolean
  canCancel: boolean
  onGlobal: () => void
  onHistory: () => void
  onLogout: () => void
  onCancel: () => void
  onSites?: () => void
  onCle?: () => void
}

// Bouton de divulgation (pas de role="menu") : Échap ferme et rend le focus au bouton.
function Menu({ email, siteUrl, hasGlobal, canCancel, onGlobal, onHistory, onLogout, onCancel, onSites, onCle }: MenuProps) {
  const [open, setOpen] = useState(false)
  const button = useRef<HTMLButtonElement>(null)
  const root = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return
      setOpen(false)
      button.current?.focus()
    }
    const onClick = (e: MouseEvent) => { if (!root.current?.contains(e.target as Node)) setOpen(false) }
    document.addEventListener('keydown', onKey)
    document.addEventListener('mousedown', onClick)
    return () => {
      document.removeEventListener('keydown', onKey)
      document.removeEventListener('mousedown', onClick)
    }
  }, [open])

  const pick = (fn: () => void) => () => { setOpen(false); fn() }

  return (
    <div className="menu" ref={root}>
      <button type="button" ref={button} className="bouton-sombre bouton-sombre--cadre" aria-expanded={open} aria-controls="menu-liste" title="Menu" onClick={() => setOpen(!open)}>
        <Icone nom="menu" /><span className="menu__texte">Menu</span>
      </button>
      <ul id="menu-liste" className="menu__liste" hidden={!open}>
        <li className="menu__compte">Connecté avec<strong>{email}</strong></li>
        {onSites && <li><button type="button" onClick={pick(onSites)}><Icone nom="retour" />Vos sites</button></li>}
        {hasGlobal && <li><button type="button" onClick={pick(onGlobal)}><Icone nom="infos" />{GLOBAL_LABEL}</button></li>}
        <li><button type="button" onClick={pick(onHistory)}><Icone nom="historique" />Versions enregistrées</button></li>
        {siteUrl && <li><a href={siteUrl} target="_blank" rel="noreferrer"><Icone nom="dehors" />Voir le site en ligne<span className="sr-only"> (nouvel onglet)</span></a></li>}
        {canCancel && <li><button type="button" onClick={pick(onCancel)}><Icone nom="annuler" />Tout annuler depuis le dernier enregistrement</button></li>}
        <li className="menu__sep" aria-hidden="true" />
        {onCle && <li><button type="button" onClick={pick(onCle)}><Icone nom="cle" />Changer ma clé</button></li>}
        <li><button type="button" onClick={pick(onLogout)}><Icone nom="sortir" />Se déconnecter</button></li>
      </ul>
    </div>
  )
}

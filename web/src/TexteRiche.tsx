import { useContext, useEffect, useId, useLayoutEffect, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { DesignContext } from './design'
import { LIEN_OK, normaliserLien, PagesDuSite } from './champs'
import { Icone } from './icones'
import { appliquer, effacer, etat, HEX, longueur, mot, ranger, remplacer, versParagraphes, versValeur, type Attribut, type Attributs, type Morceau, type Paragraphe } from './riche'
import { counterText, type Schema } from './schema'

type Props = { label: string; path?: string; schema: Schema; value: unknown; onChange: (v: unknown) => void }

const BLOCS = new Set(['P', 'DIV', 'LI', 'H1', 'H2', 'H3', 'BLOCKQUOTE'])

// Un <br> en fin de paragraphe ne sert qu'à lui donner de la hauteur : ce n'est pas un retour à la ligne.
function finDeParagraphe(br: Node): boolean {
  for (let n: Node | null = br; n && !(n instanceof Element && BLOCS.has(n.tagName)); n = n.parentNode) if (n.nextSibling) return false
  return true
}

// ——— L'écran vers le contenu : seuls le texte et nos propres repères (data-…) sont lus, jamais un style collé ———
function lire(racine: HTMLElement): Paragraphe[] {
  const out: Paragraphe[] = []
  let p: Paragraphe | null = null
  const visiter = (n: Node, a: Attributs) => {
    if (n.nodeType === Node.TEXT_NODE) {
      const t = (n.nodeValue ?? '').replace(/\u200b/g, '').replace(/\u00a0/g, ' ')
      if (t) (p ??= []).push({ ...a, texte: t })
      return
    }
    if (!(n instanceof n.ownerDocument!.defaultView!.HTMLElement)) return
    if (n.tagName === 'BR') { if (!finDeParagraphe(n)) (p ??= []).push({ ...a, texte: '\n' }); return }
    if (BLOCS.has(n.tagName) && n !== racine) {
      if (p) out.push(p)
      p = []
      n.childNodes.forEach((c) => visiter(c, a))
      out.push(p ?? [])
      p = null
      return
    }
    const s = n.dataset.m ? (JSON.parse(n.dataset.m) as Attributs) : {}
    n.childNodes.forEach((c) => visiter(c, { ...a, ...s }))
  }
  racine.childNodes.forEach((c) => visiter(c, {}))
  if (p) out.push(p)
  return out.length ? out.map(ranger) : [[]]
}

function dessiner(racine: HTMLElement, l: Paragraphe[], couleurs: { accent: string; doux: string }) {
  racine.replaceChildren(...l.map((p) => {
    const e = document.createElement('p')
    for (const m of p) e.append(morceau(m, couleurs))
    if (p.length === 0 || p[p.length - 1].texte.endsWith('\n')) e.append(document.createElement('br'))
    return e
  }))
}

function morceau({ texte, ...a }: Morceau, couleurs: { accent: string; doux: string }): Node {
  const noeuds = texte.split('\n').flatMap((t, i): Node[] => [...(i ? [document.createElement('br')] : []), ...(t ? [document.createTextNode(t)] : [])])
  if (Object.keys(a).length === 0) { const f = document.createDocumentFragment(); f.append(...noeuds); return f }
  const s = document.createElement('span')
  s.dataset.m = JSON.stringify(a)
  s.className = [a.gras && 'r-gras', a.italique && 'r-italique', (a.souligne || a.lien) && 'r-souligne', a.barre && 'r-barre', a.taille && `r-${a.taille}`].filter(Boolean).join(' ')
  if (a.couleur) s.style.color = a.couleur === 'accent' ? couleurs.accent : a.couleur === 'doux' ? couleurs.doux : a.couleur
  s.append(...noeuds)
  return s
}

// ——— Position du curseur, comptée en caractères (un par paragraphe) ———
function position(racine: HTMLElement, noeud: Node, decalage: number): number {
  let n = 0, blocs = 0, trouve = false
  const visiter = (e: Node) => {
    if (e !== racine && e instanceof Element && BLOCS.has(e.tagName) && blocs++ > 0) n++
    if (e.nodeType === Node.TEXT_NODE) {
      if (e === noeud) { n += decalage; trouve = true } else n += e.nodeValue!.length
      return
    }
    if (e.nodeName === 'BR' && !finDeParagraphe(e)) n++
    const enfants = [...e.childNodes]
    for (const [i, c] of enfants.entries()) {
      if (e === noeud && i === decalage) {
        if (e === racine && i > 0) n++ // entre deux paragraphes : début du suivant
        trouve = true
      }
      if (!trouve) visiter(c)
      if (trouve) return
    }
    if (e === noeud) trouve = true
  }
  visiter(racine)
  return n
}

function selection(racine: HTMLElement): [number, number] | null {
  const s = window.getSelection()
  if (!s || s.rangeCount === 0 || !racine.contains(s.anchorNode) || !racine.contains(s.focusNode)) return null
  const r = s.getRangeAt(0)
  return [position(racine, r.startContainer, r.startOffset), position(racine, r.endContainer, r.endOffset)]
}

function point(racine: HTMLElement, place: number): [Node, number] {
  let reste = place
  const ps = [...racine.children]
  for (const [i, p] of ps.entries()) {
    const pas = document.createTreeWalker(p, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT)
    for (let n = pas.nextNode(); n; n = pas.nextNode()) {
      if (n.nodeType === Node.TEXT_NODE) {
        const l = n.nodeValue!.length
        if (reste <= l) return [n, reste]
        reste -= l
      } else if (n.nodeName === 'BR' && !finDeParagraphe(n)) {
        if (reste === 0) return [n.parentNode!, [...n.parentNode!.childNodes].indexOf(n as ChildNode)]
        reste--
      }
    }
    if (reste === 0 || i === ps.length - 1) return [p, p.lastChild?.nodeName === 'BR' ? p.childNodes.length - 1 : p.childNodes.length]
    reste--
  }
  return [racine, 0]
}

function selectionner(racine: HTMLElement, [a, b]: [number, number]) {
  const s = window.getSelection()
  if (!s) return
  const r = document.createRange()
  r.setStart(...point(racine, a))
  r.setEnd(...point(racine, b))
  s.removeAllRanges()
  s.addRange(r)
}

const TAILLES = { petit: 'Petit', '': 'Normal', grand: 'Grand', 'tres-grand': 'Très grand' }
const RACCOURCIS: Record<string, Attribut> = { b: 'gras', i: 'italique', u: 'souligne' }

/** Champ de texte avec sa petite barre d'outils. `riche-ligne` : un titre, sans retour à la ligne. */
export function TexteRiche({ label, path, schema, value, onChange }: Props) {
  const id = useId()
  const ligne = schema['x-widget'] === 'riche-ligne'
  const max = schema.maxLength
  const design = useContext(DesignContext)
  const couleurs = { accent: design?.couleurs.accent ?? '#1F5A41', doux: design?.couleurs.doux ?? '#4A574F' }
  const zone = useRef<HTMLDivElement>(null)
  const emis = useRef<unknown>(undefined) // dernière valeur envoyée : la zone montre déjà ce texte
  const sel = useRef<[number, number]>([0, 0])
  const l = useRef<Paragraphe[]>([[]])
  const [actif, setActif] = useState<Attributs>({})
  const [ouvert, setOuvert] = useState<'couleur' | 'lien' | null>(null)
  const compose = useRef(false)
  const attente = useRef<Attributs>({}) // allure choisie avant de taper

  useLayoutEffect(() => {
    if (value === emis.current && zone.current?.firstChild) return
    emis.current = value
    l.current = versParagraphes(value ?? '')
    dessiner(zone.current!, l.current, couleurs)
  }, [value])

  useEffect(() => {
    const z = zone.current!
    const refuser = (e: InputEvent) => { if (/^(format|history)/.test(e.inputType)) e.preventDefault() }
    z.addEventListener('beforeinput', refuser)
    return () => z.removeEventListener('beforeinput', refuser)
  }, [])

  useEffect(() => {
    const suivre = () => {
      const s = zone.current && selection(zone.current)
      if (!s) return
      if (s.join() !== sel.current.join()) attente.current = {}
      sel.current = s
      setActif(etat(l.current, ...s))
    }
    document.addEventListener('selectionchange', suivre)
    return () => document.removeEventListener('selectionchange', suivre)
  }, [])

  const emettre = (n: Paragraphe[]) => {
    l.current = n
    const v = versValeur(n)
    emis.current = v
    onChange(v)
  }
  const poser = (n: Paragraphe[], s: [number, number]) => {
    emettre(n)
    dessiner(zone.current!, n, couleurs)
    zone.current!.focus({ preventScroll: true })
    selectionner(zone.current!, s)
    sel.current = s
    attente.current = {}
    setActif(etat(n, ...s))
  }
  // La sélection ; sans elle, le mot où se trouve le curseur.
  const portee = (): [number, number] => {
    if (document.activeElement === zone.current) sel.current = selection(zone.current!) ?? sel.current
    if (sel.current[0] !== sel.current[1]) return sel.current
    const m = mot(l.current, sel.current[0])
    return m[0] < sel.current[0] && sel.current[0] < m[1] ? m : sel.current
  }
  const regler = (cle: Attribut, val: string | true | undefined) => {
    const s = portee()
    if (s[0] !== s[1]) return poser(appliquer(l.current, ...s, cle, val), sel.current)
    // Curseur seul, hors d'un mot : l'allure vaut pour ce qui va être tapé.
    attente.current = { ...attente.current, [cle]: val }
    zone.current!.focus({ preventScroll: true })
    selectionner(zone.current!, s)
    setActif((a) => ({ ...a, [cle]: val }))
  }
  const basculer = (cle: 'gras' | 'italique' | 'souligne' | 'barre') => {
    const s = portee()
    regler(cle, { ...etat(l.current, ...s), ...(s[0] === s[1] ? attente.current : {}) }[cle] ? undefined : true)
  }

  function saisie() {
    if (compose.current) return
    const n = lire(zone.current!)
    if (ligne && n.length > 1) return poser([n.flatMap((p, i) => [...(i ? [{ texte: ' ' }] : []), ...p])], sel.current)
    if (max && longueur(n) > max && longueur(n) > longueur(l.current)) return poser(l.current, [Math.min(sel.current[0], longueur(l.current)), Math.min(sel.current[1], longueur(l.current))])
    const s = selection(zone.current!), choix = Object.entries(attente.current) as [Attribut, string | true | undefined][]
    if (s && choix.length && longueur(n) > longueur(l.current)) return poser(choix.reduce((x, [k, v]) => appliquer(x, s[1] - longueur(n) + longueur(l.current), s[1], k, v), n), s)
    emettre(n)
  }
  function clavier(e: KeyboardEvent) {
    const cle = (e.ctrlKey || e.metaKey) && !e.altKey ? RACCOURCIS[e.key.toLowerCase()] : undefined
    if (cle) { e.preventDefault(); basculer(cle as 'gras') }
    if (e.key === 'Enter' && ligne) e.preventDefault()
    // L'annulation du navigateur ignore nos mises en forme : c'est celle de l'éditeur qui sert.
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'z') { e.preventDefault(); window.dispatchEvent(new Event(e.shiftKey ? 'editeur:retablir' : 'editeur:annuler')) }
  }
  function coller(t: string) {
    const n = remplacer(l.current, ...sel.current, max ? t.slice(0, Math.max(0, max - longueur(l.current) + sel.current[1] - sel.current[0])) : t, ligne)
    poser(n.l, [n.place, n.place])
  }

  const vide = l.current.every((p) => p.length === 0)
  const compteur = counterText(longueur(l.current), max)
  const aide = [schema.description && `${id}-aide`, compteur && `${id}-compteur`].filter(Boolean).join(' ') || undefined
  const outil = (nom: string, cle: 'gras' | 'italique' | 'souligne' | 'barre', signe: ReactNode) => (
    <button type="button" className="riche__outil" title={nom} aria-label={nom} aria-pressed={Boolean(actif[cle])} onMouseDown={(e) => e.preventDefault()} onClick={() => basculer(cle)}>{signe}</button>
  )

  return (
    <div className="champ" data-path={path}>
      <span id={id} className="champ__libelle" onClick={() => zone.current?.focus()}>{label}</span>
      <div className="riche">
        <div className="riche__outils" role="toolbar" aria-label={`Mise en forme : ${label}`}>
          {outil('Gras', 'gras', <b>G</b>)}
          {outil('Italique', 'italique', <i>I</i>)}
          {outil('Souligné', 'souligne', <u>S</u>)}
          <select className="riche__taille" aria-label="Taille" value={actif.taille ?? ''} onChange={(e) => regler('taille', e.target.value || undefined)}>
            {Object.entries(TAILLES).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
          </select>
          <button type="button" className="riche__outil" title="Couleur du texte" aria-label="Couleur du texte" aria-expanded={ouvert === 'couleur'} onMouseDown={(e) => e.preventDefault()} onClick={() => setOuvert(ouvert === 'couleur' ? null : 'couleur')}>
            <span className="riche__a" style={{ borderColor: actif.couleur === 'accent' ? couleurs.accent : actif.couleur === 'doux' ? couleurs.doux : actif.couleur ?? 'currentColor' }}>A</span>
          </button>
          <button type="button" className="riche__outil" title="Lien" aria-label="Lien" aria-pressed={Boolean(actif.lien)} aria-expanded={ouvert === 'lien'} onMouseDown={(e) => e.preventDefault()} onClick={() => setOuvert(ouvert === 'lien' ? null : 'lien')}><Icone nom="lien" /></button>
          <button type="button" className="riche__outil riche__effacer" title="Retirer la mise en forme" aria-label="Retirer la mise en forme" onMouseDown={(e) => e.preventDefault()} onClick={() => { const s = portee(); poser(effacer(l.current, ...s), s) }}><Icone nom="gomme" /></button>
        </div>
        {ouvert === 'couleur' && (
          <div className="riche__volet" role="group" aria-label="Couleur du texte">
            <Pastille nom="Normale" couleur={design?.couleurs.texte ?? '#15211D'} choisi={!actif.couleur} onClick={() => regler('couleur', undefined)} />
            <Pastille nom="Principale" couleur={couleurs.accent} choisi={actif.couleur === 'accent'} onClick={() => regler('couleur', 'accent')} />
            <Pastille nom="Discrète" couleur={couleurs.doux} choisi={actif.couleur === 'doux'} onClick={() => regler('couleur', 'doux')} />
            <label className="pastille"><input type="color" value={actif.couleur && HEX.test(actif.couleur) ? actif.couleur : '#b3261e'} onChange={(e) => regler('couleur', e.target.value)} /><span>Autre</span></label>
          </div>
        )}
        {ouvert === 'lien' && <VoletLien key={sel.current.join()} lien={actif.lien ?? ''} onOk={(v) => { regler('lien', v || undefined); setOuvert(null) }} />}
        <div ref={zone} className={`riche__zone${ligne ? ' riche__zone--ligne' : ''}${vide ? ' riche__zone--vide' : ''}`} contentEditable suppressContentEditableWarning
          role="textbox" aria-multiline={!ligne} aria-labelledby={id} aria-describedby={aide} spellCheck tabIndex={0}
          onInput={saisie} onKeyDown={clavier} onCompositionStart={() => { compose.current = true }} onCompositionEnd={() => { compose.current = false; saisie() }}
          
          onPaste={(e) => { e.preventDefault(); coller(e.clipboardData.getData('text/plain')) }} onDrop={(e) => e.preventDefault()} />
      </div>
      {schema.description && <p id={`${id}-aide`} className="champ__aide">{schema.description}</p>}
      {compteur && <p id={`${id}-compteur`} className={`compteur${compteur.full ? ' compteur--limite' : ''}`} aria-live="polite">{compteur.text}</p>}
    </div>
  )
}

function Pastille({ nom, couleur, choisi, onClick }: { nom: string; couleur: string; choisi: boolean; onClick: () => void }) {
  return (
    <button type="button" className="pastille" aria-pressed={choisi} onMouseDown={(e) => e.preventDefault()} onClick={onClick}>
      <i style={{ background: couleur }} /><span>{nom}</span>
    </button>
  )
}

function VoletLien({ lien, onOk }: { lien: string; onOk: (v: string) => void }) {
  const [v, setV] = useState(lien)
  const id = useId()
  const pages = useContext(PagesDuSite).filter((p) => p.url)
  const faux = !LIEN_OK.test(normaliserLien(v))
  return (
    <div className="riche__volet riche__volet--lien">
      <label htmlFor={id}>Adresse du lien</label>
      <input id={id} type="text" inputMode="url" value={v} maxLength={300} list={`${id}-pages`} placeholder="exemple.fr, un numéro ou une page" aria-invalid={faux || undefined}
        onChange={(e) => setV(e.target.value)} onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); if (!faux) onOk(normaliserLien(v)) } }} />
      <datalist id={`${id}-pages`}>{pages.map((p) => <option key={p.id} value={p.url}>{p.label}</option>)}</datalist>
      <div className="groupe__actions">
        <button type="button" className="bouton-plein" disabled={faux || !v.trim()} onClick={() => onOk(normaliserLien(v))}>Mettre le lien</button>
        {lien && <button type="button" className="bouton-clair" onClick={() => onOk('')}>Retirer</button>}
      </div>
    </div>
  )
}

import { useContext, useId } from 'react'
import { ChampDesign, Couleur, Groupe, Reglette, Revenir, Segments } from './Controles'
import { contraste, DesignContext, fondDe, LISIBLE, rendreLisible, type Couleurs } from './design'
import { HEX } from './riche'
import type { Schema } from './schema'
import { Lisibilite } from './DesignEditor'
import { Icone } from './icones'

type Objet = Record<string, unknown>
type Props = { path: string; schema: Schema; type: string; value: unknown; onChange: (v: Objet | undefined) => void }

const SECOURS: Couleurs = { fond: '#FFFFFF', surface: '#EEEEEE', texte: '#15211D', doux: '#43534C', accent: '#1F5A41', trait: '#CCCCCC' }
const vide = (v: unknown): boolean => v === null || v === undefined || v === '' || (typeof v === 'object' && Object.values(v as Objet).every(vide))
/** Ne garde que ce qui est réglé : un bloc remis comme le site n'a plus de clé « apparence ». */
export function alleger(v: Objet): Objet | undefined {
  const out = Object.fromEntries(Object.entries(v).flatMap(([k, x]): [string, unknown][] => (vide(x) ? [] : [[k, typeof x === 'object' ? alleger(x as Objet) : x]])))
  return Object.keys(out).length ? out : undefined
}

// Onglet « Style » d'un bloc. Tout part « comme le site » ; ce qu'on touche se détache, et y revient d'un clic.
export function Apparence({ path, schema, type, value, onChange }: Props) {
  const id = useId()
  const site = useContext(DesignContext)
  const c = site?.couleurs ?? SECOURS
  const a = (value ?? {}) as Objet
  const p = schema.properties ?? {}
  const objet = (k: string) => (a[k] ?? {}) as Objet
  const set = (k: string, v: unknown) => onChange(alleger({ ...a, [k]: v }))
  const dans = (k: string, j: string, v: unknown) => set(k, { ...objet(k), [j]: v })
  const champ = (k: string) => <ChampDesign key={k} nom={k} path={`${path}.${k}`} schema={p[k]} value={a[k]} facultatif onChange={(v) => set(k, v)} />
  const reglette = (k: string, j: string, suivi?: number) => <Reglette key={j} nom={j} path={`${path}.${k}.${j}`} schema={p[k].properties![j]} value={objet(k)[j]} facultatif suivi={suivi} onChange={(v) => dans(k, j, v)} />
  const defaut = type === 'appel' ? 'accent' : 'site'
  const fond = typeof a.fond === 'string' && a.fond ? a.fond : defaut
  const perso = objet('couleurs')
  const hex = (v: unknown, d: string) => (typeof v === 'string' && HEX.test(v) ? v : d)
  const fondPerso = hex(perso.fond, c.fond)
  const bordure = typeof objet('bordure').epaisseur === 'number' && (objet('bordure').epaisseur as number) > 0
  const illisible = fond === 'perso' && HEX.test(String(perso.texte ?? '')) && contraste(String(perso.texte), fondPerso) < LISIBLE

  return (
    <div className="champs">
      <fieldset className="champ segments" data-path={`${path}.fond`}>
        <legend>Fond du bloc{typeof a.fond === 'string' && <Revenir quoi="fond" onClick={() => onChange(alleger({ ...a, fond: null, couleurs: null }))} />}</legend>
        <div className="fonds">
          {p.fond.enum!.map((o) => {
            const v = o === 'perso' ? { fond: fondPerso, texte: hex(perso.texte, fondDe(c, 'site').texte), accent: hex(perso.accent, c.accent) } : fondDe(c, o)
            return (
              <label key={o} className="fond">
                <input type="radio" className="sr-only" name={`${id}-fond`} checked={fond === o} onChange={() => onChange(alleger({ ...a, fond: o === defaut ? null : o, ...(o === 'perso' && vide(a.couleurs) ? { couleurs: { fond: c.surface } } : {}) }))} />
                <span className="fond__essai" style={{ background: v.fond, color: v.texte }}>Aa<i style={{ background: v.accent }} /></span>
                <span>{p.fond['x-enumLabels']?.[o]}</span>
              </label>
            )
          })}
        </div>
      </fieldset>
      {fond === 'perso' && (
        <div className="couleurs">
          {Object.entries(p.couleurs.properties!).map(([j, s]) => <Couleur key={j} nom={j} path={`${path}.couleurs.${j}`} schema={s} value={perso[j]} facultatif onChange={(v) => dans('couleurs', j, v)} />)}
          {illisible && <Lisibilite soucis={[{ quoi: 'Le texte se lit mal sur ce fond.' }]} onCorriger={() => dans('couleurs', 'texte', rendreLisible(String(perso.texte), [fondPerso]))} />}
        </div>
      )}
      {champ('alignement')}
      <Groupe titre="Taille du texte">{reglette('tailles', 'titre')}{reglette('tailles', 'texte')}</Groupe>
      <Groupe titre="Espaces">
        <SchemaEspaces />
        {reglette('interieur', 'haut', site?.page.espace)}{reglette('interieur', 'bas', site?.page.espace)}{reglette('interieur', 'cotes')}
        {reglette('exterieur', 'haut', type === 'appel' ? site?.page.espace : 0)}{reglette('exterieur', 'bas', type === 'appel' ? site?.page.espace : 0)}
      </Groupe>
      <Groupe titre="Cadre et bordure">
        {champ('cadre')}
        {reglette('bordure', 'epaisseur')}
        {bordure && (
          <>
            <Segments nom="cote" path={`${path}.bordure.cote`} schema={p.bordure.properties!.cote} value={objet('bordure').cote ?? 'tour'} onChange={(v) => dans('bordure', 'cote', v)} />
            <Segments nom="trait" path={`${path}.bordure.trait`} schema={p.bordure.properties!.trait} value={objet('bordure').trait ?? 'plein'} onChange={(v) => dans('bordure', 'trait', v)} />
            <Couleur nom="couleur" path={`${path}.bordure.couleur`} schema={p.bordure.properties!.couleur} value={objet('bordure').couleur} facultatif onChange={(v) => dans('bordure', 'couleur', v)} />
          </>
        )}
        {champ('arrondi')}
        {champ('ombre')}
      </Groupe>
      {champ('largeur')}
      {!vide(a) && <button type="button" className="bouton-clair" onClick={() => onChange(undefined)}><Icone nom="annuler" />Tout remettre comme le site</button>}
    </div>
  )
}

// Ce que « à l'intérieur » et « autour » veulent dire, en un dessin.
function SchemaEspaces() {
  return (
    <svg className="schema-espaces" viewBox="0 0 280 92" role="img" aria-label="L’espace autour est hors du fond du bloc, l’espace à l’intérieur est entre le fond et le texte.">
      <rect x="1" y="1" width="278" height="90" rx="6" className="schema-espaces__autour" />
      <rect x="28" y="19" width="224" height="54" rx="4" className="schema-espaces__dedans" />
      <rect x="66" y="37" width="148" height="18" rx="2" className="schema-espaces__texte" />
      <text x="140" y="14">autour</text><text x="140" y="32">à l’intérieur</text><text x="140" y="50">votre texte</text>
    </svg>
  )
}

import { useId, useState, type FormEvent, type ReactNode } from 'react'
import { creerSite, importerSite, type Moi } from './api'
import { ChoixDepot, depotChoisi, type Depot } from './ChoixDepot'
import { ConnexionGitHub } from './ConnexionGitHub'
import { Icone } from './icones'
import { messageOf } from './usePage'

type Props = { moi: Moi; csrf: string; onGitHub: (login: string) => void; onCree: (id: string) => void; onRetour: () => void }
type Origine = 'neuf' | 'reprise'

// Mêmes couleurs que internal/blocs/rendu.go : fond, fond teinté, couleur principale.
const AMBIANCES = [
  ['foret', 'Forêt', '#F7F8F3', '#E8ECE0', '#1F5A41'], ['ardoise', 'Ardoise', '#F5F7F9', '#E3E9EF', '#2B4C7E'], ['brique', 'Brique', '#FFFFFF', '#F6EEEA', '#A63A24'],
  ['prune', 'Prune', '#FBF8FA', '#F0E6EC', '#6E2A55'], ['mer', 'Mer', '#F4F9F9', '#DFECEC', '#0B6370'], ['nuit', 'Nuit', '#15191F', '#20262F', '#F0B44A'],
]
const MAX_VIDES = 10

// Un seul écran, dans l'ordre des décisions : où enregistrer, puis quoi mettre dedans.
export function CreerSite({ moi, csrf, onGitHub, onCree, onRetour }: Props) {
  const id = useId()
  const [mode, setMode] = useState<'fichiers' | 'github'>('fichiers')
  const [origine, setOrigine] = useState<Origine>('neuf')
  const [nom, setNom] = useState('')
  const [theme, setTheme] = useState('foret')
  const [coches, setCoches] = useState<string[]>(() => (moi.modeles ?? []).filter((m) => m.coche).map((m) => m.id))
  const [vides, setVides] = useState(0)
  const [depot, setDepot] = useState<Depot>({ nouveau: true, nom: '' })
  const [archive, setArchive] = useState<File | null>(null)
  const [erreur, setErreur] = useState('')
  const [occupe, setOccupe] = useState(false)

  const login = moi.github?.login ?? ''
  const reprise = origine === 'reprise'
  const total = 1 + coches.length + vides
  const depotOk = depotChoisi(reprise ? { ...depot, nouveau: false } : depot, nom)
  const pret = nom.trim() !== '' && (mode === 'fichiers' ? !reprise || archive !== null : login !== '' && depotOk !== null)

  async function submit(e: FormEvent) {
    e.preventDefault()
    if (!pret || occupe) return
    setOccupe(true)
    setErreur('')
    try {
      if (mode === 'fichiers' && reprise) return onCree((await importerSite(nom, archive!, csrf)).id)
      const pages = [
        ...(moi.modeles ?? []).filter((m) => coches.includes(m.id)).map((m) => ({ nom: m.nom, modele: m.id })),
        ...Array.from({ length: vides }, (_, i) => ({ nom: `Page ${i + 1}`, modele: 'vide' })),
      ]
      const r = await creerSite({ nom, mode, ...(mode === 'github' ? depotOk : {}), ...(reprise ? { recuperer: true } : { theme, pages }) }, csrf)
      onCree(r.id)
    } catch (err) {
      setErreur(messageOf(err))
      setOccupe(false)
    }
  }

  return (
    <main className="studio">
      <button type="button" className="retour" onClick={onRetour}><Icone nom="retour" />Vos sites</button>
      <h1>Créer un site</h1>
      <form className="creation" onSubmit={submit}>
        <fieldset className="creation__part">
          <legend>Où l’enregistrer ?</legend>
          <div className="choix-mode">
            <Radio name={`${id}-mode`} checked={mode === 'fichiers'} onChange={() => setMode('fichiers')} icone={<Icone nom="dossier" />} titre={moi.local ? 'Dans un dossier de cet ordinateur' : 'Directement sur le serveur'}>
              Rien à installer ni à relier. Chaque enregistrement garde une version, pour revenir en arrière.
            </Radio>
            <Radio name={`${id}-mode`} checked={mode === 'github'} onChange={() => setMode('github')} icone={<Icone nom="branche" />} titre="Dans un dépôt GitHub">
              Chaque enregistrement est aussi un commit dans votre dépôt. Les versions sont gardées des deux côtés.
            </Radio>
          </div>
          {mode === 'github' && <ConnexionGitHub login={login} appareil={moi.github?.appareil ?? false} csrf={csrf} onChange={onGitHub} />}
        </fieldset>

        <fieldset className="creation__part">
          <legend>Que mettre dedans ?</legend>
          <div className="onglets" role="group" aria-label="Point de départ">
            <button type="button" aria-pressed={!reprise} onClick={() => setOrigine('neuf')}>Un nouveau site</button>
            <button type="button" aria-pressed={reprise} onClick={() => setOrigine('reprise')}>Un site que j’ai déjà</button>
          </div>
          <div className="champ">
            <label htmlFor={`${id}-nom`}>Nom du site</label>
            <input id={`${id}-nom`} value={nom} maxLength={80} required onChange={(e) => setNom(e.target.value)} />
          </div>
          {mode === 'github' && login && <ChoixDepot nomSite={nom} value={depot} onChange={setDepot} existantSeulement={reprise} />}
          {reprise && mode === 'fichiers' && (
            <div className="champ">
              <label htmlFor={`${id}-zip`}>Archive du site (.zip)</label>
              <div className="fichier"><input id={`${id}-zip`} type="file" accept=".zip,application/zip" onChange={(e) => setArchive(e.target.files?.[0] ?? null)} /></div>
            </div>
          )}
          {reprise && <p className="champ__aide">Le site doit avoir un dossier <code>content/</code> avec son <code>manifest.json</code> et ses schémas, comme les sites téléchargés depuis ce panel. Son code n’est jamais lu ni modifié.</p>}
          {!reprise && (
            <>
              <div className="champ">
                <span className="champ__libelle" id={`${id}-pages`}>Pages</span>
                <ul className="pages-choix" aria-labelledby={`${id}-pages`}>
                  <li><label className="check"><input type="checkbox" checked disabled /><span>Accueil<small>La première page, toujours présente.</small></span></label></li>
                  {(moi.modeles ?? []).map((m) => (
                    <li key={m.id}><label className="check">
                      <input type="checkbox" checked={coches.includes(m.id)} onChange={(e) => setCoches(e.target.checked ? [...coches, m.id] : coches.filter((c) => c !== m.id))} />
                      <span>{m.nom}<small>{m.aide}</small></span>
                    </label></li>
                  ))}
                </ul>
              </div>
              <div className="champ champ--court">
                <label htmlFor={`${id}-vides`}>Pages vides en plus</label>
                <input id={`${id}-vides`} type="number" min={0} max={MAX_VIDES} value={vides} onChange={(e) => setVides(Math.max(0, Math.min(MAX_VIDES, Math.trunc(Number(e.target.value) || 0))))} />
                <p className="champ__aide" role="status">{total} page{total > 1 ? 's' : ''} en tout. Vous pourrez en ajouter et en retirer ensuite.</p>
              </div>
            </>
          )}
        </fieldset>

        {!reprise && (
          <fieldset className="creation__part">
            <legend>Quelle ambiance ?</legend>
            <div className="ambiances">
              {AMBIANCES.map(([v, n, fond, teinte, couleur]) => (
                <label key={v} className="ambiance">
                  <input type="radio" name={`${id}-theme`} checked={theme === v} onChange={() => setTheme(v)} className="sr-only" />
                  <svg viewBox="0 0 120 72" aria-hidden="true"><path fill={fond} d="M0 0h120v72H0z" /><path fill={teinte} d="M0 44h120v28H0z" /><path fill={couleur} d="M12 14h52v8H12zM12 30h26v8H12z" /></svg>
                  <span>{n}</span>
                </label>
              ))}
            </div>
          </fieldset>
        )}

        {erreur && <p role="alert" className="erreur-champ"><Icone nom="alerte" />{erreur}</p>}
        <button type="submit" className="enregistrer" disabled={!pret || occupe}>{occupe ? 'Création…' : reprise ? 'Reprendre ce site' : 'Créer le site'}</button>
      </form>
    </main>
  )
}

function Radio({ name, checked, onChange, icone, titre, children }: { name: string; checked: boolean; onChange: () => void; icone: ReactNode; titre: string; children: ReactNode }) {
  return (
    <label className="mode">
      <input type="radio" name={name} checked={checked} onChange={onChange} />
      {icone}
      <span><strong>{titre}</strong><small>{children}</small></span>
    </label>
  )
}

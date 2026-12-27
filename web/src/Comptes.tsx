import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { agirSurCompte, creerCompte, getComptes, nouveauCode, reglerCompte, reglerInscription, type CodeRemis, type CompteVu, type Moi, type RoleGerable, type SiteVu, type Trace } from './api'
import { useConfirmation } from './Confirmation'
import { Confirmer, Dialogue } from './Dialogue'
import { Icone } from './icones'
import { messageOf } from './usePage'

type Props = { moi: Moi; csrf: string; onRetour: () => void; onChange: () => Promise<void> }
const ROLES = { admin: 'Administrateur', client: 'Client', createur: 'Créateur' }

const jour = (iso: string) => new Intl.DateTimeFormat('fr-FR', { dateStyle: 'medium', timeZone: 'Europe/Paris' }).format(new Date(iso))
const heure = (iso: string) => new Intl.DateTimeFormat('fr-FR', { dateStyle: 'medium', timeStyle: 'short', timeZone: 'Europe/Paris' }).format(new Date(iso))
const etat = (c: CompteVu) => (c.revoque ? 'Accès coupé' : c.actif ? 'Actif' : 'Attend sa clé')

type Donnees = { comptes: CompteVu[]; journal: Trace[]; inscription: boolean }

// Comptes (administrateur) : créer, donner une nouvelle clé, changer de site, couper, supprimer. Un client n'existe que créé ici.
export function Comptes({ moi, csrf, onRetour, onChange }: Props) {
  const [data, setData] = useState<Donnees | null>(null)
  const [email, setEmail] = useState('')
  const [role, setRole] = useState<RoleGerable>('client')
  const [site, setSite] = useState('')
  const [envoyer, setEnvoyer] = useState(false)
  const [code, setCode] = useState<(CodeRemis & { email: string }) | null>(null)
  const [message, setMessage] = useState('')
  const [erreur, setErreur] = useState('')
  const [filtre, setFiltre] = useState('')
  const [ouvert, setOuvert] = useState<string | null>(null)
  const { sur, fenetre } = useConfirmation(csrf, moi.local)
  const sites = moi.sites ?? []
  const nomDe = (id?: string) => sites.find((s) => s.id === id)?.nom ?? id ?? ''

  const charger = useCallback(() => getComptes().then(setData).catch((e) => setErreur(messageOf(e))), [])
  useEffect(() => { void charger() }, [charger])

  // Une action : demande un code si besoin, affiche le résultat, relit la liste.
  async function agir<T>(f: () => Promise<T>, fin: (r: T) => void) {
    setErreur('')
    setMessage('')
    try {
      const r = await sur(f)
      if (r === null) return
      fin(r)
      await charger()
      await onChange()
    } catch (e) {
      setErreur(messageOf(e))
    }
  }

  function creer(e: FormEvent) {
    e.preventDefault()
    const pour = email.trim().toLowerCase()
    void agir(() => creerCompte({ email: pour, role, envoyer, ...(role === 'client' ? { site } : {}) }, csrf), (r) => { setCode({ ...r, email: pour }); setEmail('') })
  }

  const vus = (data?.comptes ?? []).filter((c) => `${c.email} ${nomDe(c.site)} ${ROLES[c.role]}`.toLowerCase().includes(filtre.trim().toLowerCase()))
  const compte = data?.comptes.find((c) => c.email === ouvert)

  return (
    <main className="studio">
      <button type="button" className="retour" onClick={onRetour}><Icone nom="retour" />Vos sites</button>
      <h1>Comptes</h1>

      <form className="carte-studio comptes__ajout" onSubmit={creer}>
        <h2>Créer un compte</h2>
        <div className="champ"><label htmlFor="compte-email">Email</label><input id="compte-email" type="email" required value={email} onChange={(e) => setEmail(e.target.value)} /></div>
        <div className="champ"><label htmlFor="compte-role">Pour</label>
          <select id="compte-role" value={role} onChange={(e) => setRole(e.target.value as RoleGerable)}>
            <option value="client">Un client, sur son site</option>
            <option value="createur">Un créateur, qui fait ses propres sites</option>
          </select></div>
        {role === 'client' && <ChoixSite id="compte-site" sites={sites} value={site} onChange={setSite} />}
        <label className="check"><input type="checkbox" checked={envoyer} onChange={(e) => setEnvoyer(e.target.checked)} />Envoyer aussi le code par email</label>
        <button type="submit" className="bouton-plein" disabled={!email || (role === 'client' && !site)}>Créer le compte</button>
      </form>

      {erreur && <p role="alert" className="erreur-champ"><Icone nom="alerte" />{erreur}</p>}
      <p role="status" className="reglages-site__message">{message}</p>
      {code && <CodeActivation {...code} onFermer={() => setCode(null)} />}

      <div className="studio__tete">
        <h2 className="studio__h2">Tous les comptes</h2>
        <div className="champ champ--filtre"><label className="sr-only" htmlFor="compte-filtre">Chercher un compte</label><input id="compte-filtre" type="search" placeholder="Chercher" value={filtre} onChange={(e) => setFiltre(e.target.value)} /></div>
      </div>
      <div className="tableau" role="region" aria-label="Tous les comptes" tabIndex={0}>
        <table>
          <thead><tr><th scope="col">Email</th><th scope="col" className="large">Rôle</th><th scope="col" className="large">Site</th><th scope="col">État</th><th scope="col" className="large">Dernière connexion</th><th scope="col"><span className="sr-only">Actions</span></th></tr></thead>
          <tbody>
            {vus.map((c) => (
              <tr key={c.email}>
                <td>{c.email}</td><td className="large">{ROLES[c.role]}</td><td className="large">{nomDe(c.site)}</td><td>{etat(c)}</td><td className="large">{c.connexion ? heure(c.connexion) : ''}</td>
                <td>{c.role !== 'admin' && <button type="button" className="bouton-clair" onClick={() => setOuvert(c.email)}>Gérer<span className="sr-only"> {c.email}</span></button>}</td>
              </tr>
            ))}
          </tbody>
        </table>
        {data && vus.length === 0 && <p className="tableau__vide">Aucun compte ne correspond à « {filtre} ».</p>}
      </div>

      {data && (
        <section className="carte-studio">
          <h2>Inscriptions</h2>
          <label className="check">
            <input type="checkbox" checked={data.inscription} onChange={(e) => { const v = e.target.checked; void agir(() => reglerInscription(v, csrf), (r) => setMessage(r.message)) }} />
            Tout le monde peut créer un compte pour essayer
          </label>
          <p className="champ__aide">Fermées, seuls les comptes que vous créez ici peuvent entrer. Les comptes existants ne changent pas.</p>
        </section>
      )}

      {data && data.journal.length > 0 && (
        <details className="journal">
          <summary>Dernières actions sur les comptes</summary>
          <ul>{data.journal.map((t, i) => <li key={i}><time dateTime={t.date}>{heure(t.date)}</time><span>{t.action}{t.cible && <> : <strong>{t.cible}</strong></>}</span><small>{t.par}</small></li>)}</ul>
        </details>
      )}

      {compte && !fenetre && (
        <GererCompte compte={compte} sites={sites} nomSite={nomDe(compte.site)} onFermer={() => setOuvert(null)}
          onCode={(parEmail) => { setOuvert(null); void agir(() => nouveauCode(compte.email, parEmail, csrf), (r) => setCode({ ...r, email: compte.email })) }}
          onRegler={(r, s) => { setOuvert(null); void agir(() => reglerCompte({ email: compte.email, role: r, site: s }, csrf), (x) => setMessage(x.message)) }}
          onAction={(a) => { setOuvert(null); void agir(() => agirSurCompte(a, compte.email, csrf), (x) => setMessage(x.message)) }} />
      )}
      {fenetre}
    </main>
  )
}

function ChoixSite({ id, sites, value, onChange }: { id: string; sites: SiteVu[]; value: string; onChange: (s: string) => void }) {
  return (
    <div className="champ"><label htmlFor={id}>Son site</label>
      <select id={id} required value={value} onChange={(e) => onChange(e.target.value)}>
        <option value="">Choisir un site</option>
        {sites.map((s) => <option key={s.id} value={s.id}>{s.nom}</option>)}
      </select></div>
  )
}

function CodeActivation({ email, code, envoye, onFermer }: CodeRemis & { email: string; onFermer: () => void }) {
  const [copie, setCopie] = useState(false)
  return (
    <div className="carte-studio code-activation" role="status">
      <p><strong>Code d’activation de {email}</strong></p>
      <p className="code-activation__code"><code>{code}</code></p>
      <div className="groupe__actions">
        <button type="button" className="bouton-clair" onClick={() => void navigator.clipboard?.writeText(code).then(() => setCopie(true))}><Icone nom={copie ? 'coche' : 'copier'} />{copie ? 'Copié' : 'Copier'}</button>
        <button type="button" className="bouton-clair" onClick={onFermer}>C’est noté</button>
      </div>
      <p className="champ__aide">{envoye && 'Il vient aussi de partir par email. '}Affiché une seule fois, valable 72 heures. À saisir sur « Première connexion », avec l’email : la clé est créée sur l’ordinateur de la personne.</p>
    </div>
  )
}

type GererProps = {
  compte: CompteVu; sites: SiteVu[]; nomSite: string; onFermer: () => void
  onCode: (parEmail: boolean) => void
  onRegler: (role: RoleGerable, site?: string) => void
  onAction: (a: 'couper' | 'deconnecter' | 'supprimer') => void
}

const QUESTIONS = {
  code: { titre: 'Donner une nouvelle clé ?', action: 'Donner une nouvelle clé', texte: 'L’ancienne clé ne marchera plus et les sessions sont fermées tout de suite. La personne en crée une autre avec le code affiché.' },
  couper: { titre: 'Couper l’accès ?', action: 'Couper l’accès', texte: 'La personne est déconnectée et ne peut plus entrer. Son site ne change pas. Une nouvelle clé rouvre l’accès.' },
  supprimer: { titre: 'Supprimer ce compte ?', action: 'Supprimer le compte', texte: 'Le compte disparaît. Les sites qu’il avait créés quittent le panel et restent dans la corbeille du serveur. Un site que vous lui aviez confié ne change pas.' },
}

function GererCompte({ compte, sites, nomSite, onFermer, onCode, onRegler, onAction }: GererProps) {
  const [role, setRole] = useState<RoleGerable>(compte.role === 'createur' ? 'createur' : 'client')
  const [site, setSite] = useState(compte.site ?? '')
  const [parEmail, setParEmail] = useState(false)
  const [question, setQuestion] = useState<keyof typeof QUESTIONS | null>(null)
  const change = role !== compte.role || (role === 'client' && site !== (compte.site ?? ''))

  if (question) {
    const q = QUESTIONS[question]
    return <Confirmer titre={q.titre} action={q.action} texte={<><strong>{compte.email}</strong><br />{q.texte}</>} onNon={() => setQuestion(null)} onOui={() => (question === 'code' ? onCode(parEmail) : onAction(question))} />
  }
  return (
    <Dialogue titre={compte.email} onFermer={onFermer} large>
      <div className="reglages-site">
        <p>{ROLES[compte.role]}{nomSite && `, sur « ${nomSite} »`}. {etat(compte)}. Créé le {jour(compte.cree)}{compte.connexion && `, dernière connexion le ${heure(compte.connexion)}`}.</p>
        <section>
          <h3>Clé de connexion</h3>
          <p className="champ__aide">Clé perdue, volée, ou accès à rouvrir.</p>
          <label className="check"><input type="checkbox" checked={parEmail} onChange={(e) => setParEmail(e.target.checked)} />Envoyer aussi le code par email</label>
          <div className="groupe__actions">
            <button type="button" className="bouton-plein" onClick={() => setQuestion('code')}><Icone nom="cle" />Donner une nouvelle clé</button>
            {compte.actif && !compte.revoque && <button type="button" className="bouton-clair" onClick={() => onAction('deconnecter')}><Icone nom="sortir" />Déconnecter partout</button>}
          </div>
        </section>
        <section>
          <h3>Rôle et site</h3>
          <div className="comptes__regler">
            <div className="champ"><label htmlFor="gerer-role">Rôle</label>
              <select id="gerer-role" value={role} onChange={(e) => setRole(e.target.value as RoleGerable)}><option value="client">Client</option><option value="createur">Créateur</option></select></div>
            {role === 'client' && <ChoixSite id="gerer-site" sites={sites} value={site} onChange={setSite} />}
            <button type="button" className="bouton-plein" disabled={!change || (role === 'client' && !site)} onClick={() => onRegler(role, role === 'client' ? site : undefined)}>Enregistrer</button>
          </div>
        </section>
        <div className="groupe__actions">
          {!compte.revoque && <button type="button" className="bouton-clair bouton-danger" onClick={() => setQuestion('couper')}>Couper l’accès</button>}
          <button type="button" className="bouton-clair bouton-danger" onClick={() => setQuestion('supprimer')}><Icone nom="poubelle" />Supprimer le compte</button>
        </div>
      </div>
    </Dialogue>
  )
}

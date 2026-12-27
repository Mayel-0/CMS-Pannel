import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { couperCompte, creerCompte, getComptes, nouveauCode, type CompteVu, type Moi } from './api'
import { Confirmer } from './Dialogue'
import { Icone } from './icones'
import { messageOf } from './usePage'

type Props = { moi: Moi; csrf: string; onRetour: () => void; onChange: () => Promise<void> }
const ROLES = { admin: 'Administrateur', client: 'Client', createur: 'Inscrit pour essayer' }

const date = (iso: string) => new Intl.DateTimeFormat('fr-FR', { dateStyle: 'medium', timeZone: 'Europe/Paris' }).format(new Date(iso))

// Comptes (administrateur). Un client n'existe que créé ici, relié à un site : lui ne peut pas en changer.
export function Comptes({ moi, csrf, onRetour, onChange }: Props) {
  const [comptes, setComptes] = useState<CompteVu[] | null>(null)
  const [email, setEmail] = useState('')
  const [site, setSite] = useState('')
  const [code, setCode] = useState<{ email: string; code: string } | null>(null)
  const [erreur, setErreur] = useState('')
  const [demande, setDemande] = useState<{ quoi: 'couper' | 'code'; compte: CompteVu } | null>(null)
  const sites = moi.sites ?? []
  const nomDe = (id?: string) => sites.find((s) => s.id === id)?.nom ?? id ?? ''

  const charger = useCallback(() => getComptes().then((r) => setComptes(r.comptes)).catch((e) => setErreur(messageOf(e))), [])
  useEffect(() => { void charger() }, [charger])

  async function agir(f: () => Promise<void>) {
    setErreur('')
    try { await f(); await charger(); await onChange() } catch (e) { setErreur(messageOf(e)) } finally { setDemande(null) }
  }
  function creer(e: FormEvent) {
    e.preventDefault()
    const pour = email.trim().toLowerCase()
    void agir(async () => { setCode({ email: pour, code: (await creerCompte(pour, site, csrf)).code }); setEmail('') })
  }

  return (
    <main className="studio">
      <button type="button" className="retour" onClick={onRetour}><Icone nom="retour" />Vos sites</button>
      <h1>Comptes</h1>
      <form className="carte-studio comptes__ajout" onSubmit={creer}>
        <h2>Donner un site à un client</h2>
        <div className="champ"><label htmlFor="compte-email">Email du client</label><input id="compte-email" type="email" required value={email} onChange={(e) => setEmail(e.target.value)} /></div>
        <div className="champ"><label htmlFor="compte-site">Son site</label>
          <select id="compte-site" required value={site} onChange={(e) => setSite(e.target.value)}>
            <option value="">Choisir un site</option>
            {sites.map((s) => <option key={s.id} value={s.id}>{s.nom}</option>)}
          </select></div>
        <button type="submit" className="bouton-plein" disabled={!email || !site}>Créer le compte</button>
      </form>
      {erreur && <p role="alert" className="erreur-champ"><Icone nom="alerte" />{erreur}</p>}
      {code && (
        <div className="carte-studio code-activation" role="status">
          <p><strong>Code d’activation de {code.email}</strong></p>
          <p className="code-activation__code"><code>{code.code}</code></p>
          <button type="button" className="bouton-clair" onClick={() => void navigator.clipboard?.writeText(code.code)}><Icone nom="copier" />Copier</button>
          <p className="champ__aide">Affiché une seule fois, valable 72 heures. Le client le saisit sur « Première connexion », avec son email : sa clé est créée sur son ordinateur.</p>
        </div>
      )}
      <div className="tableau">
        <table>
          <thead><tr><th scope="col">Email</th><th scope="col">Rôle</th><th scope="col">Site</th><th scope="col">Créé le</th><th scope="col">État</th><th scope="col"><span className="sr-only">Actions</span></th></tr></thead>
          <tbody>
            {comptes?.map((c) => (
              <tr key={c.email}>
                <td>{c.email}</td><td>{ROLES[c.role]}</td><td>{nomDe(c.site)}</td><td>{date(c.cree)}</td>
                <td>{c.revoque ? 'Accès coupé' : c.actif ? 'Actif' : 'Attend sa clé'}</td>
                <td className="tableau__actions">{c.email !== moi.email && (
                  <>
                    <button type="button" className="lien" onClick={() => setDemande({ quoi: 'code', compte: c })}>Nouveau code<span className="sr-only"> pour {c.email}</span></button>
                    {!c.revoque && <button type="button" className="lien" onClick={() => setDemande({ quoi: 'couper', compte: c })}>Couper l’accès<span className="sr-only"> de {c.email}</span></button>}
                  </>
                )}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {demande?.quoi === 'code' && (
        <Confirmer titre="Donner un nouveau code ?" action="Donner un nouveau code" onNon={() => setDemande(null)}
          texte={<>L’ancienne clé de {demande.compte.email} ne marchera plus et ses sessions sont fermées. À faire si la clé est perdue ou volée.</>}
          onOui={() => void agir(async () => setCode({ email: demande.compte.email, code: (await nouveauCode(demande.compte.email, csrf)).code }))} />
      )}
      {demande?.quoi === 'couper' && (
        <Confirmer titre="Couper l’accès ?" action="Couper l’accès" onNon={() => setDemande(null)}
          texte={<>{demande.compte.email} est déconnecté et ne peut plus entrer. Son site ne change pas. Un nouveau code rouvre l’accès.</>}
          onOui={() => void agir(async () => { await couperCompte(demande.compte.email, csrf) })} />
      )}
    </main>
  )
}

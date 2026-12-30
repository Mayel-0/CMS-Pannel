import { useCallback, useEffect, useState, type FormEvent, type ReactNode } from 'react'
import { agirServeur, defiServeur, essayerEmail, getSante, reglerSante, relireSante, verifierSante, type Moi, type Probleme, type Sante as Etat, type Serveur, type SiteSuivi } from './api'
import { useConfirmation } from './Confirmation'
import { Confirmer, Dialogue } from './Dialogue'
import { Icone, type NomIcone } from './icones'
import { messageOf } from './usePage'
import { signer } from './webauthn'

const RAFRAICHIR = 30_000
const quand = (iso: string) => new Intl.DateTimeFormat('fr-FR', { dateStyle: 'medium', timeStyle: 'short', timeZone: 'Europe/Paris' }).format(new Date(iso))
const nombre = (n: number, max = 1) => new Intl.NumberFormat('fr-FR', { maximumFractionDigits: max }).format(n)
export const taille = (o: number) => (o >= 2 ** 30 ? `${nombre(o / 2 ** 30)} Go` : o >= 2 ** 20 ? `${nombre(o / 2 ** 20, 0)} Mo` : `${nombre(o / 1024, 0)} Ko`)
export function duree(s: number): string {
  if (s < 3600) return `${Math.max(1, Math.round(s / 60))} min`
  if (s < 86400) return `${Math.floor(s / 3600)} h`
  const j = Math.floor(s / 86400)
  return `${j} jour${j > 1 ? 's' : ''}`
}
const depuis = (iso: string) => duree((Date.now() - new Date(iso).getTime()) / 1000)

type Geste = { action: string; cible?: string; titre: string; bouton: string; texte?: string }
const GESTES: Record<string, (c: string) => Geste> = {
  sauvegarder: () => ({ action: 'sauvegarder', titre: '', bouton: 'Sauvegarder maintenant' }),
  'mises-a-jour': () => ({ action: 'mises-a-jour', titre: 'Installer les mises à jour de sécurité ?', bouton: 'Installer', texte: 'Ubuntu les installe en arrière-plan, sans rien couper en général. Comptez quelques minutes.' }),
  'relancer-conteneur': (c) => ({ action: 'relancer-conteneur', cible: c, titre: `Relancer « ${c} » ?`, bouton: 'Relancer', texte: 'Il s’arrête puis repart : ce qu’il affiche est coupé quelques secondes. Ses données ne bougent pas.' }),
  'relancer-cms': () => ({ action: 'relancer-cms', titre: 'Relancer le CMS ?', bouton: 'Relancer', texte: 'Le panel et les sites faits avec lui sont coupés quelques secondes. Vous restez connecté.' }),
  'relancer-nginx': () => ({ action: 'relancer-nginx', titre: 'Recharger Nginx ?', bouton: 'Recharger', texte: 'Il relit sa configuration sans couper les sites. Si elle contient une erreur, il garde l’ancienne.' }),
  redemarrer: () => ({ action: 'redemarrer', titre: 'Redémarrer tout le serveur ?', bouton: 'Redémarrer le serveur', texte: 'Tous vos sites et ceux de vos clients sont coupés deux à trois minutes. À faire à une heure creuse.' }),
}
const FAIRE: Record<string, string> = { sauvegarder: 'Sauvegarder maintenant', 'mises-a-jour': 'Les installer', 'relancer-conteneur': 'Le relancer', redemarrer: 'Redémarrer' }

type Props = { moi: Moi; csrf: string; onRetour: () => void }

// Santé du serveur : d'abord ce qui demande quelque chose, ensuite les sites, puis la machine. Chaque geste passe par Touch ID.
export function Sante({ moi, csrf, onRetour }: Props) {
  const [e, setE] = useState<Etat | null>(null)
  const [erreur, setErreur] = useState('')
  const [message, setMessage] = useState('')
  const [question, setQuestion] = useState<Geste | null>(null)
  const [journal, setJournal] = useState<{ nom: string; texte: string } | null>(null)
  const [occupe, setOccupe] = useState('')
  const { sur, fenetre } = useConfirmation(csrf, moi.local)
  const charger = useCallback(() => getSante().then(setE).catch((x) => setErreur(messageOf(x))), [])
  useEffect(() => {
    void charger()
    const t = setInterval(() => { if (document.visibilityState === 'visible') relireSante().then(setE).catch(() => undefined) }, RAFRAICHIR)
    return () => clearInterval(t)
  }, [charger])

  async function agir(nom: string, f: () => Promise<string | null | undefined>) {
    setErreur('')
    setMessage('')
    setOccupe(nom)
    try { const m = await f(); if (m) setMessage(m) } catch (x) { setErreur(messageOf(x)) } finally { setOccupe('') }
  }
  const geste = (g: Geste) => agir(g.action + (g.cible ?? ''), async () => {
    const d = await sur(() => defiServeur(g.action, g.cible ?? '', csrf))
    if (!d) return null
    const r = await agirServeur(d.defi, await signer(d), csrf)
    if (g.action === 'journal') setJournal({ nom: g.titre, texte: r.texte })
    setTimeout(() => void charger(), 4000)
    return r.message
  })
  const demander = (action: string, cible = '') => { const g = GESTES[action](cible); if (g.titre) setQuestion(g); else void geste(g) }
  const lire = (cible: string, titre: string) => void geste({ action: 'journal', cible, titre, bouton: '' })
  const actif = moi.verrou?.actif === true && e?.relais === 'ok'

  if (!e) return <main className="studio"><h1>Santé</h1>{erreur ? <p role="alert" className="erreur-champ"><Icone nom="alerte" />{erreur}</p> : <p>Chargement…</p>}</main>
  const graves = e.problemes.filter((p) => p.grave).length
  return (
    <main className="studio sante">
      <button type="button" className="retour" onClick={onRetour}><Icone nom="retour" />Vos sites</button>
      <div className="studio__tete">
        <h1>Santé</h1>
        <button type="button" className="bouton-clair" disabled={occupe !== ''} onClick={() => void agir('verifier', async () => { setE(await verifierSante(csrf)); return 'Tout vient d’être vérifié.' })}><Icone nom="relancer" />{occupe === 'verifier' ? 'Vérification…' : 'Vérifier maintenant'}</button>
      </div>
      <p className={`verdict${e.problemes.length === 0 ? ' verdict--ok' : graves ? ' verdict--grave' : ''}`} role="status">
        <Icone nom={e.problemes.length === 0 ? 'coche' : 'alerte'} />{e.problemes.length === 0 ? 'Tout va bien.' : graves ? `${graves} chose${graves > 1 ? 's' : ''} à régler.` : `Rien de grave, ${e.problemes.length} chose${e.problemes.length > 1 ? 's' : ''} à prévoir.`}</p>
      {e.problemes.length > 0 && <ul className="problemes">{e.problemes.map((p) => <LigneProbleme key={p.cle} p={p} actif={actif} onFaire={() => demander(p.action!, p.cible)} />)}</ul>}
      {erreur && <p role="alert" className="erreur-champ"><Icone nom="alerte" />{erreur}</p>}
      <p role="status" className="reglages-site__message">{message}</p>

      <h2 className="studio__h2">Vos sites</h2>
      <ul className="suivis">{e.sites.map((s) => <LigneSite key={s.url} s={s} onRetirer={() => void agir('retirer', async () => { const r = await sur(() => reglerSante({ retirer: s.url }, csrf)); await charger(); return r?.message })} />)}</ul>
      {e.sites.length === 0 && <p className="champ__aide">Aucun site suivi pour l’instant.</p>}
      <AjoutSite onAjouter={(nom, url) => agir('ajouter', async () => { const r = await sur(() => reglerSante({ ajouter: { nom, url } }, csrf)); await charger(); return r?.message })} />

      <h2 className="studio__h2">Le serveur</h2>
      {e.relais === 'absent' || !e.serveur
        ? <p className="champ__aide">{e.relais === 'absent' ? 'Le gardien du serveur n’est pas installé : lancez le script de mise à jour de la v1.8 sur le serveur.' : 'Le gardien n’a pas encore répondu. Cette page se met à jour toute seule.'}</p>
        : <Machine s={e.serveur} actif={actif} occupe={occupe} onDemander={demander} onLire={lire} />}
      {e.serveur && !moi.verrou?.actif && <p className="champ__aide">Les boutons s’activent quand votre ordinateur est enregistré (page « Sécurité »).</p>}

      <section className="carte-studio">
        <h2>Alertes par email</h2>
        <label className="check"><input type="checkbox" checked={e.alertes} onChange={(x) => { const v = x.target.checked; void agir('alertes', async () => { const r = await sur(() => reglerSante({ alertes: v }, csrf)); await charger(); return r?.message }) }} />M’écrire quand un site tombe ou que le serveur a un problème</label>
        <p className="champ__aide">Un email par problème, un rappel par jour s’il dure, et un dernier quand c’est réglé.</p>
        <button type="button" className="bouton-clair" disabled={occupe !== ''} onClick={() => void agir('email', async () => (await sur(() => essayerEmail(csrf)))?.message)}>Envoyer un email d’essai</button>
      </section>
      <p className="champ__aide">CMS {e.version}, lancé depuis {depuis(e.demarre)}. Supprimer, restaurer, toucher au pare-feu ou aux clés reste dans le terminal du serveur.</p>

      {question && <Confirmer titre={question.titre} texte={question.texte} action={question.bouton} onNon={() => setQuestion(null)} onOui={() => { const g = question; setQuestion(null); void geste(g) }} />}
      {journal && <Dialogue titre={`Journal : ${journal.nom}`} onFermer={() => setJournal(null)} large><pre className="journal-brut" tabIndex={0}>{journal.texte || 'Rien pour l’instant.'}</pre><p className="champ__aide">Les 200 dernières lignes. Ce qui ressemble à un mot de passe est masqué.</p></Dialogue>}
      {fenetre}
    </main>
  )
}

function LigneProbleme({ p, actif, onFaire }: { p: Probleme; actif: boolean; onFaire: () => void }) {
  return (
    <li className={p.grave ? 'est-grave' : ''}><Icone nom={p.grave ? 'alerte' : 'historique'} />
      <div><strong>{p.titre}</strong><p>{p.quoi}</p></div>
      {p.action && actif && <button type="button" className="bouton-clair" onClick={onFaire}>{FAIRE[p.action]}</button>}</li>
  )
}

const HEURE = 3_600_000
function LigneSite({ s, onRetirer }: { s: SiteSuivi; onRetirer: () => void }) {
  const etat = !s.vu ? 'Pas encore vérifié' : s.ok ? 'En ligne' : 'En panne'
  const debut = Math.floor(Date.now() / HEURE) * HEURE - 23 * HEURE
  const h = (i: number) => new Intl.DateTimeFormat('fr-FR', { hour: 'numeric', timeZone: 'Europe/Paris' }).format(new Date(debut + i * HEURE))
  return (
    <li>
      <div className="suivis__nom"><a href={s.url} target="_blank" rel="noreferrer">{s.nom}<span className="sr-only"> (nouvel onglet)</span></a><small>{s.url.replace(/^https:\/\/|\/$/g, '')}</small></div>
      <div className={`suivis__etat${s.vu && !s.ok ? ' est-panne' : ''}`}><Icone nom={!s.vu ? 'historique' : s.ok ? 'coche' : 'alerte'} /><span>{etat}{s.vu && !s.ok && s.erreur && <small>{s.erreur}</small>}{s.ok && s.vu && <small>{nombre(s.ms / 1000, 2)} s pour répondre</small>}</span></div>
      <div className="suivis__passe">
        <div className="bande" role="img" aria-label={`24 dernières heures : ${resumeHeures(s.heures)}`}>
          {s.heures.map((v, i) => <i key={i} title={`${h(i)} : ${v < 0 ? 'pas mesuré' : v === 100 ? 'en ligne' : v === 0 ? 'en panne' : `en ligne ${v} % du temps`}`} data-v={v < 0 ? 'rien' : v === 100 ? 'ok' : v === 0 ? 'panne' : 'coupures'} />)}
        </div>
        <small>{s.mois < 0 ? '24 h' : `En ligne ${nombre(s.mois)} % du temps sur 30 jours`}</small>
      </div>
      {s.ajoute ? <button type="button" className="icone-bouton" aria-label={`Ne plus suivre ${s.nom}`} title="Ne plus suivre" onClick={onRetirer}><Icone nom="fermer" /></button> : <span />}
    </li>
  )
}
export function resumeHeures(h: number[]): string {
  const vues = h.filter((v) => v >= 0), coupees = vues.filter((v) => v < 100).length
  return vues.length === 0 ? 'pas encore de mesure' : coupees === 0 ? 'toujours en ligne' : `coupures pendant ${coupees} heure${coupees > 1 ? 's' : ''}`
}

function AjoutSite({ onAjouter }: { onAjouter: (nom: string, url: string) => Promise<void> }) {
  const [ouvert, setOuvert] = useState(false)
  const [nom, setNom] = useState('')
  const [url, setUrl] = useState('')
  if (!ouvert) return <button type="button" className="bouton-clair" onClick={() => setOuvert(true)}><Icone nom="plus" />Suivre un autre site</button>
  const envoyer = (e: FormEvent) => { e.preventDefault(); void onAjouter(nom, /^https?:/.test(url) ? url : `https://${url}`).then(() => { setNom(''); setUrl(''); setOuvert(false) }) }
  return (
    <form className="comptes__regler" onSubmit={envoyer}>
      <div className="champ"><label htmlFor="suivi-nom">Nom</label><input id="suivi-nom" required maxLength={60} value={nom} onChange={(e) => setNom(e.target.value)} /></div>
      <div className="champ"><label htmlFor="suivi-url">Adresse</label><input id="suivi-url" required inputMode="url" placeholder="demo.mael-llado.com" maxLength={200} value={url} onChange={(e) => setUrl(e.target.value)} /></div>
      <button type="submit" className="bouton-plein">Suivre</button>
    </form>
  )
}

type MachineProps = { s: Serveur; actif: boolean; occupe: string; onDemander: (a: string, c?: string) => void; onLire: (c: string, t: string) => void }
const pc = (j: { pris: number; total: number }) => (j.total ? Math.round((j.pris * 100) / j.total) : 0)
const ETATS: Record<string, string> = { active: 'Actif', running: 'Tourne', exited: 'Arrêté', failed: 'En échec', inactive: 'Arrêté', restarting: 'Redémarre', paused: 'En pause', created: 'Jamais lancé', absent: 'Pas installé', inconnu: 'Inconnu', activating: 'Démarre' }
const JOURNAUX: Record<string, string> = { 'cms-panel': 'cms', nginx: 'nginx', 'cms-gardien': 'gardien' }

function Machine({ s, actif, occupe, onDemander, onLire }: MachineProps) {
  const h = s.historique ?? []
  const lire = (cible: string, nom: string) => <button type="button" className="bouton-clair" disabled={!actif || occupe !== ''} onClick={() => onLire(cible, nom)}>Journal<span className="sr-only"> de {nom}</span></button>
  const relancer = (a: string, nom: string, c?: string, mot = 'Relancer') => <button type="button" className="bouton-clair" disabled={!actif || occupe !== ''} onClick={() => onDemander(a, c)}>{mot}<span className="sr-only"> {nom}</span></button>
  return (
    <>
      <div className="jauges">
        <Mesure nom="Mémoire" valeur={pc(s.memoire)} detail={`${taille(s.memoire.pris)} sur ${taille(s.memoire.total)}${s.swap.pris > 2 ** 20 ? `, plus ${taille(s.swap.pris)} sur le disque` : ''}`} points={h.map((p) => [p.t, p.mem])} seuil={92} />
        <Mesure nom="Processeur" valeur={Math.round(s.cpu)} detail={`Charge ${nombre(s.charge[0] ?? 0, 2)} pour ${s.coeurs} cœurs`} points={h.map((p) => [p.t, p.cpu])} seuil={95} />
        <Mesure nom="Disque" valeur={pc(s.disque)} detail={`${taille(s.disque.total - s.disque.pris)} libres sur ${taille(s.disque.total)}`} points={h.map((p) => [p.t, p.disque])} seuil={80} />
      </div>
      <dl className="faits">
        <Fait icone="historique" nom="Allumé depuis">{duree(s.allume)}{s.paquets.redemarrer && ', redémarrage attendu'}</Fait>
        <Fait icone="dossier" nom="Dernière sauvegarde">{s.sauvegardes.derniere ? `${quand(s.sauvegardes.derniere)}, ${taille(s.sauvegardes.taille)}. ${s.sauvegardes.nombre} gardées` : 'Aucune'}</Fait>
        <Fait icone="telecharger" nom="Mises à jour">{s.paquets.total === 0 ? 'À jour' : `${s.paquets.total} en attente, dont ${s.paquets.securite} de sécurité`}</Fait>
        <Fait icone="cle" nom="Certificats">{s.certificats.length === 0 ? 'Aucun trouvé' : s.certificats.map((c) => `${c.nom} : ${Math.max(0, Math.floor((new Date(c.fin).getTime() - Date.now()) / 864e5))} jours`).join(', ')}</Fait>
      </dl>
      <div className="groupe__actions">
        <button type="button" className="bouton-plein" disabled={!actif || occupe !== ''} onClick={() => onDemander('sauvegarder')}>Sauvegarder maintenant</button>
        {s.paquets.securite > 0 && <button type="button" className="bouton-clair" disabled={!actif || occupe !== ''} onClick={() => onDemander('mises-a-jour')}>Installer la sécurité</button>}
        <button type="button" className="bouton-clair" disabled={!actif || occupe !== ''} onClick={() => onDemander('redemarrer')}>Redémarrer le serveur</button>
      </div>

      <h3 className="sante__h3">Ce qui tourne</h3>
      <div className="tableau" role="region" aria-label="Ce qui tourne" tabIndex={0}>
        <table>
          <thead><tr><th scope="col">Nom</th><th scope="col">État</th><th scope="col" className="large">Détail</th><th scope="col"><span className="sr-only">Actions</span></th></tr></thead>
          <tbody>
            {s.services.filter((x) => x.etat !== 'absent').map((x) => (
              <tr key={x.nom}><td>{x.nom}</td><td><Pastille ok={x.etat === 'active'} texte={ETATS[x.etat] ?? x.etat} /></td><td className="large">{[x.depuis && `Depuis ${depuis(x.depuis)}`, x.memoire && taille(x.memoire), x.relances > 0 && `relancé ${x.relances} fois tout seul`].filter(Boolean).join(', ')}</td>
                <td className="tableau__boutons">{x.nom === 'cms-panel' && relancer('relancer-cms', x.nom)}{x.nom === 'nginx' && relancer('relancer-nginx', x.nom, undefined, 'Recharger')}{JOURNAUX[x.nom] && lire(JOURNAUX[x.nom], x.nom)}</td></tr>
            ))}
            {s.conteneurs.map((c) => (
              <tr key={`d-${c.nom}`}><td>{c.nom}</td><td><Pastille ok={c.etat === 'running' && !c.texte.includes('ne répond pas')} texte={ETATS[c.etat] ?? c.etat} /></td><td className="large">Docker, {c.texte}</td>
                <td className="tableau__boutons">{c.relancer && <>{relancer('relancer-conteneur', c.nom, c.nom)}{lire(c.nom, c.nom)}</>}</td></tr>
            ))}
          </tbody>
        </table>
        {!s.docker && <p className="tableau__vide">Docker ne répond pas : ses conteneurs ne sont pas listés.</p>}
      </div>
    </>
  )
}

function Pastille({ ok, texte }: { ok: boolean; texte: string }) {
  return <span className={`etat-ligne${ok ? '' : ' est-panne'}`}><Icone nom={ok ? 'coche' : 'alerte'} />{texte}</span>
}
function Fait({ icone, nom, children }: { icone: NomIcone; nom: string; children: ReactNode }) {
  return <div><dt><Icone nom={icone} />{nom}</dt><dd>{children}</dd></div>
}

const L = 240, H = 56
// Une mesure : le chiffre maintenant, et la courbe des 24 dernières heures (0 à 100 %, même échelle pour les trois).
function Mesure({ nom, valeur, detail, points, seuil }: { nom: string; valeur: number; detail: string; points: [number, number][]; seuil: number }) {
  const [vu, setVu] = useState<number | null>(null)
  const fin = points[points.length - 1]?.[0] ?? 0, debut = Math.min(points[0]?.[0] ?? 0, fin - 86400)
  const x = (t: number) => ((t - debut) / Math.max(1, fin - debut)) * L, y = (v: number) => H - (Math.min(100, v) / 100) * (H - 4) - 1
  // Un trou de plus d'un quart d'heure (serveur éteint) coupe la courbe.
  const trace = points.map(([t, v], i) => `${i === 0 || t - points[i - 1][0] > 900 ? 'M' : 'L'}${x(t).toFixed(1)} ${y(v).toFixed(1)}`).join('')
  const p = vu === null ? null : points[vu]
  const heure = (t: number) => new Intl.DateTimeFormat('fr-FR', { hour: '2-digit', minute: '2-digit', timeZone: 'Europe/Paris' }).format(new Date(t * 1000))
  const max = points.length ? Math.max(...points.map((q) => q[1])) : valeur
  return (
    <div className={`jauge${valeur >= seuil ? ' est-haute' : ''}`}>
      <h3>{nom}</h3>
      <p className="jauge__valeur">{p ? p[1] : valeur} %<small>{p ? `à ${heure(p[0])}` : detail}</small></p>
      {points.length > 1
        ? <svg viewBox={`0 0 ${L} ${H}`} preserveAspectRatio="none" role="img" aria-label={`${nom} sur 24 heures : ${max} % au plus haut, ${valeur} % maintenant`}
            onPointerMove={(e) => { const r = e.currentTarget.getBoundingClientRect(), t = debut + ((e.clientX - r.left) / r.width) * (fin - debut); setVu(points.reduce((m, q, i) => (Math.abs(q[0] - t) < Math.abs(points[m][0] - t) ? i : m), 0)) }} onPointerLeave={() => setVu(null)}>
            <path d={`M0 ${H - 0.5}H${L}`} className="jauge__base" /><path d={trace} className="jauge__trait" />{p && <path d={`M${x(p[0])} 0V${H}`} className="jauge__repere" />}</svg>
        : <p className="jauge__attente">La courbe se remplit au fil des heures.</p>}
      {points.length > 1 && <small className="jauge__echelle"><span>{heure(points[0][0])}</span><span>maintenant</span></small>}
    </div>
  )
}

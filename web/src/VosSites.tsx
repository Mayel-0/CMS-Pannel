import { useState } from 'react'
import { supprimerMonCompte, type Moi, type SiteVu } from './api'
import { Comptes } from './Comptes'
import { ConnexionGitHub } from './ConnexionGitHub'
import { CreerSite } from './CreerSite'
import { Confirmer } from './Dialogue'
import { messageOf } from './usePage'
import { Securite } from './Securite'
import { Sante } from './Sante'
import { Icone, Marque } from './icones'
import { MaCle } from './MaCle'
import { ReglagesSite } from './ReglagesSite'

type Props = {
  moi: Moi
  csrf: string
  onOuvrir: (id: string) => void
  onLogout: () => void
  onRecharger: () => Promise<void>
  onGitHub: (login: string) => void
}

// Accueil des comptes qui gèrent des sites (administrateur, créateur). Un client arrive directement sur le sien.
export function VosSites({ moi, csrf, onOuvrir, onLogout, onRecharger, onGitHub }: Props) {
  const [vue, setVue] = useState<'sites' | 'creer' | 'comptes' | 'sante' | 'securite'>('sites')
  const [regle, setRegle] = useState<string | null>(null)
  const [cle, setCle] = useState(false)
  const [effacer, setEffacer] = useState(false)
  const [erreur, setErreur] = useState('')
  const sites = moi.sites ?? []
  const miens = sites.filter((s) => !s.proprietaire)
  const autres = sites.filter((s) => s.proprietaire)
  const limite = moi.limites?.sites ?? 0
  const plein = limite > 0 && sites.length >= limite
  const ouvert = sites.find((s) => s.id === regle)

  return (
    <div className="app app--studio">
      <header className="entete">
        <div className="entete__site"><Marque /></div>
        <div className="entete__droite">
          <span className="entete__compte">{moi.email}</span>
          {moi.sante && <button type="button" className="bouton-sombre bouton-sombre--cadre" aria-pressed={vue === 'sante'} onClick={() => setVue('sante')}><Icone nom="sante" /><span>Santé</span></button>}
          {moi.verrou?.possible && <button type="button" className="bouton-sombre bouton-sombre--cadre" aria-pressed={vue === 'securite'} onClick={() => setVue('securite')}><Icone nom="doigt" /><span>Sécurité</span></button>}
          {moi.role === 'admin' && <button type="button" className="bouton-sombre bouton-sombre--cadre" aria-pressed={vue === 'comptes'} onClick={() => setVue('comptes')}><Icone nom="gens" /><span>Comptes</span></button>}
          <button type="button" className="bouton-sombre" onClick={onLogout}><Icone nom="sortir" /><span>Se déconnecter</span></button>
        </div>
      </header>
      {vue === 'creer' && <CreerSite moi={moi} csrf={csrf} onGitHub={onGitHub} onRetour={() => setVue('sites')} onCree={onOuvrir} />}
      {vue === 'comptes' && <Comptes moi={moi} csrf={csrf} onRetour={() => setVue('sites')} onChange={onRecharger} />}
      {vue === 'sante' && <Sante moi={moi} csrf={csrf} onRetour={() => setVue('sites')} />}
      {vue === 'securite' && <Securite moi={moi} csrf={csrf} onRetour={() => setVue('sites')} onLogout={onLogout} />}
      {vue === 'sites' && (
        <main className="studio">
          {moi.verrou?.possible && !moi.verrou.actif && (
            <div className="alerte alerte--douce alerte--verrou"><Icone nom="doigt" />
              <div><strong>Protégez votre compte avec cet ordinateur</strong><p>Une fois enregistré, plus personne n’entre sans lui, même avec votre clé et vos emails.</p>
                <button type="button" className="bouton-clair" onClick={() => setVue('securite')}>Enregistrer cet ordinateur</button></div></div>
          )}
          <div className="studio__tete">
            <h1>Vos sites</h1>
            {sites.length > 0 && <button type="button" className="enregistrer" disabled={plein} onClick={() => setVue('creer')}><Icone nom="plus" />Créer un site</button>}
          </div>
          {plein && <p className="champ__aide">Votre compte peut avoir {limite} sites. Supprimez-en un pour en créer un autre, ou lancez le panel sur votre ordinateur, sans limite.</p>}
          {sites.length === 0 ? (
            <div className="premier">
              <h2>Commencez par créer un site</h2>
              <p>Choisissez vos pages, puis remplissez-les bloc par bloc : titres, textes, photos, cartes, produits. Vous voyez le résultat à côté pendant que vous écrivez.</p>
              <button type="button" className="enregistrer" onClick={() => setVue('creer')}><Icone nom="plus" />Créer un site</button>
            </div>
          ) : (
            <Liste sites={miens} onOuvrir={onOuvrir} onRegler={setRegle} />
          )}
          {autres.length > 0 && <><h2 className="studio__h2">Sites des personnes inscrites</h2><Liste sites={autres} onOuvrir={onOuvrir} onRegler={setRegle} /></>}
          <section className="studio__github">
            <h2 className="studio__h2">GitHub</h2>
            <ConnexionGitHub login={moi.github?.login ?? ''} appareil={moi.github?.appareil ?? false} csrf={csrf} onChange={onGitHub} />
          </section>
          <section>
              <h2 className="studio__h2">Votre compte</h2>
              <div className="groupe__actions">
                <button type="button" className="bouton-clair" onClick={() => setCle(true)}><Icone nom="cle" />Changer ma clé</button>
                {moi.role === 'createur' && <button type="button" className="bouton-clair bouton-danger" onClick={() => setEffacer(true)}>Supprimer mon compte et mes sites</button>}
              </div>
              {erreur && <p role="alert" className="erreur-champ"><Icone nom="alerte" />{erreur}</p>}
          </section>
        </main>
      )}
      {cle && <MaCle email={moi.email} csrf={csrf} local={moi.local} onFermer={() => setCle(false)} onFini={onLogout} />}
      {effacer && <Confirmer titre="Supprimer votre compte ?" action="Tout supprimer" onNon={() => setEffacer(false)}
        texte="Votre adresse, vos sites et leurs versions sont effacés du serveur, sans retour possible. Vos dépôts GitHub ne sont pas touchés."
        onOui={() => { supprimerMonCompte(csrf).then(onLogout).catch((e) => { setErreur(messageOf(e)); setEffacer(false) }) }} />}
      {ouvert && <ReglagesSite key={ouvert.id} site={ouvert} moi={moi} csrf={csrf} onFermer={() => setRegle(null)} onChange={onRecharger} onGitHub={onGitHub} />}
    </div>
  )
}

function ou(s: SiteVu): string {
  if (s.mode === 'suivi') return 'Site client'
  return s.mode === 'github' ? `GitHub, ${s.depot}` : 'Fichiers'
}

function Liste({ sites, onOuvrir, onRegler }: { sites: SiteVu[]; onOuvrir: (id: string) => void; onRegler: (id: string) => void }) {
  return (
    <ul className="liste-sites">
      {sites.map((s) => (
        <li key={s.id}>
          <div className="liste-sites__nom">
            <button type="button" onClick={() => onOuvrir(s.id)}>{s.nom}</button>
            {s.proprietaire && <small>{s.proprietaire}</small>}
            {s.clients?.map((c) => <small key={c}>Confié à {c}</small>)}
          </div>
          <span className="liste-sites__mode"><Icone nom={s.mode === 'fichiers' ? 'dossier' : 'branche'} />{ou(s)}</span>
          <span>{s.pages} page{s.pages > 1 ? 's' : ''}</span>
          <span>{s.public && s.adresse ? <a className="lien" href={s.adresse} target="_blank" rel="noreferrer">En ligne<Icone nom="dehors" /><span className="sr-only"> : {s.nom}</span></a> : 'Privé'}</span>
          <span className="liste-sites__actions">
            <button type="button" className="bouton-plein" onClick={() => onOuvrir(s.id)}>Modifier<span className="sr-only"> {s.nom}</span></button>
            {s.mode !== 'suivi' && <button type="button" className="icone-bouton" aria-label={`Réglages de ${s.nom}`} title="Réglages" onClick={() => onRegler(s.id)}><Icone nom="reglages" /></button>}
          </span>
        </li>
      ))}
    </ul>
  )
}

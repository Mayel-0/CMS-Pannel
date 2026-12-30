import type { Preuve } from './webauthn'

export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
    readonly besoin?: string, // « confirmation » : un code récent est exigé
  ) {
    super(message)
  }
}

// Site ouvert dans l'éditeur (comptes qui en ont plusieurs). Vide pour un client : le serveur connaît son site.
let siteOuvert = ''
export const ouvrirSite = (id: string) => { siteOuvert = id }
const duSite = (path: string) => (siteOuvert ? `${path}?site=${encodeURIComponent(siteOuvert)}` : path)
// Adresse d'une image « uploads/… » du site ouvert.
export const urlImage = (chemin: string) => duSite(`/api/${chemin}`)

// Appareil demandé par le serveur : une fenêtre s'ouvre (VerrouAppareil), puis l'appel est refait une fois.
let porte: (() => Promise<boolean>) | null = null
export const brancherPorte = (f: typeof porte) => { porte = f }
async function avecAppareil<T>(f: () => Promise<T>): Promise<T> {
  try {
    return await f()
  } catch (e) {
    if (!(e instanceof ApiError) || e.besoin !== 'appareil' || !porte || !(await porte())) throw e
    return f()
  }
}

// Le serveur change le jeton de session à chaque preuve de l'appareil : le nouveau remplace celui que les écrans tiennent encore.
let csrfNeuf = ''
const GENERIC = 'Une erreur est survenue. Réessayez dans un instant.'

async function post<T>(path: string, body: unknown, csrf?: string): Promise<T> {
  let res: Response
  try {
    res = await fetch(path, {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json', ...(csrf ? { 'X-CSRF-Token': csrfNeuf || csrf } : {}) },
      body: JSON.stringify(body),
    })
  } catch {
    throw new ApiError('Connexion impossible. Vérifiez votre accès internet.', 0)
  }
  const data = await res.json().catch(() => ({}))
  if (!res.ok) throw new ApiError(data.message ?? GENERIC, res.status, data.besoin)
  return data as T
}

export type Session = { csrf: string; email: string }

export const requestChallenge = (email: string) =>
  post<{ nonce: string }>('/api/login/challenge', { email })

export const sendSignature = (email: string, nonce: string, signature: string) =>
  post<{ pending: string }>('/api/login', { email, nonce, signature })

export const verifyCode = (pending: string, code: string) => { csrfNeuf = ''; return post<Session>('/api/login/verify', { pending, code }) }

export const logout = (csrf: string) => post<{ message: string }>('/api/logout', {}, csrf)

export async function currentSession(): Promise<Session | null> {
  csrfNeuf = ''
  try {
    const res = await fetch('/api/session', { credentials: 'same-origin' })
    return res.ok ? ((await res.json()) as Session) : null
  } catch {
    return null
  }
}

export const enrol = (email: string, token: string, publicKey: string) =>
  post<{ message: string }>('/api/enrol', { email, token, publicKey })

const get = <T>(path: string): Promise<T> => avecAppareil(() => getUneFois<T>(path))
async function getUneFois<T>(path: string): Promise<T> {
  let res: Response
  try {
    res = await fetch(path, { credentials: 'same-origin' })
  } catch {
    throw new ApiError('Connexion impossible. Vérifiez votre accès internet.', 0)
  }
  const data = await res.json().catch(() => ({}))
  if (!res.ok) throw new ApiError(data.message ?? GENERIC, res.status, data.besoin)
  return data as T
}

// catalogue : la page « Produits », ouverte par son propre bouton, à part des pages.
// blocs : page faite de blocs (site créé dans le panel) ; masque : absente du menu du site.
export type ManifestPage = { id: string; label: string; url?: string; catalogue?: boolean; blocs?: boolean; masque?: boolean }
// name et contact : configuration du panel (sites.yaml), absents si non renseignés.
export type Site = {
  pages: ManifestPage[]; name?: string; contact?: string
  constructeur?: boolean // site créé dans le panel, affiché par le panel
  id?: string; mode?: string; depot?: string; gerer?: boolean; adresse?: string
}
export type PageData = { id: string; label: string; url?: string; schema: import('./schema').Schema; content: unknown }

export const getSite = () => get<Site>(duSite('/api/site'))
export const getPage = (id: string) => get<PageData>(duSite(`/api/pages/${encodeURIComponent(id)}`))

const send = <T>(method: string, path: string, body: BodyInit, csrf: string, json: boolean): Promise<T> => avecAppareil(() => sendUneFois<T>(method, path, body, csrf, json))
async function sendUneFois<T>(method: string, path: string, body: BodyInit, csrf: string, json: boolean): Promise<T> {
  let res: Response
  try {
    res = await fetch(path, {
      method,
      credentials: 'same-origin',
      headers: { ...(json ? { 'Content-Type': 'application/json' } : {}), 'X-CSRF-Token': csrfNeuf || csrf },
      body,
    })
  } catch {
    throw new ApiError('Connexion impossible. Vérifiez votre accès internet.', 0)
  }
  const data = await res.json().catch(() => ({}))
  if (!res.ok) throw new ApiError(data.message ?? GENERIC, res.status, data.besoin)
  return data as T
}

export const savePage = (id: string, content: unknown, csrf: string) =>
  send<{ message: string }>('PUT', duSite(`/api/pages/${encodeURIComponent(id)}`), JSON.stringify(content), csrf, true)

export function uploadImage(file: File, csrf: string) {
  const form = new FormData()
  form.append('file', file)
  return send<{ path: string }>('POST', duSite('/api/uploads'), form, csrf, false)
}

export type HistoryEntry = { date: string; page: string; by?: string; id?: string; note?: string }
export const getHistory = () => get<{ entries: HistoryEntry[] }>(duSite('/api/history'))

// ——— Studio (v1.5) : sites, pages, versions, GitHub, comptes ———

const json = <T>(method: string, path: string, csrf: string, body: unknown = {}) => send<T>(method, path, JSON.stringify(body), csrf, true)
type Message = { message: string }

export type Options = { inscription: boolean; local: boolean }
export const getOptions = () => get<Options>('/api/options')
export const demanderCompte = (email: string) => post<Message>('/api/enrol/demande', { email })

export type Role = 'client' | 'createur' | 'admin'
export type ModePanel = 'fichiers' | 'github' | 'suivi' // suivi : site de sites.yaml, géré par l'administrateur
export type SiteVu = {
  id: string; nom: string; mode: ModePanel; depot?: string; branche?: string; proprietaire?: string
  adresse?: string; public: boolean; clients?: string[]; pages: number; cree?: string; constructeur: boolean
}
export type Modele = { id: string; nom: string; aide: string; coche?: boolean }
export type Moi = {
  email: string; role: Role; local: boolean
  sante?: boolean; verrou?: { possible: boolean; actif: boolean } // administrateur
  sites?: SiteVu[]; modeles?: Modele[]; designs?: { id: string; nom: string; design: import('./design').Design }[]; limites?: { sites: number }; github?: { login: string; appareil: boolean }
}
export const getMoi = () => get<Moi>('/api/moi')

export const supprimerMonCompte = (csrf: string) => json<Message>('DELETE', '/api/moi', csrf)

export type NouveauSite = {
  nom: string; mode: 'fichiers' | 'github'; theme?: string; pages?: { nom: string; modele: string }[]
  depot?: string; nouveau?: string; recuperer?: boolean
}
const site = (id: string) => `/api/sites/${encodeURIComponent(id)}`
export const creerSite = (s: NouveauSite, csrf: string) => json<{ id: string }>('POST', '/api/sites', csrf, s)
export function importerSite(nom: string, file: File, csrf: string) {
  const form = new FormData()
  form.append('nom', nom)
  form.append('file', file)
  return send<{ id: string }>('POST', '/api/sites/import', form, csrf, false)
}
export const reglerSite = (id: string, r: { nom?: string; public?: boolean }, csrf: string) => json<Message>('PATCH', site(id), csrf, r)
export const supprimerSite = (id: string, csrf: string) => json<Message>('DELETE', site(id), csrf)
export const urlExport = (id: string) => `${site(id)}/export`
export const lierGitHub = (id: string, l: { depot?: string; nouveau?: string; sens: 'envoyer' | 'recuperer' }, csrf: string) => json<Message>('POST', `${site(id)}/github`, csrf, l)
export const delierGitHub = (id: string, csrf: string) => json<Message>('DELETE', `${site(id)}/github`, csrf)
export const recupererGitHub = (id: string, csrf: string) => json<Message>('POST', `${site(id)}/recuperer`, csrf)

export const creerPage = (p: { nom: string; modele: string }, csrf: string) => json<{ id: string }>('POST', duSite('/api/pages'), csrf, p)
export const reglerPage = (id: string, r: { nom?: string; masque?: boolean; place?: number }, csrf: string) => json<Message>('PATCH', duSite(`/api/pages/${encodeURIComponent(id)}`), csrf, r)
export const supprimerPage = (id: string, csrf: string) => json<Message>('DELETE', duSite(`/api/pages/${encodeURIComponent(id)}`), csrf)
export const restaurer = (version: string, csrf: string) => json<Message>('POST', duSite(`/api/versions/${encodeURIComponent(version)}/restaurer`), csrf)

export type Rendu = { html: string; css: string }
// sur : page où montrer un design ou des infos du site en cours de réglage.
export const apercu = (page: string, contenu: unknown, csrf: string, sur = '') => json<Rendu>('POST', duSite('/api/apercu'), csrf, { page, contenu, sur })

export const connecterGitHub = (jeton: string, csrf: string) => json<{ login: string }>('PUT', '/api/github', csrf, { jeton })
export const oublierGitHub = (csrf: string) => json<Message>('DELETE', '/api/github', csrf)
export const getDepots = () => get<{ depots: { nom: string; prive: boolean }[] }>('/api/github/depots')
export const demarrerAppareil = (csrf: string) => json<{ code: string; adresse: string; pause: number }>('POST', '/api/github/appareil', csrf)
export const etatAppareil = (csrf: string) => json<{ etat: 'attente' | 'ok'; login?: string }>('POST', '/api/github/appareil/etat', csrf)

export type CompteVu = { email: string; role: Role; site?: string; actif: boolean; revoque: boolean; cree: string; connexion?: string }
export type Trace = { date: string; par: string; action: string; cible: string }
export const getComptes = () => get<{ comptes: CompteVu[]; journal: Trace[]; inscription: boolean }>('/api/comptes')
export type CodeRemis = { code: string; envoye: boolean }
export type RoleGerable = 'client' | 'createur'
export const creerCompte = (c: { email: string; role: RoleGerable; site?: string; envoyer: boolean }, csrf: string) => json<CodeRemis>('POST', '/api/comptes', csrf, c)
export const nouveauCode = (email: string, envoyer: boolean, csrf: string) => json<CodeRemis>('POST', '/api/comptes/code', csrf, { email, envoyer })
export const reglerCompte = (c: { email: string; role: RoleGerable; site?: string }, csrf: string) => json<Message>('POST', '/api/comptes/regler', csrf, c)
export const agirSurCompte = (action: 'couper' | 'deconnecter' | 'supprimer', email: string, csrf: string) => json<Message>('POST', `/api/comptes/${action}`, csrf, { email })
export const reglerInscription = (inscription: boolean, csrf: string) => json<Message>('PATCH', '/api/reglages', csrf, { inscription })

export const demanderConfirmation = (csrf: string) => json<{ pending: string }>('POST', '/api/login/confirmer', csrf)
export const confirmer = (pending: string, code: string, csrf: string) => json<Message>('POST', '/api/login/confirmer/code', csrf, { pending, code })
export const changerMaCle = (c: { nonce: string; signature: string; publicKey: string }, csrf: string) => json<Message>('POST', '/api/moi/cle', csrf, c)

// ——— Appareils et santé du serveur (v1.8) ———

export type DefiAppareil = { defi: string; domaine: string; ids: string[] }
export type AppareilVu = { nom: string; empreinte: string; synchro: boolean; cree: string; approuve?: string; vu?: string }
export const getAppareils = () => get<{ possible: boolean; verrou: boolean; appareils: AppareilVu[] }>('/api/appareils')
export const defiAppareil = (usage: 'ajouter' | 'ouvrir', csrf: string) => json<DefiAppareil>('POST', '/api/appareils/defi', csrf, { usage })
export const ajouterAppareil = (nom: string, defi: string, preuve: Preuve, csrf: string) => json<{ empreinte: string }>('POST', '/api/appareils', csrf, { nom, defi, preuve })
export const ouvrirAppareil = (defi: string, preuve: Preuve, csrf: string) => json<{ csrf: string }>('POST', '/api/appareils/ouvrir', csrf, { defi, preuve }).then((r) => { csrfNeuf = r.csrf })
export const fermerSessions = (csrf: string) => json<Message>('POST', '/api/moi/sessions/fermer', csrf)

type Jauge = { pris: number; total: number }
export type SiteSuivi = { nom: string; url: string; ajoute?: boolean; vu?: string; ok: boolean; code?: number; ms: number; erreur?: string; certificat?: string; heures: number[]; mois: number }
export type Probleme = { cle: string; grave: boolean; titre: string; quoi: string; action?: string; cible?: string }
export type Serveur = {
  date: string; allume: number; charge: number[]; coeurs: number; cpu: number; memoire: Jauge; swap: Jauge; disque: Jauge
  services: { nom: string; etat: string; depuis?: string; memoire?: number; relances: number }[]
  conteneurs: { nom: string; etat: string; texte: string; relancer: boolean }[]; docker: boolean
  sauvegardes: { nombre: number; derniere?: string; taille: number }; certificats: { nom: string; fin: string }[]
  paquets: { total: number; securite: number; redemarrer: boolean }; historique?: { t: number; cpu: number; mem: number; disque: number }[]
}
export type Sante = { problemes: Probleme[]; sites: SiteSuivi[]; serveur?: Serveur; relais: 'ok' | 'absent' | 'muet'; alertes: boolean; version: string; demarre: string }
export const getSante = () => get<Sante>('/api/sante')
/** Mise à jour en fond : ne réclame jamais l'appareil, la page garde ce qu'elle montre. */
export const relireSante = () => getUneFois<Sante>('/api/sante')
export const verifierSante = (csrf: string) => json<Sante>('POST', '/api/sante/verifier', csrf)
export const reglerSante = (r: { alertes: boolean } | { ajouter: { nom: string; url: string } } | { retirer: string }, csrf: string) => json<Message>('PATCH', '/api/sante', csrf, r)
export const essayerEmail = (csrf: string) => json<Message>('POST', '/api/sante/email', csrf)
export const defiServeur = (action: string, cible: string, csrf: string) => json<DefiAppareil>('POST', '/api/sante/defi', csrf, { action, cible })
export const agirServeur = (defi: string, preuve: Preuve, csrf: string) => json<Message & { action: string; cible: string; texte: string }>('POST', '/api/sante/agir', csrf, { defi, preuve })

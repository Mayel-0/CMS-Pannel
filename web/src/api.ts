export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
  ) {
    super(message)
  }
}

const GENERIC = 'Une erreur est survenue. Réessayez dans un instant.'

async function post<T>(path: string, body: unknown, csrf?: string): Promise<T> {
  let res: Response
  try {
    res = await fetch(path, {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json', ...(csrf ? { 'X-CSRF-Token': csrf } : {}) },
      body: JSON.stringify(body),
    })
  } catch {
    throw new ApiError('Connexion impossible. Vérifiez votre accès internet.', 0)
  }
  const data = await res.json().catch(() => ({}))
  if (!res.ok) throw new ApiError(data.message ?? GENERIC, res.status)
  return data as T
}

export type Session = { csrf: string; email: string }

export const requestChallenge = (email: string) =>
  post<{ nonce: string }>('/api/login/challenge', { email })

export const sendSignature = (email: string, nonce: string, signature: string) =>
  post<{ pending: string }>('/api/login', { email, nonce, signature })

export const verifyCode = (pending: string, code: string) =>
  post<Session>('/api/login/verify', { pending, code })

export const logout = (csrf: string) => post<{ message: string }>('/api/logout', {}, csrf)

export async function currentSession(): Promise<Session | null> {
  try {
    const res = await fetch('/api/session', { credentials: 'same-origin' })
    return res.ok ? ((await res.json()) as Session) : null
  } catch {
    return null
  }
}

export const enrol = (email: string, token: string, publicKey: string) =>
  post<{ message: string }>('/api/enrol', { email, token, publicKey })

async function get<T>(path: string): Promise<T> {
  let res: Response
  try {
    res = await fetch(path, { credentials: 'same-origin' })
  } catch {
    throw new ApiError('Connexion impossible. Vérifiez votre accès internet.', 0)
  }
  const data = await res.json().catch(() => ({}))
  if (!res.ok) throw new ApiError(data.message ?? GENERIC, res.status)
  return data as T
}

// catalogue : la page « Produits », ouverte par son propre bouton, à part des pages.
export type ManifestPage = { id: string; label: string; url?: string; catalogue?: boolean }
// name et contact : configuration du panel (sites.yaml), absents si non renseignés.
export type Site = { pages: ManifestPage[]; name?: string; contact?: string }
export type PageData = { id: string; label: string; url?: string; schema: import('./schema').Schema; content: unknown }

export const getSite = () => get<Site>('/api/site')
export const getPage = (id: string) => get<PageData>(`/api/pages/${encodeURIComponent(id)}`)

async function send<T>(method: string, path: string, body: BodyInit, csrf: string, json: boolean): Promise<T> {
  let res: Response
  try {
    res = await fetch(path, {
      method,
      credentials: 'same-origin',
      headers: { ...(json ? { 'Content-Type': 'application/json' } : {}), 'X-CSRF-Token': csrf },
      body,
    })
  } catch {
    throw new ApiError('Connexion impossible. Vérifiez votre accès internet.', 0)
  }
  const data = await res.json().catch(() => ({}))
  if (!res.ok) throw new ApiError(data.message ?? GENERIC, res.status)
  return data as T
}

export const savePage = (id: string, content: unknown, csrf: string) =>
  send<{ message: string }>('PUT', `/api/pages/${encodeURIComponent(id)}`, JSON.stringify(content), csrf, true)

export function uploadImage(file: File, csrf: string) {
  const form = new FormData()
  form.append('file', file)
  return send<{ path: string }>('POST', '/api/uploads', form, csrf, false)
}

export type HistoryEntry = { date: string; page: string; by?: string }
export const getHistory = () => get<{ entries: HistoryEntry[] }>('/api/history')

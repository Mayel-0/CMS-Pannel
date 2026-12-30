// Appareil de confiance (« passkey ») : la clé reste dans la puce de l'ordinateur, débloquée par Touch ID ou son code.
// Le serveur vérifie tout (internal/appareil) ; ici, on ne fait que transmettre.

export type Preuve = { id: string; clientData: string; authData: string; signature?: string; cle?: string }

const versTexte = (b: ArrayBuffer) => btoa(String.fromCharCode(...new Uint8Array(b))).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
const versOctets = (s: string) => Uint8Array.from(atob(s.replace(/-/g, '+').replace(/_/g, '/')), (c) => c.charCodeAt(0))

export const possible = () => typeof window.PublicKeyCredential === 'function' && Boolean(navigator.credentials)

export class Abandon extends Error {}

// Le navigateur répond pareil pour un refus, un délai passé ou un appareil absent : une seule phrase, qui dit quoi faire.
async function demander<T>(f: () => Promise<Credential | null>, lire: (c: PublicKeyCredential) => T): Promise<T> {
  let c: Credential | null
  try { c = await f() } catch (e) {
    if (e instanceof DOMException && e.name === 'InvalidStateError') throw new Error('Cet appareil est déjà enregistré.')
    throw new Abandon('Pas de réponse de l’appareil. Réessayez, ou utilisez l’ordinateur que vous avez enregistré.')
  }
  if (!c) throw new Abandon('Pas de réponse de l’appareil.')
  return lire(c as PublicKeyCredential)
}

/** Crée une clé sur cet appareil. */
export const creer = (d: { defi: string; domaine: string; ids: string[] }, email: string): Promise<Preuve> =>
  demander(() => navigator.credentials.create({
    publicKey: {
      challenge: versOctets(d.defi), rp: { id: d.domaine, name: 'Établi' },
      user: { id: crypto.getRandomValues(new Uint8Array(16)), name: email, displayName: email },
      pubKeyCredParams: [{ type: 'public-key', alg: -7 }], attestation: 'none', timeout: 90_000,
      authenticatorSelection: { authenticatorAttachment: 'platform', userVerification: 'required', residentKey: 'discouraged' },
      excludeCredentials: d.ids.map((id) => ({ type: 'public-key' as const, id: versOctets(id) })),
    },
  }), (c) => {
    const r = c.response as AuthenticatorAttestationResponse
    const cle = r.getPublicKey?.()
    if (!cle || r.getPublicKeyAlgorithm() !== -7) throw new Error('Ce navigateur ne sait pas faire. Essayez avec Safari ou Chrome à jour.')
    return { id: versTexte(c.rawId), clientData: versTexte(r.clientDataJSON), authData: versTexte(r.getAuthenticatorData()), cle: versTexte(cle) }
  })

/** Fait signer un défi par l'appareil : c'est là que Touch ID s'affiche. */
export const signer = (d: { defi: string; domaine: string; ids: string[] }): Promise<Preuve> =>
  demander(() => navigator.credentials.get({
    publicKey: { challenge: versOctets(d.defi), rpId: d.domaine, userVerification: 'required', timeout: 90_000, allowCredentials: d.ids.map((id) => ({ type: 'public-key' as const, id: versOctets(id) })) },
  }), (c) => {
    const r = c.response as AuthenticatorAssertionResponse
    return { id: versTexte(c.rawId), clientData: versTexte(r.clientDataJSON), authData: versTexte(r.authenticatorData), signature: versTexte(r.signature) }
  })

// La clé privée reste dans le navigateur : elle sert seulement à signer le défi.
const LOGIN_CONTEXT = 'cms-panel-login-v1\n'
const PEM_BODY = /-----BEGIN PRIVATE KEY-----([\s\S]+?)-----END PRIVATE KEY-----/

export class KeyError extends Error {}

function fromBase64(b64: string): Uint8Array<ArrayBuffer> {
  const bin = atob(b64)
  return Uint8Array.from(bin, (c) => c.charCodeAt(0))
}

function toBase64(bytes: ArrayBuffer): string {
  return btoa(String.fromCharCode(...new Uint8Array(bytes)))
}

export async function importPrivateKey(pem: string): Promise<CryptoKey> {
  const match = PEM_BODY.exec(pem)
  if (!match) throw new KeyError('Ce fichier n’est pas une clé privée valide.')
  try {
    const der = fromBase64(match[1].replace(/\s+/g, ''))
    return await crypto.subtle.importKey('pkcs8', der, 'Ed25519', false, ['sign'])
  } catch {
    throw new KeyError(
      'Cette clé n’a pas pu être lue. Vérifiez le fichier, ou essayez avec un navigateur à jour.',
    )
  }
}

// Même message que côté serveur : accounts.SignedMessage.
export async function signChallenge(key: CryptoKey, nonce: string): Promise<string> {
  const data = new TextEncoder().encode(LOGIN_CONTEXT + nonce)
  return toBase64(await crypto.subtle.sign('Ed25519', key, data))
}

function toPem(label: string, der: ArrayBuffer): string {
  const lines = toBase64(der).match(/.{1,64}/g) ?? []
  return `-----BEGIN ${label}-----\n${lines.join('\n')}\n-----END ${label}-----\n`
}

export type KeyPairPem = { publicKey: string; privateKey: string }

// Paire Ed25519 créée dans le navigateur, aux formats attendus par le serveur (PKIX / PKCS#8).
export async function generateKeyPair(): Promise<KeyPairPem> {
  const pair = await crypto.subtle.generateKey('Ed25519', true, ['sign', 'verify'])
  return {
    publicKey: toPem('PUBLIC KEY', await crypto.subtle.exportKey('spki', pair.publicKey)),
    privateKey: toPem('PRIVATE KEY', await crypto.subtle.exportKey('pkcs8', pair.privateKey)),
  }
}

export async function ed25519Supported(): Promise<boolean> {
  try {
    await crypto.subtle.generateKey('Ed25519', false, ['sign', 'verify'])
    return true
  } catch {
    return false
  }
}

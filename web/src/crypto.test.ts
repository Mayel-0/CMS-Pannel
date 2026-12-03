// @vitest-environment node
import { generateKeyPairSync, verify } from 'node:crypto'
import { describe, expect, it } from 'vitest'
import { createPublicKey } from 'node:crypto'
import { ed25519Supported, generateKeyPair, importPrivateKey, KeyError, signChallenge } from './crypto'

describe('crypto', () => {
  it('signe le défi de façon vérifiable par la clé publique', async () => {
    const { publicKey, privateKey } = generateKeyPairSync('ed25519')
    const pem = privateKey.export({ type: 'pkcs8', format: 'pem' }) as string

    const sig = await signChallenge(await importPrivateKey(pem), 'abc')

    const ok = verify(null, Buffer.from('cms-panel-login-v1\nabc'), publicKey, Buffer.from(sig, 'base64'))
    expect(ok).toBe(true)
  })

  it('refuse un fichier qui n’est pas une clé privée', async () => {
    await expect(importPrivateKey('bonjour')).rejects.toBeInstanceOf(KeyError)
  })

  it('refuse une clé privée corrompue', async () => {
    const bad = '-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----'
    await expect(importPrivateKey(bad)).rejects.toBeInstanceOf(KeyError)
  })

  it('génère une paire au format PEM que le serveur sait relire', async () => {
    const { publicKey, privateKey } = await generateKeyPair()

    expect(createPublicKey(publicKey).asymmetricKeyType).toBe('ed25519')
    const sig = await signChallenge(await importPrivateKey(privateKey), 'n')
    const ok = verify(null, Buffer.from('cms-panel-login-v1\nn'), createPublicKey(publicKey), Buffer.from(sig, 'base64'))
    expect(ok).toBe(true)
  })

  it('détecte la prise en charge d’Ed25519', async () => {
    expect(await ed25519Supported()).toBe(true)
  })
})

# Dossier pour la revue de sécurité (Quentin)

À lancer par Maël avant l'ouverture au 2e client. Périmètre : le panel (`CMS-Pannel`), pas les sites clients.

## Routes
| Route | Accès | Rôle |
|---|---|---|
| `POST /api/enrol` | public, limité (5/min/IP Nginx + limite par adresse) | importe la clé publique avec le jeton d'enrôlement (usage unique, 72 h) |
| `POST /api/login/challenge` | public, limité | défi à signer (réponse identique si le compte n'existe pas) |
| `POST /api/login` | public, limité | preuve de la clé, puis envoi du code à 6 chiffres |
| `POST /api/login/verify` | public, limité | code (10 min, 3 essais, blocage 15 min) puis cookie de session 8 h |
| `POST /api/logout`, `GET /api/session` | session | fin de session, jeton CSRF |
| `GET /api/site`, `GET/PUT /api/pages/{id}` | session (+ CSRF en écriture) | contenu du **site du compte** |
| `POST /api/uploads`, `GET /api/uploads/{name}` | session (+ CSRF) | images (jpeg/png, 5 Mio, 16 Mpx, nom aléatoire) |
| `GET /api/history` | session | journal en lecture du site du compte |
| `GET /healthz` | public | état |
| CLI `panel account create\|revoke\|reissue` | accès shell à la VM seulement | seule gestion des comptes, aucune inscription |

## Modèle de menaces (court)
| Menace | Parade |
|---|---|
| Vol de session / XSS | cookie `HttpOnly`, `Secure`, `SameSite=Strict`, CSP, texte brut, CSRF sur les écritures |
| Compte d'un client A lit/écrit le site B | le site vient de la **session**, jamais de la requête ; registre `sites.yaml` ; tests d'isolation |
| Vol de la base `accounts.db` | clés publiques seulement (aucune clé privée), jetons d'enrôlement hachés, droits `600`, sauvegardes chiffrées hors VM |
| Clé client perdue/volée | `account reissue` : ancienne clé et sessions invalidées, nouveau jeton à usage unique de 72 h |
| Force brute sur le code | 3 essais, blocage 15 min, limitation Nginx |
| Énumération de comptes / spam d'emails | message d'échec unique, défi identique, limitation Nginx |
| Écriture hors contenu / suppression | chemins `content/**` et `uploads/**` seulement, aucune suppression, validation par schéma, branche de preview |
| Upload malveillant | réencodage image, types limités, taille et pixels bornés, nom aléatoire |
| Panel compromis | utilisateur système dédié sans shell, `ProtectSystem=strict`, `ReadWritePaths` limité |

Limites connues : blocages en mémoire (un redémarrage les lève) ; les sessions, elles, sont gardées dans `accounts.db` (empreinte SHA-256 du jeton seulement, jeton CSRF dérivé du jeton, purge à l'expiration) et survivent à un redémarrage (MAEL-450) ; réimport possible d'une ancienne clé publique par un détenteur de jeton ; sauvegarde protégée par une passphrase partagée (pas de clé asymétrique).

## Résultats des tests d'isolation entre deux comptes
Tests Go de `internal/api/isolation_test.go` (deux sites réels, un compte par site), tous passants :
- `TestEachAccountSeesOnlyItsOwnSite` : chaque compte ne voit que son contenu.
- `TestSiteIdentifierInRequestIsIgnored` : en-têtes, paramètres et `Host` falsifiés sans effet.
- `TestWriteGoesToOwnSiteOnly` : une écriture n'atteint que le site du compte.
- `TestPageOfAnotherSiteIsNotReachable` : pas d'accès aux pages de l'autre site.
- `TestUnknownOrMissingAccountIsRejected` : compte inconnu ou absent refusé.
- `TestUploadsAreIsolatedBetweenSites` : images isolées par site.

Réémission : `TestReissuedAccountRefusesOldKeyAndOldSession`, `TestReissuedTokenIsSingleUseAndExpires`, `TestSessionAndPendingCodeDieWhenValidatorRefuses`.

Relancer : `go test ./... && (cd web && npm test)`.

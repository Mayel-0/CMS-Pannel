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
| `GET /api/options` | public | inscription ouverte ou non, version locale ou non |
| `POST /api/enrol/demande` | public, limité | inscription d'un créateur (code envoyé à l'adresse) |
| `GET /s/{site}/…` | public | site créé dans le panel, seulement s'il est mis en ligne par l'administrateur |
| `GET /api/moi`, `POST /api/apercu` | session | rôle et sites du compte ; aperçu d'un brouillon, rien n'est écrit |
| `/api/sites…`, `POST/PATCH/DELETE /api/pages…`, `POST /api/versions/{v}/restaurer`, `/api/github…`, `DELETE /api/moi` | session créateur ou administrateur (+ CSRF) | studio, sur ses propres sites |
| `POST /api/login/confirmer`, `…/confirmer/code` | session (+ CSRF), limité | nouveau code avant une action sensible, valable 15 min dans cette session |
| `POST /api/moi/cle` | session (+ CSRF), code récent, signature de l'ancienne clé | changer sa propre clé |
| `GET /api/comptes` | session administrateur | comptes, dernières actions, état des inscriptions |
| `POST /api/comptes`, `/api/comptes/{code,couper,deconnecter,regler,supprimer}`, `PATCH /api/reglages` | session administrateur (+ CSRF), code récent | gérer les comptes ; refusé sur un compte administrateur |
| `GET /healthz` | public | état |
| CLI `panel sauvegarde` | accès shell | copie vérifiée de la base |
| CLI `panel account create\|revoke\|reissue\|role` | accès shell à la VM seulement | seule façon de donner le rôle administrateur |

### Routes ajoutées en v1.8
| Route | Qui | Garde |
|---|---|---|
| `POST /api/appareils/defi`, `/ouvrir` | connecté | défi à usage unique, lié à la session ; seules routes ouvertes à un administrateur sans appareil, avec `/api/session`, `/api/logout` et les photos (`GET /api/uploads/…`) |
| `GET`, `POST /api/appareils` | administrateur | ajout : code récent ; ne vaut rien avant l'approbation au terminal |
| `GET /api/sante`, `POST /verifier` | administrateur | lecture |
| `PATCH /api/sante`, `POST /email`, `POST /api/moi/sessions/fermer` | administrateur (sessions : tous) | code récent et appareil récent |
| `POST /api/sante/defi`, `/agir` | administrateur | code récent, puis signature vérifiée par le gardien |

Le verrou est posé dans `auth.Protect` : une route ajoutée plus tard est fermée par défaut (`TestSansAppareilRienNeSOuvre` lit la liste des routes dans le code).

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

# Sécurité du panel : durcissement serveur

## Clés des clients
- Serveur : clés **publiques** uniquement (`accounts.db`, colonne `public_key`).
- PC de Maël : clés privées dans `06_Cles-Clients/` (jamais copié sur le serveur ni dans Git).
- Une ancienne base contenant la colonne `private_key` est nettoyée automatiquement à l'ouverture du panel (la colonne est supprimée avec ses valeurs). Penser à écraser les anciennes sauvegardes de `accounts.db`.

## Verrou d'appareil et gardien (v1.8)
Voir [`SANTE.md`](SANTE.md). En bref : le compte administrateur ne s'ouvre qu'avec un ordinateur approuvé au terminal ; le panel n'a toujours aucun pouvoir sur le serveur, un gardien enfermé vérifie lui-même chaque signature. Sans appareil enregistré, la connexion reste clé + code : **l'enregistrer juste après la mise en ligne**.

## Service enfermé et sauvegarde (v1.7)
- `scripts/cms-panel-durcissement.conf` : mémoire (380 Mo) et processeur limités, appels système filtrés, ni clés TLS, ni Docker, ni PostgreSQL, ni réseau privé, ni métadonnées du cloud. Note `systemd-analyze security` : de 8,3 à environ 1,8.
- `/etc/cms-panel.env` en `600 root:root` : systemd le lit, le panel ne peut pas l'ouvrir.
- `cms-sauvegarde.timer`, chaque nuit : base (copie vérifiée), sites, versions, contenu suivi, dans `/var/backups/cms` (root seul, 14 jours). Cela protège d'une erreur, pas de la perte du serveur : garder aussi la copie sur le Mac.
- Restaurer : arrêter le panel, extraire l'archive voulue, remettre `accounts.db` (`cms:cms`, `600`), `sites/` et `versions/`, redémarrer.

## Permissions Unix (VM)
Utilisateur dédié sans shell, qui n'écrit que dans `content/` et `uploads/` des sites :

```sh
sudo useradd --system --no-create-home --shell /usr/sbin/nologin panel
sudo chown -R panel:panel /var/www/<client>/content /var/www/<client>/uploads
sudo chmod -R u=rwX,g=rX,o= /var/www/<client>/content /var/www/<client>/uploads
sudo chown panel:panel /var/lib/panel/accounts.db && sudo chmod 600 /var/lib/panel/accounts.db
```

- `current/` (build du site) : propriétaire `root`, lecture seule pour `panel` et Nginx.
- Nginx lit via le groupe (`www-data` ajouté au groupe `panel`), n'écrit nulle part.
- Le service systemd tourne avec `User=panel`, `NoNewPrivileges=true`, `ProtectSystem=strict` et `ReadWritePaths=` limité à `content/`, `uploads/` et au dossier de la base.

## Rotation et réémission de jeton
- **Depuis le panel (v1.6)** : « Comptes », Gérer, « Donner une nouvelle clé ». Même effet que la commande ci-dessous, qui reste le secours, et le seul moyen pour un compte administrateur sans clé.
- Clé client perdue ou compromise, ou compte révoqué : `panel account reissue -email client@exemple.fr` (même `-db` que le panel).
  - L'ancienne clé publique est effacée, le compte est rouvert et lié au **même site** (aucun changement de site possible).
  - Toutes les sessions et tous les codes en cours du compte sont invalidés immédiatement (le panel contrôle la « génération » du compte à chaque requête, y compris pour un panel déjà démarré).
  - Un nouveau jeton d'enrôlement est affiché une seule fois : usage unique, valable 72 h. Le remettre au client, qui importe sa nouvelle paire de clés.
  - Limite : rien n'empêche techniquement de ré-importer l'ancienne clé ; générer une nouvelle paire sur le PC de Maël.
- Les jetons d'enrôlement des nouveaux comptes (`account create`) expirent aussi après 72 h ; pour en obtenir un autre, utiliser `reissue`.
- Secrets (SMTP, jetons) : variables d'environnement, à renouveler chez le fournisseur puis redémarrer le service.

## Sauvegarde de `accounts.db`
Script `scripts/backup-accounts.sh`, **lancé chaque jour sur le Mac de Maël** (la VM ne détient ni la copie ni la passphrase) :
1. Sur la VM : copie cohérente (`VACUUM INTO`) dans un dossier temporaire privé, lue par SSH puis effacée.
2. Sur le Mac : chiffrement AES-256 (`openssl`, PBKDF2) avec une passphrase stockée dans un fichier `600` (copie dans Bitwarden), écriture en `600` dans un dossier `700` hors dépôt Git (`*.enc` est ignoré par Git).
3. Rétention : 30 jours (`KEEP_DAYS`), les plus anciennes sont supprimées.

Exemple launchd/cron (tous les jours à 3 h) :
```sh
0 3 * * * PANEL_SSH="ssh -i ~/.ssh/panel-backup panel@<vm>" BACKUP_DIR="$HOME/Backups/panel" PASS_FILE="$HOME/.panel-backup-pass" /chemin/CMS-Pannel/scripts/backup-accounts.sh
```
L'utilisateur SSH de sauvegarde doit pouvoir lire `accounts.db` et avoir `sqlite3` ; une clé SSH dédiée, limitée à cette commande, est préférable.

### Restauration (testée de bout en bout)
```sh
PASS_FILE=~/.panel-backup-pass scripts/restore-accounts.sh ~/Backups/panel/accounts-<date>.db.enc /tmp/accounts-restaure.db
```
Le script déchiffre, refuse d'écraser un fichier existant, vérifie l'intégrité SQLite et affiche le nombre de comptes. Remise en place sur la VM :
```sh
sudo systemctl stop panel
scp /tmp/accounts-restaure.db <vm>:/tmp/ && ssh <vm> 'sudo install -o panel -g panel -m 600 /tmp/accounts-restaure.db /var/lib/panel/accounts.db && rm /tmp/accounts-restaure.db'
sudo systemctl start panel
```
Les sessions sont dans la base : celles de la sauvegarde encore valides (moins de 8 h, compte non réémis) restent ouvertes, les autres doivent se reconnecter. Supprimer ensuite la copie en clair sur le Mac. Essai réalisé : sauvegarde d'une base de test via `PANEL_SSH="sh -c"`, restauration (2 comptes retrouvés), mauvaise passphrase refusée sans fichier laissé, passphrase en `644` refusée.

## Studio et inscription (v1.5)
- **Accès** : une seule règle, `studio.Acces`, testée dans `cmd/panel/studio_test.go` (créateur contre créateur, contre vrai client, contre administrateur ; client contre tous).
- **Inscription** : sous `/api/enrol/`, donc limitée par Nginx comme la connexion. Une adresse = un email par 10 min, 40 par jour pour tout le panel. Réponse et temps de réponse identiques que l'adresse existe ou non. Fermer : « Comptes », « Inscriptions ».
- **Jetons GitHub** : chiffrés avec `coffre.key` (600, propriétaire `cms`), clé à sauvegarder **à part** de `accounts.db`. Clé perdue : les jetons sont illisibles, il suffit de les recoller.
- **Contenu venu d'ailleurs** (.zip, dépôt) : seulement `content/**.json` et photos JPEG/PNG, tailles bornées après décompression, schémas sans référence extérieure (ni fichier du serveur, ni réseau).
- **HTML des sites créés** : tout est échappé, liens limités à http(s), email et téléphone, aucun script. L'aperçu est un cadre sans script ; les pages publiques (`/s/…`) ont leur propre politique (`default-src 'none'`, `sandbox`).
- **Effacement** : un créateur peut supprimer son compte et ses sites. L'administrateur voit les sites des créateurs, et l'écran d'inscription le dit.

## Actions sensibles (v1.6)
- Créer un compte, donner une clé, changer un rôle, couper, supprimer, ouvrir les inscriptions, changer sa clé : une session ne suffit pas, il faut un code à 6 chiffres saisi depuis moins de 15 min. Un poste laissé ouvert ou un cookie volé ne permet donc pas de prendre les comptes.
- Changer sa clé demande en plus la signature de l'ancienne. La clé privée ne quitte jamais le navigateur.
- Rôle administrateur : jamais donné ni retiré par le panel.
- Chaque action est notée (date, auteur, action, compte) dans `accounts.db`, en `600`.

Deuxième audit, plus poussé, le soir même : [AUDIT.md](AUDIT.md).

## Premier audit du 27/12/2026 (méthode de Max, copie locale, rien sur le serveur en ligne)
37 attaques rejouées après correction, aucune ne passe : accès croisés, élévation de rôle, champs en trop, CSRF, rejeu de code, force brute, chemins, archives piégées, SSRF, XSS, injection dans les emails, DNS rebinding. Cinq défauts trouvés et corrigés. Quatre viennent de la v1.5 (ouverture aux créateurs) ; celui des photos existait déjà en v1.4.1, pour un client connecté :

| Défaut | Gravité | Correction |
|---|---|---|
| Schéma JSON à développement exponentiel : un créateur bloquait un cœur du serveur | haute | coût maximal calculé avant d'accepter un schéma (`internal/api/cout.go`) |
| Schéma récursif sans fin | haute | idem |
| Expression régulière très lente dans un schéma | haute | idem, motifs bornés |
| 12 grandes photos en même temps : environ 800 Mo de mémoire | moyenne | une image décodée à la fois |
| Le temps de réponse de l'inscription révélait les adresses connues | faible | traitement en arrière-plan, délai aléatoire |

Non couvert : le serveur réel (Nginx, pare-feu, TLS) et le vrai GitHub.

## Serveur
Voir `docs/nginx-panel.conf.example` (domaine `edit.mael-llado.com`) :
- HTTPS uniquement (80 → 301), TLS 1.2/1.3, HSTS, `nosniff`, `X-Frame-Options: DENY`, CSP, `Referrer-Policy`, pas de version Nginx.
- Limitation de débit : 5 requêtes/min par IP (rafale de 5) sur `/api/login*` (défi, clé, envoi et vérification de code) et `/api/enrol` ; 10 req/s sur le reste. Un test (`cmd/panel/nginx_test.go`) empêche de retirer ces protections de l'exemple.
- Cookie de session posé par le panel : `HttpOnly`, `Secure`, `SameSite=Strict`, 8 h (test `TestCookieFlags`). Écritures protégées par jeton CSRF.
- Si le panel passe par Cloudflare Tunnel, garder la règle « HTTPS uniquement » et la limitation de débit côté Nginx (l'IP vue est alors celle du tunnel : configurer `real_ip_header CF-Connecting-IP`).

## Avant le 2e client
Revue de sécurité (Quentin, à lancer par Maël) : séparation stricte compte/site, chemins autorisés, upload d'images. Dossier prêt : [REVUE-SECURITE.md](REVUE-SECURITE.md).

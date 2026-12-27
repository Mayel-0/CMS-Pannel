<img src="design/logo/symbole.svg" alt="" width="72">

# Établi (CMS-Pannel)

Un CMS léger, sans base de données de contenu : on crée un site bloc par bloc, ou on modifie le contenu d'un site React existant. Les textes sont des fichiers JSON, versionnés dans un dossier ou dans un dépôt GitHub.

Un seul programme Go sert l'API et l'interface React. Connexion sans mot de passe : un fichier de clé (Ed25519) et un code à usage unique.

## Essayer sur son ordinateur

Il faut [Go](https://go.dev/dl/) 1.26 et [Node](https://nodejs.org) 22, puis :

```sh
git clone https://github.com/Mayel-0/CMS-Pannel.git
cd CMS-Pannel
make local
```

Ouvrez http://localhost:8080 et cliquez sur « Créer un compte ». Les codes s'affichent dans le terminal : aucun email, aucun serveur, aucun compte ailleurs. Vos sites sont rangés dans `donnees-cms/`. Guide pas à pas : [`docs/UTILISER-EN-LOCAL.md`](docs/UTILISER-EN-LOCAL.md).

## Ce qu'on peut faire

- **Créer un site** : choisir ses pages (accueil, contact, produits, services…) et une ambiance, puis remplir 16 sortes de blocs (titre, texte, photo, cartes, étiquettes, produits, galerie…) avec l'aperçu à côté.
- **Choisir où il s'enregistre** : directement en fichiers, avec des versions et un retour en arrière, ou dans un dépôt GitHub, un commit par enregistrement. On peut passer de l'un à l'autre.
- **Reprendre un site existant** depuis un dépôt ou une archive `.zip`, s'il suit la [méthode JSON](docs/METHODO-SITE-DYNAMIQUE.md).
- **Repartir avec** : l'export contient les pages HTML prêtes à héberger et tout le contenu.
- **Confier un site à un client** : il modifie ses textes et ses photos, sans voir GitHub ni pouvoir casser la structure.
- **Gérer les comptes depuis le panel** : créer, redonner une clé, changer de site, déconnecter, couper, fermer les inscriptions. Chaque action sensible redemande un code.

## Comment c'est fait

```
cmd/panel/          démarrage : serveur, version locale, comptes en ligne de commande
internal/studio/    qui a accès à quoi, sites, pages, versions, GitHub, export
internal/blocs/     schéma des blocs, modèles de pages, rendu HTML et CSS
internal/github/    API GitHub (commits sans clone ni programme git)
internal/versions/  versions en fichiers · internal/coffre/ chiffrement des jetons
internal/photo/     nettoyage des images venues d'ailleurs
internal/api/       lecture et écriture des pages, validation JSON Schema, images
internal/publish/   publication Git des sites clients suivis
internal/auth/      clé + code, sessions, CSRF · internal/accounts/ comptes (SQLite)
web/                interface React + TypeScript (Vite, sans bibliothèque d'interface)
```

Les formulaires de l'éditeur sont générés depuis les schémas JSON : ajouter un champ ou un bloc ne demande pas de toucher à l'éditeur.

## Commandes

| Commande | Effet |
|---|---|
| `make local` | construit et lance la version locale |
| `make build` | construit l'interface puis `bin/panel`, qui l'embarque |
| `make test` | tests de l'interface et du serveur (lancer `make build` une fois avant) |
| `make securite` | failles des dépendances, accès concurrents, essais aléatoires |
| `make release` | un programme par système dans `dist/` (Mac, Linux, Windows) |

## Documentation

| Besoin | Fichier |
|---|---|
| Installer et utiliser la version locale | [`docs/UTILISER-EN-LOCAL.md`](docs/UTILISER-EN-LOCAL.md) |
| Rôles, modes d'enregistrement, GitHub, versions, réglages du serveur | [`docs/STUDIO.md`](docs/STUDIO.md) |
| Rendre un site React dynamique (JSON, schémas, Nginx), ajouter un bloc | [`docs/METHODO-SITE-DYNAMIQUE.md`](docs/METHODO-SITE-DYNAMIQUE.md) |
| Sécurité : ce qui est protégé, et comment | [`docs/SECURITE.md`](docs/SECURITE.md), [`docs/REVUE-SECURITE.md`](docs/REVUE-SECURITE.md) |
| Logo, favicon, règles d'usage | [`design/logo/LISEZ-MOI.md`](design/logo/LISEZ-MOI.md) |
| Dernier audit : attaques essayées et résultats | [`docs/AUDIT.md`](docs/AUDIT.md) |
| Décisions prises et pourquoi | [`docs/DECISIONS.md`](docs/DECISIONS.md) |
| Restaurer le site d'un client suivi | [`docs/RESTAURATION.md`](docs/RESTAURATION.md) |

## Règles du dépôt

- Documentation technique ou utile : dans `docs/`, avec une ligne dans le tableau ci-dessus.
- Éléments temporaires (tickets, organisation) : en local dans `multica-context/`, ignoré par Git.
- Secrets (clés, `.env`, identifiants) : jamais dans le dépôt, tous listés dans `.gitignore`.

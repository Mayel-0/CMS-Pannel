# CMS-Pannel

Panel d'administration léger et sécurisé : un client modifie le contenu de son site (JSON versionné avec Git), sans base de données de contenu. Un seul programme Go sert l'API et l'interface React.

## Où trouver quoi

| Besoin | Fichier |
|---|---|
| Connaître les décisions validées (connexion, commit, refus par email, annulation, clés) | [`docs/DECISIONS.md`](docs/DECISIONS.md) |
| Rendre un site client dynamique (JSON, schémas, Nginx) | [`docs/METHODO-SITE-DYNAMIQUE.md`](docs/METHODO-SITE-DYNAMIQUE.md) |

## Règles du dépôt

- Documentation technique ou utile à Maël et aux clients : dans `docs/`, avec une ligne dans le tableau ci-dessus.
- Éléments temporaires (suivi de tickets, décisions d'organisation ou d'argent) : en local dans `multica-context/`, ignoré par Git.
- Secrets (clés, `.env`, identifiants) : jamais dans le dépôt, tous listés dans `.gitignore`.

# Studio : comptes, sites, GitHub, versions (v1.5)

## Qui voit quoi

| | Client | Créateur | Administrateur |
|---|---|---|---|
| Comment il arrive | créé par l'administrateur, relié à UN site | s'inscrit seul | ligne de commande seulement |
| Ce qu'il voit | son site, directement dans l'éditeur | les sites qu'il a créés | tous les sites, et l'écran « Comptes » |
| Modifier textes et photos | oui | oui | oui |
| Créer un site, des pages, revenir à une version | non | oui, sur les siens | oui |
| GitHub | ne voit rien | son propre compte | son propre compte |
| Rendre un site public sur le panel | non | non (il peut l'exporter) | oui |

Tout passe par une seule fonction, `studio.Acces` (`internal/studio/studio.go`). Le rôle est relu dans la base à chaque requête. Un site interdit répond comme un site qui n'existe pas.

Relier un vrai client : « Comptes », son email, son site. Le code d'activation s'affiche une fois ; le client le saisit sur « Première connexion » et sa clé est créée chez lui. Il ne peut pas changer de site.

**Limites d'un compte créateur en ligne** : 2 sites, 25 Mo de photos et 1 Mo de textes par site, 30 versions, 100 sites en tout, 40 inscriptions par jour. Elles sont dans `LimitesCreateur` et `signupPerDay`. Pas de limite en local pour le propriétaire.

## Où s'enregistre un site

| Mode | À chaque enregistrement |
|---|---|
| Fichiers | écrit `content/` sur le disque, puis garde une version |
| GitHub | crée d'abord un commit dans le dépôt ; s'il échoue, rien ne change ici. Puis comme en mode Fichiers |
| Suivi (`sites.yaml`) | circuit d'avant la v1.5, inchangé : branche `client/…`, garde-fous, fusion sur `main` |

Revenir à une version est un nouvel enregistrement (et un nouveau commit) : rien n'est effacé de l'historique.

**Personne n'est écrasé.** Si un texte a changé sur GitHub entre-temps, l'enregistrement est refusé et le panel propose « Récupérer depuis GitHub ». Jamais de push forcé. Les autres fichiers du dépôt (code du site) ne sont ni lus ni touchés.

## GitHub

Deux façons de se connecter :

1. **Jeton collé dans le panel.** Sur GitHub : Settings, Developer settings, Fine-grained tokens. Choisir seulement le dépôt du site, droit **Contents : Read and write**. Pour que le panel crée le dépôt lui-même : tous les dépôts, avec **Administration : Read and write** en plus.
2. **Bouton « Se connecter avec GitHub ».** Il apparaît si `CMS_GITHUB_CLIENT_ID` est défini. À faire une fois : sur GitHub, Settings, Developer settings, OAuth Apps, New OAuth App, cocher **Enable Device Flow**, puis copier le *Client ID* (public, il n'y a pas de secret à garder). Ce mode donne accès à tous les dépôts du compte ; le jeton limité est plus prudent.

Le jeton est chiffré (AES-256-GCM, lié au compte) avec `coffre.key`, n'est jamais renvoyé au navigateur ni écrit dans un journal.

## Pages et blocs

Une page est un fichier `content/<page>.json` : `{ "titre", "description", "blocs": [{ "id", "type", … }] }`. Les blocs, leurs champs et leurs limites sont décrits dans `internal/blocs/assets/page.schema.json`, les infos communes dans `site.schema.json`. Le HTML vient de `site.gohtml` et la feuille de `site.css`. Pour ajouter un bloc : voir la [méthode](METHODO-SITE-DYNAMIQUE.md#11-ajouter-un-bloc-v15).

Un site créé ici se reprend dans du code React plus tard : ce sont les mêmes JSON que ceux de la méthode.

**Un site React suivi (Croustill' Pizza) ne reçoit pas de pages ni de blocs depuis le panel** : c'est son code qui décide de ce qu'il affiche.

## Réglages du serveur

| Variable | Rôle |
|---|---|
| `CMS_SIGNUP=1` | ouvre l'inscription. Absent ou autre valeur : fermée |
| `CMS_URL` | adresse du panel, pour le lien dans l'email d'activation |
| `CMS_GITHUB_CLIENT_ID` | active le bouton « Se connecter avec GitHub » |
| `CMS_GIT_TOKEN`, `CMS_ALERT_TO`, `CMS_SMTP_*` | inchangés (sites suivis, emails) |

`-data DOSSIER` : où ranger les sites créés (par défaut, à côté de `accounts.db`).

```sh
panel account role -email vous@exemple.fr -role admin     # donner ou retirer un rôle
panel account create -email x@y.fr -role createur         # compte sans inscription ouverte
```

**À sauvegarder** : `accounts.db`, `coffre.key` (à part), `sites/` et `versions/`. Le script `backup-accounts.sh` ne copie que la base.

## Essais

`CMS_DEMO=8123 go test ./cmd/panel -run TestServeurDemo -timeout 0` lance le panel avec un faux GitHub (jeton `ghp_jeton_de_test_0123456789`) et des données jetables. Les emails se lisent sur `/essai/email?a=adresse`.

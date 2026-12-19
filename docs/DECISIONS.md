# Décisions validées

Dernière mise à jour : 3 décembre 2026.

## Connexion
- Comptes créés **à la main** par Maël, aucune inscription.
- Le client génère sa paire de clés ; seule la **clé publique** est envoyée au serveur à la première connexion (avec le jeton d'enrôlement).
- Ensuite : preuve de possession de la clé par **défi signé** (la clé privée ne circule jamais), puis **code à 6 chiffres par email**.
- Code : 10 min de validité, 3 essais, blocage 15 min. Session : 8 h.
- **Clé privée : jamais sur le serveur** (décision de Maël, 3 décembre 2026). Elle est conservée sur son PC, dossier `06_Cles-Clients/AAAA_Nom-Client/`, et dans Bitwarden. Le serveur (VM Oracle) n'a que les clés publiques : un vol de la base ne donne aucune clé utilisable, donc pas de clé maîtresse à gérer.
- Perte de clé par un client : nouvelle paire générée sur le PC de Maël, clé publique remplacée sur le serveur (compte révoqué ; réémettre un jeton n'existe pas encore, voir `docs/SECURITE.md`).
- Fuite d'une clé privée client : révoquer le compte (`Revoke`), puis nouvelle paire (réémission de jeton à prévoir).
- Permissions Unix : voir `docs/SECURITE.md`.

## Enregistrement et publication
- Chaque enregistrement part sur une **branche de preview** `client/AAAA-MM-JJ-HHMM`, un commit par page.
- Une automatisation vérifie (schéma valide, chemins `content/**` et `uploads/**` seulement, aucune suppression) puis **fusionne sur `main`**.
- **Refus ou erreur** : la branche est conservée, Maël reçoit un **email**, et le client voit un message disant que l'erreur a été transmise à Maël et qu'il s'en occupe au plus vite.
- Envoi des emails par SMTP. **V0 : Gmail** avec mot de passe d'application (idéalement un compte dédié). Cible plus tard : domaine `mael-llado.com` via Resend. Seules les variables d'environnement changent.

## Interface et domaine
- **Texte brut** seulement en V0 (pas d'éditeur enrichi).
- Domaine du panel : **`edit.mael-llado.com`** (`admin.` est déjà utilisé). À confirmer avant la configuration Nginx et Cloudflare.

## Bouton « Annuler »
- Il s'agit d'**annuler les modifications en cours sur la page affichée** (avant enregistrement) : le formulaire revient aux données actuelles, rien n'a été envoyé.
- Ce n'est pas un retour arrière sur Git. La restauration d'une version déjà publiée reste réservée à Maël ([procédure](RESTAURATION.md)). Le client voit seulement un journal en lecture (`GET /api/history`).

## Hébergement et dépôts
- Le CMS est un panel **unique et générique** : il route chaque requête vers le site du compte connecté. Le site du client reste en ligne séparément.
- Base des comptes (SQLite) hébergée sur le serveur Oracle de Maël.
- Un dépôt GitHub privé par client. Le code du panel vit dans `CMS-Pannel`.
- `Mayel-0/Demos` n'est jamais touché par le panel.

## Éditeur v1 (MAEL-442, 2026-12-19)
- Disposition façon éditeur de thème : en-tête fixe (page, état, Annuler, **Enregistrer** + Ctrl/Cmd+S, Menu), champs à gauche, vraie page du site à droite dans un `<iframe>` (maquette de Léa, `design/`).
- L'aperçu n'affiche qu'une `url` complète http(s) du manifeste ; `sandbox="allow-scripts allow-same-origin"` (le site est sur un autre domaine que le panel).
- Enregistrer porte sur la page ouverte ; « Informations générales » (`global`) s'ouvre depuis le Menu.

## Aperçu live + repère (MAEL-443, 2026-12-19)
- Le panel envoie le brouillon au site par `postMessage` (150 ms après la frappe) ; rien n'est écrit avant Enregistrer. Messages `cms:contenu` / `cms:actif` / `cms:survol` (panel → site), `cms:pret` / `cms:clic` (site → panel).
- Les deux côtés vérifient l'origine exacte **et** la fenêtre émettrice ; aucun envoi vers `'*'` ; chemins limités à `[A-Za-z0-9_-]` séparés par des points.
- Le site affiche le brouillon via React (texte échappé) ; repère dessiné par le pont en CSSOM (`adoptedStyleSheets`), compatible avec la CSP stricte du site.
- Un clic sur un texte d'une autre page (ex. téléphone de `global` vu depuis l'accueil) est ignoré dans cette v1.

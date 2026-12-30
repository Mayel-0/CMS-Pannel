# Décisions validées

Dernière mise à jour : 27 décembre 2026.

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

## Design, verrou et santé (v1.8, 2026-12-31)
Demandé par Maël : un design réglable par des débutants, un compte administrateur lié à son ordinateur, une page de santé du serveur.
- **Des réglages, pas du CSS** : listes fermées, nombres bornés, couleurs vérifiées. Plus simple à comprendre, et rien à injecter.
- **« Comme le site » par défaut** : un bloc ne garde que ce qu'on a changé. Changer une couleur du site suit partout ailleurs.
- **Texte en morceaux JSON** plutôt qu'en HTML : rien à nettoyer. Un texte sans mise en forme reste une chaîne, compatible avec avant.
- **Touch ID plutôt que l'adresse MAC** : invisible pour un navigateur, et falsifiable.
- **Appareils approuvés au terminal seulement**, le premier compris. Sans cela, une clé et une boîte mail volées suffiraient à enregistrer l'ordinateur du voleur.
- **WebAuthn écrit ici** (130 lignes, ES256 seulement, sans attestation) plutôt qu'une bibliothèque : besoin minuscule, testé et essayé au hasard.
- **Un gardien à part** plutôt que des droits en plus pour le panel : le programme exposé à Internet reste sans pouvoir sur le serveur.
- **Aucune suppression ni restauration depuis la page « Santé »**, demandé par Maël.

## Blindage (v1.7, 2026-12-27)
- **Pas de blocage par adresse à l'activation** : le code ne se devine pas, et le blocage servait surtout à gêner un client.
- **Photos importées nettoyées sans perte** plutôt que recompressées : même qualité, sens de prise de vue gardé.
- **Limites pensées pour un serveur de 1 Go partagé** : une vérification, un décodage de photo à la fois, deux calculs en tout.
- **Service systemd enfermé** : une faille dans le panel ne donne pas accès aux autres sites.

## Gestion des comptes et logo (v1.6, 2026-12-27)
- **Tout gérer depuis le panel**, sauf le rôle administrateur : si le panel était pris, on ne pourrait pas s'y créer un second administrateur. À valider par Maël.
- **Un code avant chaque action sensible** (15 min) plutôt qu'à chaque clic.
- **Logo « Languette »** : l'accent du « é » est le bout d'un mètre ruban. Fichiers et règles : `design/logo/`. À valider par Maël.

## Panel ouvert et studio (v1.5, 2026-12-27)
Demandé par Maël : créer des sites et des pages depuis le panel, avec ou sans GitHub, et pouvoir le montrer à des recruteurs.
- **Trois rôles** : client (toujours créé et relié à son site par Maël), créateur (inscription libre), administrateur (ligne de commande seulement). Remplace « Comptes créés à la main, aucune inscription » pour les créateurs, pas pour les clients.
- **Connexion inchangée pour tous** : clé + code. L'inscription prouve l'adresse email, puis la clé est créée dans le navigateur. Recevoir les emails d'un compte ne suffit pas à remplacer sa clé.
- **Sites créés dans le panel** : pages en blocs, mêmes JSON que la méthode, HTML produit par le serveur, aucun script.
- **Versions en fichiers** : copie complète des textes à chaque enregistrement, plutôt qu'un dépôt Git local. Rien à installer sur un PC, et une version reste lisible à la main.
- **GitHub par son API**, sans clone : un commit par enregistrement, refus si le même texte a changé là-bas, jamais de push forcé.
- **Rendre un site public sur le panel** : l'administrateur seul. Un inconnu ne peut pas publier une page sous le domaine de Maël ; il peut télécharger son site.
- **Version locale** : même programme, écoute sur la machine seulement, codes dans le terminal.
- **Sites suivis (Croustill' Pizza)** : rien ne change, ni la publication ni l'écran du client.

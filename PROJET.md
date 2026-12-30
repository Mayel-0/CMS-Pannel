# CMS-Pannel : panel de contenu des sites clients

**Objectif** : le client modifie lui-même le contenu de son site (JSON versionné), dans un éditeur proche d'un éditeur de thème. Depuis la v1.5, on peut aussi y créer un site bloc par bloc, en ligne ou sur son PC (démonstration pour la recherche d'alternance, et maintenance plus simple pour Maël).

## Stack
Go (API + binaire unique, `internal/`) · React 19 + TypeScript + Vite (`web/`), CSS simple (`web/src/styles.css`, tokens de Léa) · Vitest + Testing Library.

## Carte du dépôt
- `web/src/` : `Editor.tsx` (liste des sections → réglages d'une section), `EditorHeader.tsx` (page, état, annuler/rétablir, Enregistrer, menu), `FormField.tsx` (champs générés depuis le schéma), `Preview.tsx` (cadre d'aperçu + pont postMessage, taille Ordinateur/Mobile), `usePage.ts` + `undo.ts` (brouillon, historique), `testing.ts` (aides de test)
- v1.5 : `internal/studio` (accès, sites, pages, versions, GitHub, comptes), `internal/blocs` (schéma, modèles, rendu), `internal/github`, `internal/versions`, `internal/coffre`, `cmd/panel/app.go` (assemblage) et `local.go` ; côté web : `VosSites.tsx`, `CreerSite.tsx`, `BlocEditor.tsx` + `blocs.ts`, `ApercuBlocs.tsx`, `GestionPages.tsx`, `ReglagesSite.tsx`, `ConnexionGitHub.tsx`, `Comptes.tsx`, `champs.tsx`. Règles : `docs/STUDIO.md`
- `internal/api` (routes, validation du schéma), `internal/publish` (publication Git) · `docs/` (décisions, méthode site dynamique) · `design/` (maquette et passation de Léa)
- Ne jamais lire : `web/node_modules/`, `internal/ui/static/` (build), `package-lock.json`, `accounts.db`, `.env`
- Local seulement : `multica-context/` (contexte, vérifs, captures)

## Contrats partagés
- Pont d'aperçu côté site : `crousty-pizza-website/src/content/apercu.ts` (messages `cms:*`)
- Schémas et `x-widget` / `x-enumLabels` : `docs/METHODO-SITE-DYNAMIQUE.md`

## État
- **v1.8 (31/12/2026), branche `v1.8`, commitée en local, pas poussée, pas en ligne** : design des sites (`internal/blocs/design.go`, `texte.go`, `web/src/DesignEditor.tsx`, `Apparence.tsx`, `TexteRiche.tsx`), verrou d'appareil (`internal/appareil`, `internal/studio/appareils.go`, `Securite.tsx`, `VerrouAppareil.tsx`), page « Santé » (`internal/sante`, `internal/gardien`, `Sante.tsx`), `cms-appareil`. Corrige aussi une faille de la sauvegarde de nuit v1.7. Script : `scripts/maj-cms-v18.sh` (depuis la v1.4.1)
- **v1.7 (27/12/2026), sur `main`, en ligne depuis le 30/12/2026** : deuxième audit (`docs/AUDIT.md`, 12 défauts corrigés), `internal/photo`, `panel sauvegarde`, service enfermé et limité en mémoire, sauvegarde chaque nuit.
- v1.6 : en ligne depuis le 27/12/2026 à midi
- **v1.6 (27/12/2026), même branche `v1.5`, commitée en local, poussée et en ligne** : gestion complète des comptes et des clés (`internal/studio/gestion.go`, `internal/accounts/gestion.go`, `Comptes.tsx`), code avant action sensible (`Confirmation.tsx`), « Changer ma clé » (`MaCle.tsx`), 5 failles corrigées, dont une déjà présente en v1.4.1 (`docs/SECURITE.md`), logo et favicon (`design/logo/`, `web/src/Logo.tsx`, `web/public/`).
- **v1.5 (27/12/2026), branche `v1.5`, commitée en local, pas poussée, pas en ligne** : rôles client / créateur / administrateur, inscription, création de sites et de pages, 16 blocs, modes Fichiers et GitHub, versions avec retour arrière, import/export, comptes clients depuis le panel, version locale (`make local`).
- v1.4 et v1.4.1 : en ligne
- Fait : connexion par clé + code, enregistrement par page avec publication Git, historique, éditeur v1 (MAEL-441 à 443), finitions v1.1 (MAEL-445 : sections façon éditeur de thème, annuler/rétablir, aperçu Ordinateur/Mobile partout, correctifs écran étroit)
- En cours : correctif `internal/publish` (commit à faire par Basile)
- Fait, à commiter : v1.2 serveur (MAEL-450) : miniatures des images d'origine, assets gzip + cache 1 an, git borné après la limite, arrêt propre, sessions gardées dans `accounts.db`, journal d'enregistrement
- Fait, à commiter : v1.2 « Établi » intégrée dans `web/` (MAEL-452) : en-tête vert + Enregistrer jaune/« Enregistré », Menu, étiquettes de parties avec icônes (`web/src/icones.tsx`), Plus de réglages, champs masqués, compteur à 80 %, pied mobile, connexion, échec, toast, état vide ; polices dans `web/src/fonts/` ; règles d'affichage dans `web/src/schema.ts` + `FormField.tsx` ; marqueurs décrits dans `docs/METHODO-SITE-DYNAMIQUE.md`
- Fait, en ligne : v1.3 (MAEL-455) : nom du client dans l'en-tête et adresse « Écrire à Maël » lus dans `sites.yaml` (`name`, `contact`) et renvoyés par `/api/site` ; groupes `x-groupes`/`x-groupe`, `x-si` absolu (`/chemin`), listes `x-choix` (`web/src/ChoiceField.tsx`), `readOnly` ; « depuis 14 h 32 » lu dans l'historique (heure de Paris) ; nombre de modifications dans le dialogue de départ ; détail jaune des icônes `--oeillet-detail` ; correctif 360 px (`minmax(0, 1fr)`)
- Fait, à commiter : v1.4 Produits (MAEL-456) : page catalogue (`x-catalogue`, bouton « Produits » à part des pages) dans `web/src/Catalogue.tsx` + `web/src/produits.ts` (onglets, fiche, « apparaît à N endroits », catégories) et `web/src/ProductDelete.tsx` ; `x-choix` sur un texte (`ChoiceSelect`) avec `emplacement` ; `x-auto` (adresse créée à l'enregistrement, jamais affichée) ; `x-emplacements`, `x-enumCourts` ; `catalogue` dans le manifeste (`internal/api`) ; `render` dans `sites.yaml` lancé après chaque enregistrement (`cmd/panel/render.go`)
- Fait, à commiter : v1.4.1 en-tête (MAEL-461) : la zone Page prend la place restante (conteneur `page`), « Produits » en icône seule sous 340 px de zone, « Menu » en icône sous 1600 px, libellé « Page » masqué sous 1280 px, Ordinateur/Mobile en icônes de 900 à 1023 px ; test Playwright `web/e2e/entete.e2e.ts` (`npm run test:e2e`)
- À faire (mise en ligne v1.4) : `render:` dans `sites.yaml`, Node sur le serveur, `ReadWritePaths` du dossier servi, vhost Nginx du site (voir MAEL-456)

- Mise en ligne v1.2 préparée (Hector, MAEL-453) : `~/cms/v12/maj-cms-v12.sh` sur server-pro ; binaire + manifest + 3 schémas, sauvegarde `/root/maj-cms-v12-<date>` avec accounts.db, retour arrière auto ; site non redéployé (inchangé)

## Décisions
- Historique : voir `docs/DECISIONS.md`.
- 2026-12-19 · Mode Ordinateur : page rendue à 1280 px puis réduite au cadre ; écran < 900 px : aperçu en Mobile au départ · validé par Maël (Paul)
- 2026-12-19 · « Téléphone » → « Mobile » ; « Annuler » → « Tout annuler » (à côté des flèches annuler / rétablir) · validé par Maël (Paul)
- 2026-12-19 · Étiquette du repère : jamais sur un texte (au-dessus, à côté ou en dessous, sinon bord droit du cadre) · validé par Maël (Paul)
- 2026-12-20 · Identité de l'éditeur « Établi » (vert établi + jaune mètre, Bricolage + Atkinson Next), Plus de réglages, champs masqués, compteur à 80 % · style tranché par Léa sur délégation de Maël (MAEL-449) ; marqueurs de schéma `x-niveau/x-si/x-ajouter/x-icone` à valider par Maël (Léa)

- 2026-12-20 · Sessions persistées dans `accounts.db` (empreinte du jeton seulement, CSRF dérivé) ; aucune branche `client/` supprimée · validé par Maël (Paul, MAEL-450)
- 2026-12-20 · Marqueurs `x-niveau`, `x-si`, `x-ajouter`, `x-icone`, noms « Infos du site » / « Toutes les parties » / « Liens du haut » / « Desserts et boissons », bouton « Enregistré » · validé par Maël (Paul, MAEL-452)
- 2026-12-20 · Panneau réchauffé : `--plan` #F0F2EA, œillets jaune très pâle `--oeillet` #FBF3D5 (AA vérifié) · demandé par Maël (Paul, MAEL-452)

## À valider
- 2026-12-31 · v1.8 : 8 designs prêts et leurs noms, 5 polices ajoutées (Lora, Playfair, Nunito, Outfit, Caveat, licence OFL), appareil redemandé toutes les heures, liste des gestes du serveur
- 2026-12-27 · v1.6 : logo « Languette », code redemandé toutes les 15 min pour les actions sensibles, rôle administrateur hors du panel
- 2026-12-27 · v1.5 : limites d'un compte créateur (2 sites, 25 Mo), mise en ligne réservée à l'administrateur, inscription ouverte par défaut, noms et liste des 16 blocs, 6 ambiances
- 2026-12-21 · Noms des marqueurs v1.3 (`x-groupes`, `x-groupe`, `x-choix`, `readOnly`, `x-si` en `/chemin`) ; jaune du détail sur l'œillet `#D99410` (2,3:1 au lieu de 1,6:1) ; nom du client masqué sous 1280 px comme la maquette (Paul, MAEL-455)

- 2026-12-21 · v1.4 : 7 catégories (Boissons, Alcools, Glaces et café pour garder les 3 colonnes), « Prix écrit autrement » pour « 1 € / 1,70 € », étiquette du haut de page = nom de la fiche (« Caliente »), pré-rendu par Node lancé par le panel (Paul, MAEL-456)

- 2026-12-22 · En-tête v1.4.1 : « Menu » en icône seule sous 1600 px, libellé « Page » masqué sous 1280 px, Ordinateur/Mobile en icônes de 900 à 1023 px (écarts à design/v1.2 pour tenir sans chevauchement) (Paul, MAEL-461)

## Prochaine étape
Fusion de `v1.8` dans `main`, push, `maj-cms-v18.sh` sur server-pro, enregistrement du Mac (« Sécurité »), puis réouverture des inscriptions. `durcir-serveur.sh` s'il n'a pas encore été lancé. Ensuite, au choix : créer l'application OAuth GitHub (`CMS_GITHUB_CLIENT_ID`), sauvegarder `coffre.key`, `sites/` et `versions/`, choisir une licence avant de rendre le dépôt public.

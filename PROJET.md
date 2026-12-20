# CMS-Pannel : panel de contenu des sites clients

**Objectif** : le client modifie lui-même le contenu de son site (JSON versionné), dans un éditeur proche d'un éditeur de thème.

## Stack
Go (API + binaire unique, `internal/`) · React 19 + TypeScript + Vite (`web/`), CSS simple (`web/src/styles.css`, tokens de Léa) · Vitest + Testing Library.

## Carte du dépôt
- `web/src/` : `Editor.tsx` (liste des sections → réglages d'une section), `EditorHeader.tsx` (page, état, annuler/rétablir, Enregistrer, menu), `FormField.tsx` (champs générés depuis le schéma), `Preview.tsx` (cadre d'aperçu + pont postMessage, taille Ordinateur/Mobile), `usePage.ts` + `undo.ts` (brouillon, historique), `testing.ts` (aides de test)
- `internal/api` (routes, validation du schéma), `internal/publish` (publication Git) · `docs/` (décisions, méthode site dynamique) · `design/` (maquette et passation de Léa)
- Ne jamais lire : `web/node_modules/`, `internal/ui/static/` (build), `package-lock.json`, `accounts.db`, `.env`
- Local seulement : `multica-context/` (contexte, vérifs, captures)

## Contrats partagés
- Pont d'aperçu côté site : `crousty-pizza-website/src/content/apercu.ts` (messages `cms:*`)
- Schémas et `x-widget` / `x-enumLabels` : `docs/METHODO-SITE-DYNAMIQUE.md`

## État
- Fait : connexion par clé + code, enregistrement par page avec publication Git, historique, éditeur v1 (MAEL-441 à 443), finitions v1.1 (MAEL-445 : sections façon éditeur de thème, annuler/rétablir, aperçu Ordinateur/Mobile partout, correctifs écran étroit)
- En cours : correctif `internal/publish` (commit à faire par Basile)
- Fait, à commiter : v1.2 serveur (MAEL-450) : miniatures des images d'origine, assets gzip + cache 1 an, git borné après la limite, arrêt propre, sessions gardées dans `accounts.db`, journal d'enregistrement
- Fait, à commiter : v1.2 « Établi » intégrée dans `web/` (MAEL-452) : en-tête vert + Enregistrer jaune/« Enregistré », Menu, étiquettes de parties avec icônes (`web/src/icones.tsx`), Plus de réglages, champs masqués, compteur à 80 %, pied mobile, connexion, échec, toast, état vide ; polices dans `web/src/fonts/` ; règles d'affichage dans `web/src/schema.ts` + `FormField.tsx` ; marqueurs décrits dans `docs/METHODO-SITE-DYNAMIQUE.md`
- À faire : retours de Maël sur la v1.2 en ligne ; écarts listés dans MAEL-452 (vedettes en listes de pizzas, regroupement des Infos du site, groupe « Repères sur la carte »)

- Mise en ligne v1.2 préparée (Hector, MAEL-453) : `~/cms/v12/maj-cms-v12.sh` sur server-pro, à lancer par Maël (sudo) ; binaire + manifest + 3 schémas, sauvegarde `/root/maj-cms-v12-<date>` avec accounts.db, retour arrière auto ; site non redéployé (inchangé)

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

## Prochaine étape
Commit (Basile) de MAEL-450 + MAEL-452 + `design/` de Léa, puis mise en ligne (Hector).

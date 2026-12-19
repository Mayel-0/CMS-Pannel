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
- À faire : retours de Maël sur la v1.1 en ligne

## Décisions
- Historique : voir `docs/DECISIONS.md`.
- 2026-12-19 · Mode Ordinateur : page rendue à 1280 px puis réduite au cadre ; écran < 900 px : aperçu en Mobile au départ · validé par Maël (Paul)
- 2026-12-19 · « Téléphone » → « Mobile » ; « Annuler » → « Tout annuler » (à côté des flèches annuler / rétablir) · validé par Maël (Paul)
- 2026-12-19 · Étiquette du repère : jamais sur un texte (au-dessus, à côté ou en dessous, sinon bord droit du cadre) · validé par Maël (Paul)

## Prochaine étape
Revue de Maël sur les captures MAEL-445, puis commit (Basile) et mise en ligne (Hector).

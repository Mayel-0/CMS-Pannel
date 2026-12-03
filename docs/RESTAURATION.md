# Restaurer une version publiée (réservé à Maël)

Le client n'a **aucun retour arrière** : le panel n'expose qu'un journal en lecture (`GET /api/history` : qui, quand, quelle page), et le bouton « Annuler » ne touche qu'aux modifications non enregistrées.

Restaurer se fait à la main, dans le clone de travail du site (`repo` dans `sites.yaml`), pas par le panel.

## Procédure

1. Repérer le commit à annuler : `git log main --format='%h %aI %s%n%b'` (objet `contenu: page <id>`, ligne `Par: <email>`).
2. Annuler par un **nouveau commit** (jamais de réécriture d'historique) :
   ```
   git checkout main && git pull --ff-only
   git revert <hash>
   git push origin main
   ```
   Le panel ne supprime jamais de fichier ; ici l'opération est faite par Maël, donc `git revert` peut retirer une image ajoutée par le commit annulé.
3. Copier le résultat vers le dossier servi du site (`dir` dans `sites.yaml`), ou relancer le déploiement habituel du site.
4. Vérifier la page en ligne, puis prévenir le client.

## Rappels

- Ne pas travailler sur une branche `client/…` : elles servent à l'examen des refus.
- Le panel refuse de publier si le clone a des changements non commités : terminer l'opération avant que le client enregistre de nouveau.

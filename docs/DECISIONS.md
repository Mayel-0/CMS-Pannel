# Décisions validées

Dernière mise à jour : 3 décembre 2026.

## Connexion
- Comptes créés **à la main** par Maël, aucune inscription.
- Le client importe sa paire de clés à la première connexion.
- Ensuite : preuve de possession de la clé par **défi signé** (la clé privée ne circule pas à chaque connexion), puis **code à 6 chiffres par email**.
- Code : 10 min de validité, 3 essais, blocage 15 min. Session : 8 h.
- Clé privée : copie conservée côté serveur pour récupération. En cas de perte, nouvelle paire et mise à jour de la base.
- **Chiffrement au repos** : la clé maîtresse sera **hors dépôt et hors serveur** (sur un autre PC). À implémenter avant le 2e client.

## Enregistrement et publication
- Chaque enregistrement part sur une **branche de preview** `client/AAAA-MM-JJ-HHMM`, un commit par page.
- Une automatisation vérifie (schéma valide, chemins `content/**` et `uploads/**` seulement, aucune suppression) puis **fusionne sur `main`**.
- **Refus ou erreur** : la branche est conservée, Maël reçoit un **email**, et le client voit un message disant que l'erreur a été transmise à Maël et qu'il s'en occupe au plus vite.
- Envoi des emails par SMTP. **V0 : Gmail** avec mot de passe d'application (idéalement un compte dédié). Cible plus tard : domaine `mael-llado.com` via Resend. Seules les variables d'environnement changent.

## Bouton « Annuler »
- Il s'agit d'**annuler les modifications en cours sur la page affichée** (avant enregistrement) : le formulaire revient aux données actuelles, rien n'a été envoyé.
- Ce n'est pas un retour arrière sur Git. La restauration d'une version déjà publiée reste réservée à Maël.

## Hébergement et dépôts
- Le CMS est un panel **unique et générique** : il route chaque requête vers le site du compte connecté. Le site du client reste en ligne séparément.
- Base des comptes (SQLite) hébergée sur le serveur Oracle de Maël.
- Un dépôt GitHub privé par client. Le code du panel vit dans `CMS-Pannel`.
- `Mayel-0/Demos` n'est jamais touché par le panel.

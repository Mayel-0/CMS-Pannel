# Sécurité du panel : durcissement serveur

## Clés des clients
- Serveur : clés **publiques** uniquement (`accounts.db`, colonne `public_key`).
- PC de Maël : clés privées dans `06_Cles-Clients/` (jamais copié sur le serveur ni dans Git).
- Une ancienne base contenant la colonne `private_key` est nettoyée automatiquement à l'ouverture du panel (la colonne est supprimée avec ses valeurs). Penser à écraser les anciennes sauvegardes de `accounts.db`.

## Permissions Unix (VM)
Utilisateur dédié sans shell, qui n'écrit que dans `content/` et `uploads/` des sites :

```sh
sudo useradd --system --no-create-home --shell /usr/sbin/nologin panel
sudo chown -R panel:panel /var/www/<client>/content /var/www/<client>/uploads
sudo chmod -R u=rwX,g=rX,o= /var/www/<client>/content /var/www/<client>/uploads
sudo chown panel:panel /var/lib/panel/accounts.db && sudo chmod 600 /var/lib/panel/accounts.db
```

- `current/` (build du site) : propriétaire `root`, lecture seule pour `panel` et Nginx.
- Nginx lit via le groupe (`www-data` ajouté au groupe `panel`), n'écrit nulle part.
- Le service systemd tourne avec `User=panel`, `NoNewPrivileges=true`, `ProtectSystem=strict` et `ReadWritePaths=` limité à `content/`, `uploads/` et au dossier de la base.

## Rotation
- Clé client compromise ou perdue : `Revoke` du compte, puis nouvelle paire générée sur le PC de Maël. Limite connue : l'email étant unique, un compte révoqué ne peut pas être recréé ; il manque une commande « réémettre un jeton d'enrôlement » (à ajouter avant le 2e client).
- Secrets (SMTP, jetons) : variables d'environnement, à renouveler chez le fournisseur puis redémarrer le service.

## Avant le 2e client
Revue de sécurité (Quentin) : séparation stricte compte/site, chemins autorisés, upload d'images.

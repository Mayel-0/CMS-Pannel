#!/usr/bin/env bash
# Sauvegarde quotidienne du CMS (root, lancée par cms-sauvegarde.timer) : base des comptes, sites, versions, contenu suivi, appareils admis.
# Rangée dans /var/backups/cms, lisible par root seul, gardée 14 jours. La clé du coffre est à part : à ne pas copier avec le reste.
set -euo pipefail
umask 077
BASE=/var/lib/cms
DEST=${DEST:-/var/backups/cms}
JOURS=${JOURS:-14}
install -d -m 700 "$DEST"
# Dossier de passage hors de portée du panel : dans un dossier à lui, il pourrait y glisser un lien vers un fichier de root.
T=$(mktemp -d /var/tmp/cms-sauvegarde-XXXXXX)
trap 'rm -rf "$T"' EXIT
chmod 711 "$T"
install -d -o cms -g cms -m 700 "$T/base"
runuser -u cms -- /usr/local/bin/cms-panel sauvegarde -db "$BASE/accounts.db" -vers "$T/base/accounts.db"
F="$DEST/cms-$(date +%Y%m%d-%H%M%S).tar.gz"
A=(-C "$T/base" accounts.db -C "$BASE" sites.yaml)
for d in sites versions; do [ ! -d "$BASE/$d" ] || A+=("$d"); done
for d in /var/www/crousty-pizza/content /var/www/crousty-pizza/uploads; do [ ! -d "$d" ] || A+=(-C / "${d#/}"); done
for f in /etc/cms-gardien.json /var/lib/cms-gardien/appareils.json; do [ ! -f "$f" ] || A+=(-C / "${f#/}"); done
tar -czf "$F.partiel" "${A[@]}"
tar -tzf "$F.partiel" >/dev/null # relue en entier
mv "$F.partiel" "$F"
[ ! -f "$BASE/coffre.key" ] || install -m 600 "$BASE/coffre.key" "$DEST/coffre.key"
find "$DEST" -maxdepth 1 -name 'cms-*.tar.gz' -mtime +"$JOURS" -delete
echo "Sauvegarde : $F ($(du -h "$F" | cut -f1))"

#!/bin/sh
# Déchiffre une sauvegarde et vérifie son intégrité avant de la remettre en place.
#   restore-accounts.sh <sauvegarde.db.enc> <fichier-de-sortie.db>
# PASS_FILE : fichier contenant la passphrase. La remise sur la VM reste manuelle
# (voir docs/SECURITE.md) : arrêter le panel, copier, chmod 600, redémarrer.
set -eu
umask 077
: "${PASS_FILE:?PASS_FILE manquant}"
[ $# -eq 2 ] || { echo "usage : $0 <sauvegarde.db.enc> <sortie.db>" >&2; exit 2; }
[ ! -e "$2" ] || { echo "$2 existe déjà, refus d'écraser" >&2; exit 1; }

if ! openssl enc -d -aes-256-cbc -pbkdf2 -iter 600000 -pass "file:$PASS_FILE" -in "$1" -out "$2"; then
  rm -f "$2"
  echo "déchiffrement impossible (mauvaise passphrase ou fichier altéré)" >&2
  exit 1
fi
if [ "$(sqlite3 "$2" 'PRAGMA integrity_check;' 2>/dev/null)" != "ok" ]; then
  rm -f "$2"
  echo "base restaurée corrompue" >&2
  exit 1
fi
echo "restauration OK : $(sqlite3 "$2" 'SELECT COUNT(*) FROM accounts;') compte(s) dans $2"

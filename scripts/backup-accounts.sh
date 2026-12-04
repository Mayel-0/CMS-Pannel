#!/bin/sh
# Sauvegarde quotidienne chiffrée de accounts.db, À LANCER SUR LE MAC DE MAËL
# (launchd ou cron), pas sur la VM : la VM ne détient ni la copie ni la passphrase.
#
#   PANEL_SSH     commande SSH vers la VM, ex. "ssh -i ~/.ssh/panel panel@vm"
#   REMOTE_DB     chemin de la base sur la VM (défaut /var/lib/panel/accounts.db)
#   BACKUP_DIR    dossier local des sauvegardes (hors dépôt Git)
#   PASS_FILE     fichier (droits 600) contenant la passphrase de chiffrement
#   KEEP_DAYS     rétention en jours (défaut 30)
set -eu
umask 077

: "${PANEL_SSH:?PANEL_SSH manquant}" "${BACKUP_DIR:?BACKUP_DIR manquant}" "${PASS_FILE:?PASS_FILE manquant}"
REMOTE_DB="${REMOTE_DB:-/var/lib/panel/accounts.db}"
KEEP_DAYS="${KEEP_DAYS:-30}"

[ -s "$PASS_FILE" ] || { echo "passphrase absente : $PASS_FILE" >&2; exit 1; }
case "$(ls -ld "$PASS_FILE" | cut -c5-10)" in
  ------) ;;
  *) echo "droits trop larges sur $PASS_FILE (chmod 600)" >&2; exit 1 ;;
esac
mkdir -p "$BACKUP_DIR"
chmod 700 "$BACKUP_DIR"

stamp="$(date -u +%Y%m%dT%H%M%SZ)"
out="$BACKUP_DIR/accounts-$stamp.db.enc"
tmp="$out.part"
trap 'rm -f "$tmp"' EXIT

# Copie cohérente côté VM (VACUUM INTO) lue en flux, puis effacée aussitôt.
# PANEL_SSH est volontairement non quoté : c'est une commande avec ses options.
# shellcheck disable=SC2086
$PANEL_SSH "set -e; umask 077; t=\$(mktemp -d); trap 'rm -rf \"\$t\"' EXIT; sqlite3 '$REMOTE_DB' \"VACUUM INTO '\$t/copy.db'\"; cat \"\$t/copy.db\"" \
  | openssl enc -aes-256-cbc -pbkdf2 -iter 600000 -salt -pass "file:$PASS_FILE" -out "$tmp"

[ -s "$tmp" ] || { echo "sauvegarde vide, abandon" >&2; exit 1; }
mv "$tmp" "$out"
chmod 600 "$out"
find "$BACKUP_DIR" -name 'accounts-*.db.enc' -type f -mtime +"$KEEP_DAYS" -delete
echo "sauvegarde écrite : $out"

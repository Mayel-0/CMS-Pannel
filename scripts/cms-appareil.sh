#!/usr/bin/env bash
# Appareils admis sur le panel. C'est le seul endroit où l'on en accepte ou en retire un : il faut être sur le serveur.
#   sudo cms-appareil liste
#   sudo cms-appareil approuver ABCD-EFGH-IJKL-MNOP-QRST
#   sudo cms-appareil retirer   ABCD-EFGH-IJKL-MNOP-QRST
# Ordinateur perdu ? « liste », puis « retirer » : le compte se rouvre avec la clé et le code, et on enregistre le nouveau.
set -euo pipefail
BIN=/usr/local/bin/cms-panel
DB=${DB:-/var/lib/cms/accounts.db}
[ "$(id -u)" = 0 ] || { echo "À lancer avec sudo"; exit 1; }
base() { runuser -u cms -- "$BIN" account "$@"; }
E=$(tr 'a-z' 'A-Z' <<<"${2:-}" | tr -d '[:space:]')
case "${1:-}" in
  liste) base appareils -db "$DB"; exit ;;
  approuver | retirer) [[ $E =~ ^([A-Z2-7]{4}-){4}[A-Z2-7]{4}$ ]] || { echo "Il faut le code affiché par le panel, page « Sécurité » (XXXX-XXXX-XXXX-XXXX-XXXX)"; exit 1; } ;;
  *) echo "Usage : sudo cms-appareil liste | approuver CODE | retirer CODE"; exit 1 ;;
esac
if [ "$1" = approuver ]; then
  J=$(base appareil-montrer -db "$DB" -empreinte "$E") # la clé publique, telle que le panel l'a reçue
  "$BIN" gardien approuver -empreinte "$E" <<<"$J"     # le gardien recalcule le code : une autre clé serait refusée
  base appareil-approuver -db "$DB" -empreinte "$E"
else
  "$BIN" gardien retirer -empreinte "$E"
  base appareil-retirer -db "$DB" -empreinte "$E"
fi

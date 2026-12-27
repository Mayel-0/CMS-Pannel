#!/usr/bin/env bash
# Met en ligne le CMS v1.6 (panel seul, depuis la v1.4.1 ou la v1.5) sur server-pro. À lancer UNE FOIS, avec sudo :
#   sudo bash ~/cms/v16/maj-cms-v16.sh
# Ne touche ni au site Croustill' Pizza (contenu, produits, uploads, pré-rendu), ni à Nginx, ni à sites.yaml.
# accounts.db : seulement de nouvelles colonnes et tables (l'ancien panel sait encore la lire), et ton compte passe administrateur.
# Sauvegarde dans /root/maj-cms-v16-<date> ; retour arrière automatique au moindre échec.
set -euo pipefail

ADMIN=${ADMIN:-llado.mael.33@gmail.com}      # compte qui devient administrateur (il existe déjà)
INSCRIPTIONS=${INSCRIPTIONS:-1}              # 1 : tout le monde peut créer un compte pour essayer ; 0 : fermé
URL=${URL:-https://edit.mael-llado.com}
SITE=${SITE:-crousty-test.mael-llado.com}
PORT=${PORT:-8095}

D=$(cd "$(dirname "$0")" && pwd)
BASE=/var/lib/cms
DB=$BASE/accounts.db
ENV_FILE=/etc/cms-panel.env
BIN=/usr/local/bin/cms-panel
SERVED=/var/www/crousty-pizza
B=/root/maj-cms-v16-$(date +%Y%m%d-%H%M%S)

[ "$(id -u)" = 0 ] || { echo "À lancer avec sudo"; exit 1; }
for f in panel.new panel.new.sha256 interface.txt; do [ -s "$D/$f" ] || { echo "Fichier manquant : $D/$f"; exit 1; }; done
(cd "$D" && sha256sum -c --quiet panel.new.sha256) || { echo "Empreinte du panel incorrecte : renvoie le dossier"; exit 1; }
[ "$(uname -m)" = x86_64 ] || { echo "Ce binaire est pour x86_64, ce serveur est $(uname -m)"; exit 1; }
for f in "$DB" "$ENV_FILE" "$BIN" "$SERVED/content/manifest.json"; do [ -f "$f" ] || { echo "Introuvable : $f"; exit 1; }; done
EXPECTED_JS=$(cat "$D/interface.txt")

fingerprint() { (cd "$SERVED" && find content uploads -type f -print0 | sort -z | xargs -0 sha256sum | sha256sum); }

install -d -m 700 "$B"
cp -a "$BIN" "$B/cms-panel"
cp -a "$ENV_FILE" "$B/cms-panel.env"

rollback() {
  trap - ERR
  echo "ÉCHEC : retour arrière depuis $B"
  systemctl stop cms-panel || true
  cp -a "$B/cms-panel" "$BIN"
  cp -a "$B/cms-panel.env" "$ENV_FILE"
  if [ -f "$B/accounts.db" ]; then
    rm -f "$DB-wal" "$DB-shm"
    for s in "" -wal -shm; do [ ! -e "$B/accounts.db$s" ] || cp -a "$B/accounts.db$s" "$DB$s"; done
  fi
  systemctl start cms-panel || true
  exit 1
}
trap rollback ERR

# --- 1. Panel arrêté proprement (il finit les enregistrements en cours), copie de la base
systemctl stop cms-panel
for s in "" -wal -shm; do [ ! -e "$DB$s" ] || cp -a "$DB$s" "$B/accounts.db$s"; done
chmod 600 "$B"/accounts.db*
AVANT=$(fingerprint)

# --- 2. Réglages : ajoutés seulement s'ils manquent (le fichier garde ses droits et ses secrets)
[ -z "$(tail -c1 "$ENV_FILE")" ] || echo >>"$ENV_FILE"
grep -q '^CMS_SIGNUP=' "$ENV_FILE" || echo "CMS_SIGNUP=$INSCRIPTIONS" >>"$ENV_FILE"
grep -q '^CMS_URL=' "$ENV_FILE" || echo "CMS_URL=$URL" >>"$ENV_FILE"

# --- 3. Nouveau panel, et ton compte en administrateur
install -o root -g root -m 755 "$D/panel.new" "$BIN"
runuser -u cms -- "$BIN" account role -db "$DB" -email "$ADMIN" -role admin
systemctl start cms-panel

# --- 4. Contrôles
ok=0
for _ in 1 2 3 4 5 6 7 8 9 10; do
  sleep 1
  if curl -fsS --max-time 3 "http://127.0.0.1:$PORT/healthz" >/dev/null 2>&1; then ok=1; break; fi
done
[ "$ok" = 1 ]
systemctl is-active --quiet cms-panel
curl -fsS --max-time 10 "http://127.0.0.1:$PORT/" | grep -q "$EXPECTED_JS"
curl -fsS --max-time 10 "http://127.0.0.1:$PORT/api/options" | grep -q '"inscription":'
[ "$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:$PORT/api/moi")" = 401 ]
[ "$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:$PORT/api/comptes")" = 401 ]
curl -fsSk --max-time 10 --resolve "$SITE:443:127.0.0.1" "https://$SITE/" >/dev/null
[ "$AVANT" = "$(fingerprint)" ] || { echo "Le contenu du site a changé pendant la mise à jour"; false; }
if journalctl -u cms-panel --since "-60s" --no-pager | grep -qi -E 'panic|fatal'; then echo "Erreur dans le journal"; false; fi

trap - ERR
echo "OK. Sauvegarde : $B"
echo "Recharge $URL en vidant le cache (Cmd+Maj+R). Tu arrives sur « Vos sites » : Croustill' Pizza y est."
echo "Comptes, clés et inscriptions : tout se règle dans le panel, écran « Comptes »."
echo "Retour arrière manuel : sudo systemctl stop cms-panel; sudo cp -a $B/cms-panel $BIN; sudo cp -a $B/cms-panel.env $ENV_FILE; sudo systemctl start cms-panel"

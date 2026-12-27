#!/usr/bin/env bash
# Met en ligne le CMS v1.7 (panel, service enfermé et limité, sauvegarde chaque nuit), depuis la v1.4.1 ou après, sur server-pro. À lancer UNE FOIS, avec sudo :
#   sudo bash ~/cms/v17/maj-cms-v17.sh
# Ne touche ni au site Croustill' Pizza (contenu, produits, uploads, pré-rendu), ni à Nginx, ni à sites.yaml.
# accounts.db : seulement de nouvelles colonnes et tables (l'ancien panel sait encore la lire), et ton compte passe administrateur.
# Sauvegarde dans /root/maj-cms-v17-<date> ; retour arrière automatique au moindre échec.
set -euo pipefail

ADMIN=${ADMIN:-llado.mael.33@gmail.com}      # compte qui devient administrateur (il existe déjà)
INSCRIPTIONS=${INSCRIPTIONS:-0}              # si le réglage manque. Le choix fait dans le panel (Comptes, Inscriptions) passe avant et n'est pas touché
URL=${URL:-https://edit.mael-llado.com}
SITE=${SITE:-crousty-test.mael-llado.com}
PORT=${PORT:-8095}

D=$(cd "$(dirname "$0")" && pwd)
BASE=/var/lib/cms
DB=$BASE/accounts.db
ENV_FILE=/etc/cms-panel.env
BIN=/usr/local/bin/cms-panel
SERVED=/var/www/crousty-pizza
DROP=/etc/systemd/system/cms-panel.service.d/durcissement.conf
B=/root/maj-cms-v17-$(date +%Y%m%d-%H%M%S)

[ "$(id -u)" = 0 ] || { echo "À lancer avec sudo"; exit 1; }
for f in panel.new panel.new.sha256 interface.txt cms-panel-durcissement.conf cms-sauvegarde.sh; do [ -s "$D/$f" ] || { echo "Fichier manquant : $D/$f"; exit 1; }; done
(cd "$D" && sha256sum -c --quiet panel.new.sha256) || { echo "Empreinte du panel incorrecte : renvoie le dossier"; exit 1; }
[ "$(uname -m)" = x86_64 ] || { echo "Ce binaire est pour x86_64, ce serveur est $(uname -m)"; exit 1; }
for f in "$DB" "$ENV_FILE" "$BIN" "$SERVED/content/manifest.json"; do [ -f "$f" ] || { echo "Introuvable : $f"; exit 1; }; done
EXPECTED_JS=$(cat "$D/interface.txt")

fingerprint() { (cd "$SERVED" && find content uploads -type f -print0 | sort -z | xargs -0 sha256sum | sha256sum); }

install -d -m 700 "$B"
cp -a "$BIN" "$B/cms-panel"
cp -a "$ENV_FILE" "$B/cms-panel.env"
[ ! -f "$DROP" ] || cp -a "$DROP" "$B/durcissement.conf"

rollback() {
  trap - ERR
  echo "ÉCHEC : retour arrière depuis $B"
  systemctl stop cms-panel || true
  cp -a "$B/cms-panel" "$BIN"
  cp -a "$B/cms-panel.env" "$ENV_FILE"
  if [ -f "$B/durcissement.conf" ]; then cp -a "$B/durcissement.conf" "$DROP"; else rm -f "$DROP"; fi
  systemctl daemon-reload || true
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

# --- 4. Service enfermé et limité. Essai dans la même boîte AVANT de démarrer : Node (pages du site), Git et réseau
install -d -m 755 "$(dirname "$DROP")"
install -o root -g root -m 644 "$D/cms-panel-durcissement.conf" "$DROP"
chown root:root "$ENV_FILE"; chmod 600 "$ENV_FILE" # lu par systemd ; le panel n'a pas besoin de l'ouvrir
systemctl daemon-reload
P=()
while IFS= read -r l; do case "$l" in ''|'#'*|'['*) ;; *) P+=(-p "$l") ;; esac; done <"$DROP"
boite() { systemd-run --quiet --wait --pipe --collect -p User=cms -p Group=cms -p NoNewPrivileges=true -p ProtectSystem=strict -p ProtectHome=true -p PrivateTmp=true "${P[@]}" "$@"; }
NODE=$(grep -oE '/[^], ]+/bin/node' "$BASE/sites.yaml" | head -1 || true)
[ -z "$NODE" ] || boite "$NODE" -e 'JSON.parse("{}")' || { echo "Node ne marche pas dans le service enfermé"; false; }
boite /usr/bin/git ls-remote -q https://github.com/Mayel-0/Demos.git HEAD >/dev/null 2>&1 || boite /usr/bin/git ls-remote -q https://github.com/git/git.git HEAD >/dev/null || { echo "Git ou le réseau ne marche pas dans le service enfermé"; false; }
systemctl start cms-panel

# --- 5. Contrôles
ok=0
for _ in 1 2 3 4 5 6 7 8 9 10; do
  sleep 1
  if curl -fsS --max-time 3 "http://127.0.0.1:$PORT/healthz" >/dev/null 2>&1; then ok=1; break; fi
done
[ "$ok" = 1 ]
systemctl is-active --quiet cms-panel
grep -q "$EXPECTED_JS" <<<"$(curl -fsS --max-time 10 "http://127.0.0.1:$PORT/")"
grep -q '"inscription":' <<<"$(curl -fsS --max-time 10 "http://127.0.0.1:$PORT/api/options")"
[ "$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:$PORT/api/moi")" = 401 ]
[ "$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:$PORT/api/comptes")" = 401 ]
curl -fsSk --max-time 10 --resolve "$SITE:443:127.0.0.1" "https://$SITE/" >/dev/null
[ "$AVANT" = "$(fingerprint)" ] || { echo "Le contenu du site a changé pendant la mise à jour"; false; }
if grep -qi -E 'panic|fatal' <<<"$(journalctl -u cms-panel --since "-60s" --no-pager)"; then echo "Erreur dans le journal"; false; fi

# --- 6. Sauvegarde chaque nuit, et une première tout de suite (un échec ici ne remet pas l'ancien panel : il marche)
trap - ERR
if install -o root -g root -m 755 "$D/cms-sauvegarde.sh" /usr/local/sbin/cms-sauvegarde &&
  printf '[Unit]\nDescription=Sauvegarde du CMS\n[Service]\nType=oneshot\nExecStart=/usr/local/sbin/cms-sauvegarde\nNice=15\nIOSchedulingClass=idle\n' >/etc/systemd/system/cms-sauvegarde.service &&
  printf '[Unit]\nDescription=Sauvegarde du CMS chaque nuit\n[Timer]\nOnCalendar=*-*-* 02:40:00\nPersistent=true\n[Install]\nWantedBy=timers.target\n' >/etc/systemd/system/cms-sauvegarde.timer &&
  systemctl daemon-reload && systemctl enable --now cms-sauvegarde.timer && /usr/local/sbin/cms-sauvegarde; then :; else echo "ATTENTION : le panel est à jour, mais la sauvegarde de nuit n'est pas en place"; fi

echo "OK. Sauvegarde : $B"
systemd-analyze security cms-panel --no-pager 2>/dev/null | tail -1 || true
echo "Tout le monde doit se reconnecter une fois (cookie renforcé)."
echo "Recharge $URL en vidant le cache (Cmd+Maj+R). Tu arrives sur « Vos sites » : Croustill' Pizza y est."
echo "Comptes, clés et inscriptions : tout se règle dans le panel, écran « Comptes »."
echo "Retour arrière manuel : sudo systemctl stop cms-panel; sudo cp -a $B/cms-panel $BIN; sudo cp -a $B/cms-panel.env $ENV_FILE; sudo rm $DROP; sudo systemctl daemon-reload; sudo systemctl start cms-panel"

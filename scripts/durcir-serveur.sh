#!/usr/bin/env bash
# Durcissement du serveur lui-même (hors CMS), étape par étape : rien n'est fait sans un « o » de ta part.
#   sudo bash durcir-serveur.sh
# Garde une deuxième fenêtre SSH ouverte pendant l'étape SSH.
set -uo pipefail
[ "$(id -u)" = 0 ] || { echo "À lancer avec sudo"; exit 1; }
oui() { printf '\n%s\n' "$1"; read -rp "Le faire ? [o/N] " r </dev/tty; [ "$r" = o ] || [ "$r" = O ]; }

if grep -q -- '--dport 8080 -j ACCEPT' <<<"$(iptables -S INPUT)" && oui "1. Fermer le port 8080 au public.
   « forum » (lyrics.mael-llado.com) répond aussi en direct sur http://<ip>:8080, sans HTTPS ni Cloudflare.
   Le site continue de marcher par Nginx."; then
  cp -a /etc/iptables "/root/iptables-$(date +%Y%m%d-%H%M%S)" 2>/dev/null
  while iptables -D INPUT -p tcp -m tcp --dport 8080 -j ACCEPT 2>/dev/null; do :; done
  if curl -s -m 5 -o /dev/null http://127.0.0.1:8080/; then echo "   Nginx atteint toujours forum : bon."; fi
  # Seule cette règle est retirée du fichier relu au démarrage : « netfilter-persistent save » y mettrait aussi celles de Docker.
  R=/etc/iptables/rules.v4
  if [ -f "$R" ]; then sed -i '/^-A INPUT .*--dport 8080 -j ACCEPT$/d' "$R" && iptables-restore --test <"$R" && echo "   Règle retirée aussi pour les prochains démarrages."; else echo "   $R absent : à rendre permanent à la main."; fi
  echo "   Pense aussi à retirer 8080 de la « Security List » dans la console Oracle."
fi

if [ -f /etc/sudoers.d/cms-hector ] && oui "2. Retirer le sudo sans mot de passe de « pro » sur cms-install-site et cms-compte.
   cms-install-site copie une configuration Nginx depuis le dossier de « pro » : qui a la clé SSH de « pro » peut donc
   devenir root. Les comptes se gèrent maintenant dans le panel. (Hector devra te demander pour ces deux commandes.)"; then
  mv /etc/sudoers.d/cms-hector /root/cms-hector.sudoers.retire && visudo -c -q && echo "   Retiré (copie dans /root)."
fi

if oui "3. SSH : pas de fenêtre graphique (X11), 3 essais au plus, root interdit même avec une clé."; then
  F=/etc/ssh/sshd_config.d/10-durcissement.conf
  printf 'X11Forwarding no\nMaxAuthTries 3\nLoginGraceTime 30\nPermitRootLogin no\n' >"$F"
  if sshd -t; then systemctl reload ssh; echo "   Fait. Vérifie dans une AUTRE fenêtre que « ssh server-pro » marche avant de fermer celle-ci."; else rm -f "$F"; echo "   Refusé par sshd : rien n'a changé."; fi
fi

if oui "4. Installer les mises à jour en attente."; then apt-get update -q && apt-get upgrade -y; fi

echo; echo "Conteneurs qui ne redémarreraient PAS tout seuls :"
docker ps -q | xargs -r docker inspect -f '{{.Name}} {{.HostConfig.RestartPolicy.Name}}' | grep -E ' (no|)$' || echo "  aucun"
echo "Services lancés à la main, à vérifier : forum (port 8080), port 3200"
if [ -f /var/run/reboot-required ] && oui "5. Redémarrer : le noyau tourne depuis plus de 7 mois sans ses correctifs. Environ 2 minutes de coupure pour tous tes sites."; then systemctl reboot; fi

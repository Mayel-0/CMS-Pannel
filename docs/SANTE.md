# Santé du serveur et verrou d'appareil (v1.8)

## Verrou d'appareil

Un navigateur ne donne jamais l'adresse MAC, et elle se change en une commande. À la place : une clé créée par la puce de l'ordinateur, débloquée par Touch ID. Ni le panel ni une page ne peuvent la lire.

1. Panel, « Sécurité », « Enregistrer avec Touch ID ».
2. Le panel affiche une ligne à coller dans le terminal du serveur : `sudo cms-appareil approuver XXXX-XXXX-XXXX-XXXX-XXXX`.
3. Se reconnecter. À partir de là, ce compte n'ouvre plus rien sans l'appareil, ni en lecture ni en écriture.

| Situation | Commande sur le serveur |
|---|---|
| Voir les appareils | `sudo cms-appareil liste` |
| Ordinateur perdu, vendu ou changé | `sudo cms-appareil retirer CODE`, puis enregistrer le nouveau |

L'appareil est redemandé au bout d'une heure, et au bout de 5 minutes pour les comptes et les clés. Chaque preuve change le cookie de session : une copie volée s'éteint.

**À savoir.** Avec Safari, la clé suit le compte Apple : l'iPhone et les autres Mac de ce compte marchent aussi. Avec Chrome, elle peut rester dans le profil de l'ordinateur. L'écran « Sécurité » dit lequel des deux cas s'applique. Le verrou ne concerne que les administrateurs : un client continue de modifier son propre site avec sa clé et son code.

## Page « Santé »

- **Sites** : ceux de `sites.yaml`, ceux mis en ligne par le panel et ceux ajoutés à la main. Vérifiés toutes les 5 minutes depuis le serveur, en HTTPS, adresses publiques seulement. 30 jours gardés.
- **Serveur** : mémoire, processeur, disque, services, conteneurs, sauvegardes, certificats, mises à jour. Une mesure par minute, 24 heures de courbe.
- **Alertes** : un email par problème grave confirmé, un rappel par jour, un dernier quand c'est réglé.

## Ce qu'on peut faire depuis la page

| Geste | Effet |
|---|---|
| Sauvegarder maintenant | lance `cms-sauvegarde` |
| Relancer un conteneur | seulement ceux listés dans `/etc/cms-gardien.json` |
| Relancer le CMS, recharger Nginx | Nginx garde son ancienne configuration si la nouvelle est fausse |
| Installer les mises à jour de sécurité | le service d'Ubuntu, en arrière-plan |
| Redémarrer le serveur | coupe tout deux à trois minutes |
| Lire un journal | 200 lignes, secrets masqués |

Restent dans le terminal : supprimer, restaurer, le pare-feu, SSH, les clés, les bases de données, le rôle administrateur.

## Le gardien

Le panel ne peut pas agir sur le serveur. Il transmet à `cms-gardien`, un second programme en administrateur mais enfermé : aucun réseau, aucun droit spécial, système en lecture seule, une prise locale réservée au panel. Le gardien ne connaît que les gestes ci-dessus, et vérifie lui-même la signature Touch ID avec sa propre liste (`/var/lib/cms-gardien/appareils.json`, root seul).

**Limite connue.** Touch ID n'affiche pas ce qu'on signe. Un panel entièrement piraté pourrait donc détourner un doigt posé pour autre chose vers **un** geste de la liste, un redémarrage au pire. Il ne peut ni supprimer, ni lancer une commande, ni recommencer sans un nouveau doigt.

## Dépannage

- Journal : `sudo journalctl -u cms-gardien`
- Changer les conteneurs ou les services : `sudo nano /etc/cms-gardien.json`, puis `sudo systemctl restart cms-gardien`
- Changer l'adresse du panel (`CMS_URL`) annule les appareils : une clé ne vaut que pour l'adresse où elle a été créée. Il faut les enregistrer de nouveau.

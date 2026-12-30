# Audits de sécurité

## Relecture de la v1.8 (31/12/2026)
Deux regards : attaques sur une machine virtuelle identique au serveur, puis relecture par un second agent qui n'avait pas écrit le code. Rien n'a été essayé sur le serveur en ligne.

| Gravité | Défaut | Depuis | Correction |
|---|---|---|---|
| Élevée | Sauvegarde de nuit : un panel piraté pouvait remplacer un dossier de passage par un lien, et se faire donner un fichier de root | v1.7, **en ligne** | dossier de passage hors de portée du panel |
| Élevée | Script de mise à jour : disque plein pendant la copie de la base, le retour arrière remettait une copie coupée | v1.7 | la copie est comparée avant de pouvoir servir |
| Moyenne | Connexion SSH coupée pendant la mise à jour : panel laissé arrêté | v1.7 | retour arrière aussi sur coupure |
| Moyenne | Un cookie volé profitait de chaque nouveau Touch ID | v1.8 | cookie changé à chaque preuve |
| Moyenne | Alerte perdue si l'email ne partait pas ; faux « Réglé » ; fausse panne si on quittait la page | v1.8 | envoi noté après coup, confirmation en deux passages |
| Faible | Secrets mal masqués dans les journaux, nom d'appareil piégé dans le terminal, page nommée « Styles » introuvable, alerte HTTPS cachée par « lent » | v1.8 | corrigés, un test chacun |

Limite assumée : Touch ID n'affiche pas ce qu'on signe (voir [`SANTE.md`](SANTE.md), « Limite connue »).

Essayé sans succès pour l'attaquant : rejouer une preuve, faux site, autre appareil, autre clé avec le même identifiant, sans empreinte ; 45 routes appelées avec clé et code mais sans l'appareil ; chemins et en-têtes détournés ; panel piraté parlant au gardien et modifiant sa base ; CSS et HTML glissés dans chaque réglage ; adresses internes dans les sites suivis.

## Audit du 27/12/2026 (v1.7)

Tests menés sur une copie locale du panel, avec un faux GitHub et des comptes jetables. Rien n'a été attaqué en ligne. Méthode : relecture complète du code Go, 61 attaques automatisées, 3,6 millions d'essais aléatoires (fuzzing), puis correction et nouveau passage. Chaque défaut corrigé a un test ou une attaque qui le rejoue.

## Défauts trouvés et corrigés

| N° | Défaut | Qui pouvait | Gravité | Correction |
|---|---|---|---|---|
| 1 | Page de 120 Ko remplie de `{}` : 537 Mo de mémoire. Six ensemble figent un serveur de 1 Go (mesuré sur la v1.6 dans une machine de test, plus lente que le vrai serveur et sans mémoire d'échange) | tout compte connecté qui modifie un site en blocs | critique | taille des listes et de la page bornée avant la vérification, une vérification à la fois |
| 2 | Un nombre comme `1e999` faisait sauter tout le contrôle de coût des schémas | créateur, par import | haute | même lecture des nombres que la vérification, nombres hors limites refusés |
| 3 | 100 000 nombres géants (`1e999999`) bloquaient le serveur | créateur | haute | idem |
| 4 | 400 expressions régulières sur un long texte | créateur | haute | coût total calculé, renvois dépliés |
| 5 | Une expression appliquée 4 096 fois par renvois | créateur | haute | idem |
| 6 | Un million d'erreurs à lister : 874 Mo | créateur | haute | coût abaissé, 50 erreurs au plus, une vérification à la fois |
| 7 | Script bash, PHP ou programme collé dans une photo importée (.zip ou GitHub) : gardé et resservi | créateur | moyenne | photo relue en entier, tout ce qui ne sert pas à l'afficher est retiré |
| 8 | Position GPS et textes cachés gardés dans les photos importées | (vie privée) | moyenne | idem |
| 9 | 30 archives envoyées ensemble : 519 Mo | créateur | haute | un import à la fois par compte, deux en tout, texte borné au quota |
| 10 | 60 photos envoyées ensemble dépassaient la place autorisée (57 Mo pour 25) | créateur | faible | place recomptée photo par photo |
| 11 | Un inconnu pouvait empêcher un client d'activer son compte en se trompant exprès | tout le monde | moyenne | blocage par adresse retiré : le code fait 256 bits, il ne se devine pas |
| 12 | Codes de connexion envoyés sans limite (quota d'emails) | compte connecté | faible | 10 par heure et par compte |

## Renforcé par prévention (pas d'attaque réussie)

- Connexion ratée : même calcul pour un compte connu ou inconnu.
- Cookie `__Host-` : un autre sous-domaine ne peut pas le remplacer. Dix sessions au plus par compte.
- Mémoire des défis de connexion bornée. Envoi d'email limité à 15 s, chiffré obligatoirement dès qu'il y a un mot de passe.
- Base : ce qui est effacé l'est vraiment du fichier (`secure_delete`). Commande `panel sauvegarde`, qui vérifie sa copie.
- Export fabriqué avant l'envoi, historique lu sans charger les textes, GitHub lent chez l'un sans effet sur les autres.
- Adresse de page d'un site importé : `javascript:` et `//autre-site` refusés.
- Photos d'un client limitées à 500 Mo : une clé volée ne remplit pas le disque.

## Tout ce qui a été essayé

| Famille | Essais | Résultat |
|---|---|---|
| Injection SQL | 9 charges sur 18 points d'entrée (adresses, identifiants, corps, cookie, codes) ; relecture de toutes les requêtes | aucune ne passe, toutes les requêtes sont paramétrées |
| Injection de commande et d'options Git | `$( )`, accents graves, `;`, `\|`, `--upload-pack` ; relecture des appels à Git et Node | aucune, jamais de shell |
| Injection de gabarit | `{{ }}`, `${ }` | affichés tels quels |
| Fichiers dans un .zip | `.sh`, `.exe`, `.php`, `.svg`, `.html`, `.htaccess`, `../`, `/etc/cron.d`, 30 000 entrées, archive qui gonfle | seuls JSON et photos sont gardés, jamais exécutables |
| Envoi de photos | SVG, HTML, PHP, GIF, image géante, faux pixels, nom imposé, données cachées | refusés ou nettoyés |
| Traversée de chemin | 8 écritures de `../` sur 2 routes | aucune |
| Accès croisés (API) | 33 essais d'un créateur sur les sites des autres ; client, créateur et anonyme sur les 8 routes d'administration ; `?site=` forcé | aucun |
| Champs en trop | `role`, `public`, `proprietaire`, `owner` | refusés |
| Session et connexion | rejeu, 20 usages du même code à la fois, force brute, cookie falsifié, durée de réponse | défauts 11 et 12, corrigés |
| CSRF, CORS, en-têtes, DNS rebinding | écritures sans jeton, origine et hôte étrangers | refusés |
| XSS et CSS | pages publiques, aperçu, liens piégés, couleur piégée | rien ne s'exécute |
| SSRF | 15 schémas vers le disque, le cloud ou le réseau | refusés |
| Injection dans les emails | retours à la ligne, adresses multiples | refusées |
| Déni de service | schémas, textes, photos, archives, aperçus, historiques, en rafale | défauts 1 à 6 et 9, corrigés |
| Secrets | tout l'historique Git | aucun |
| Dépendances | `npm audit` : 0 alerte. Go 1.27.5. `golang.org/x/text` 0.14 a des failles connues, dans des parties que le panel n'utilise pas (`unicode/norm`) | à surveiller : `make securite` |

## Ce qui reste vrai

- **Un site mis en ligne par l'administrateur peut changer ensuite.** Rendre public le site d'un créateur, c'est lui faire confiance : il peut modifier son texte après. Ne rendre publics que les sites de gens connus.
- Un inconnu peut remplir les 100 places de sites, ou les 40 inscriptions par jour. Les comptes existants ne sont pas touchés ; l'administrateur ferme les inscriptions et supprime.
- Les pixels d'une photo peuvent toujours porter un message codé : rien ne l'exécute, le type est imposé.
- Pas testé : le vrai GitHub (il faut un jeton), et une attaque massive depuis des milliers d'adresses (c'est le rôle de Cloudflare).

## Mise en ligne répétée sur une vraie machine (28/12/2026)

Machine virtuelle de 1 Go, noyau 6.8, vrais systemd, Nginx, pare-feu et SSH, avec le binaire v1.6 en ligne et une copie du site pilote. Différences avec le vrai serveur : Ubuntu 24.04 au lieu de 22.04, pas de conteneurs Docker, faux serveur d'email, dépôt Git local.

| Essai | Résultat |
|---|---|
| `maj-cms-v17.sh` de la v1.6 à la v1.7, puis relancé une seconde fois | OK, comptes, clés et sites gardés |
| Enregistrement par un client dans le service enfermé | commit poussé, pages refaites par Node, visibles en ligne |
| Lecture des mots de passe système, des réglages, de la clé TLS, de Nginx ; écriture hors des dossiers ; métadonnées du cloud ; réseau privé | tout est refusé |
| 48 pages piégées envoyées par 12 en parallèle | 112 Mo au plus, aucun redémarrage, le site voisin répond en 0,3 s (une requête piégée a reçu une erreur 502 après 30 s d'attente) |
| 5 pannes provoquées : Node cassé, réseau coupé, mauvaise interface, binaire abîmé, Nginx arrêté | v1.6 remise ou gardée à chaque fois, comptes et droits intacts |
| Base et sites effacés, puis restaurés depuis la sauvegarde | OK |
| `durcir-serveur.sh`, puis redémarrage | port 8080 fermé, root refusé en SSH, tout repart seul |

Défaut trouvé pendant ces essais et corrigé : `durcir-serveur.sh` enregistrait toutes les règles du pare-feu, y compris celles de Docker. Il ne retire plus que la règle 8080.

Rejouer : `make test`, `make securite`.

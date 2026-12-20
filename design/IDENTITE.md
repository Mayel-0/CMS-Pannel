# Établi : identité de l'éditeur (v1.2)

Nom de travail : **Établi**. Le plan de travail où le commerçant arrange son site. Le mot est français, concret, et parle autant à une pizzeria qu'à une mairie.

Fichiers : `design/v1.2/` (maquette `editeur.html`, pistes `pistes.html`, variables `tokens.css`, règles `regles-affichage.md`, passation `editeur-handoff.md`, captures `captures/`).

## Trois pistes, une retenue

Même écran (Haut de page, 1 modification) : `captures/00-piste-a.png`, `-b`, `-c`.

| Piste | Idée | Verdict |
|---|---|---|
| **A. Établi** | En-tête vert sombre percé comme un panneau d'atelier, un seul jaune de mètre ruban pour Enregistrer, panneau gris vert clair | **Retenue** |
| B. Carnet de commandes | Lignes bleues, marge rouge, surligneur, tampon | Les lignes chargent un panneau long, et le bleu d'encre se confond avec le bleu du repère sur le site |
| C. Comptoir | Bleu ciel, marine, pastilles menthe, tout arrondi | Facile mais sans caractère : on reconnaît un outil SaaS, pas un atelier |

Pourquoi A : c'est la seule qui donne une ambiance d'atelier sans abîmer l'aperçu. Le vert gris est assez peu saturé pour passer à côté d'un site rouge, bleu ou beige, et il garde une seule couleur vive pour l'action qui compte.

## Parti pris couleur (en deux phrases)

Un vert d'établi sombre et peu saturé encadre l'écran : il recule derrière n'importe quel site client, comme une table sous l'objet qu'on répare. Un seul jaune de mètre ruban, réservé à Enregistrer et à la marque, dit sans ambiguïté où cliquer.

## Logo

Mot-symbole « établi » en Bricolage Grotesque gras, légèrement resserré (`font-stretch: 88%`). L'accent du é est remplacé par une **languette jaune en biais**, comme le bout d'un mètre ruban. Petite version (mobile, favicon) : le seul « é » dans une tuile vert foncé de 36 px.
Code : `.marque` et `.marque-tuile` dans `editeur.css`. Pas de dessin à part : c'est la police plus un pseudo-élément.

## Palette

| Nom | Valeur | Rôle |
|---|---|---|
| Établi | `#1B3832` | En-tête, écran de connexion, toast. Le cadre |
| Établi 2 | `#25473F` | Contrôles posés sur l'en-tête |
| Trait d'établi | `#769A8F` | Bords des contrôles de l'en-tête (≥ 3:1) |
| Plan | `#EEF3EF` | Fond du panneau de réglages |
| Plan 2 | `#DFE8E2` | Pastille des icônes, survols |
| Papier | `#FFFFFF` | Étiquettes de section et champs : ce qu'on remplit est blanc |
| Encre / Encre douce | `#15211D` / `#43534C` | Texte / aides (7,3:1 sur Plan) |
| Bord de champ | `#687A72` | Bord des champs (4,5:1 sur blanc) |
| **Mètre** | `#F5B82E` | Enregistrer, languette du logo, détail des icônes. Rien d'autre |
| Mètre foncé / voile | `#A8740A` / `#FDF0CF` | Ombre de la touche Enregistrer ; compteur et « à compléter » |
| Repère | `#0B57D0` | Inchangé : champ actif, contour sur le site, focus |
| Succès / Erreur | `#1C6B3D` / `#B3261E` (+ versions claires pour l'en-tête) | États d'enregistrement |

Contrastes vérifiés (AA) : blanc sur Établi 12,7:1 · Mètre sur Établi 7,1:1 · Encre sur Mètre 9,3:1 · Repère sur Plan 5,7:1 · Erreur claire sur Établi 7,7:1.

## Polices (hébergées par nous)

- **Bricolage Grotesque** (variable, OFL) : marque, titres, nom des sections, bouton Enregistrer. Un grotesque un peu irrégulier, fait main sans être fantaisie : le côté atelier passe par là. Le nom ne gâche rien.
- **Atkinson Hyperlegible Next** (variable, OFL) : tout le reste. Dessinée pour les personnes malvoyantes, elle succède à l'Atkinson de la v1 et garde le même rôle : des clients pas techniques, parfois âgés.
- Fichiers dans `design/v1.2/fonts/` (latin, woff2, 34 à 130 Ko), licences jointes. Aucun appel à Google Fonts.
- Échelle ratio 1,2 sur une base de 16 px : 13 · 15 · 16 · 19 · 23 · 28 px.

## Icônes et illustrations

- **Icônes** : dessinées pour Établi, trait 1,75 px sur une grille de 24, bouts arrondis, **un seul détail plein en jaune** par icône de section (la porte de la devanture, le soleil, le rouleau). Posées dans un œillet rond de 44 px, comme une étiquette percée. Aucune icône de bibliothèque, rien de Shopify.
- **Illustrations** : même trait, en plus épais (2,5 px), sur le motif du panneau perforé : une clé accrochée avec son étiquette jaune (connexion), un crochet libre avec une étiquette en pointillés (état vide). Jamais de personnage, jamais de dégradé.

## Formes et ombres

| Objet | Forme | Ombre |
|---|---|---|
| Champ | rayon 8 px, bord 1 px | aucune ; anneau bleu au focus |
| Étiquette de section | rayon 12 px, œillet rond à gauche | « posée » : 1 px net + 6 px très léger |
| Enregistrer | rayon 10 px | **dure, 3 px vers le bas** : une touche qu'on enfonce ; elle s'enfonce au clic |
| Ajouter / Plus de réglages | bord en tirets | aucune : c'est un emplacement vide |
| Menu, toast, dialogue | rayon 12 à 16 px | une seule ombre flottante |
| Pastilles (état, compteur) | arrondi complet | aucune |

Motif : points de panneau perforé tous les 14 px sur l'en-tête (7 % de blanc), 18 px sur la connexion.

## Ton des textes

- Vouvoiement, phrases courtes, verbes concrets : « Changer la photo », « Ajouter un dessert ».
- On parle du résultat, pas de la technique : « en ligne », « vos clients voient », jamais « publier », « commit », « slug », « JSON ».
- Rassurer d'abord dans les erreurs : « Vos modifications sont toujours là, rien n'est perdu. » Puis dire qui s'en occupe.
- Pas d'exclamation, pas d'emoji, pas de « Oups ».
- Référence : « Tout est en ligne depuis 14 h 32 », « 3 modifications pas encore en ligne », « C'est en ligne. Vos clients voient déjà la nouvelle page d'accueil. »

## Micro-animations (désactivées si mouvement réduit)

1. **Le tampon** : au succès, la coche du bouton se pose avec un petit rebond (220 ms, `--m-tampon`). Le toast monte de 12 px.
2. **L'arrivée** : une section ouverte glisse de 12 px depuis la droite en apparaissant (220 ms).
3. **La règle** : quand un champ prend le focus, une barre bleue de 4 px pousse le long du champ, de haut en bas (220 ms).

La touche Enregistrer s'enfonce de 3 px au clic (140 ms). Rien ne clignote et rien ne bouge tout seul.

## Choix anti-générique

Police : Bricolage + Atkinson, pas d'Inter. Palette : vert d'établi + jaune de mètre ruban, ni crème/terracotta ni violet. Structure : étiquettes percées et panneau perforé tirés de l'atelier, pas de cartes « icône + titre » interchangeables. Sans le logo, on reconnaît encore un atelier.

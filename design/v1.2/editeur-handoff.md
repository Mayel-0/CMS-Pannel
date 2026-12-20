# Éditeur v1.2 « Établi » : passation (MAEL-449)

Maquette : `design/v1.2/editeur.html` (ouvrir dans un navigateur ; la boîte noire en bas à droite sert seulement à changer d'écran, `?propre` la cache). Variables : `tokens.css`. Styles de la maquette : `editeur.css`. Règles champ par champ : `regles-affichage.md`. Identité : `design/IDENTITE.md`. Captures : `captures/` (ordinateur 1440 × 900, mobile 390 × 844).

L'aperçu ne change pas (cadre, pont, repère bleu). Tout se passe dans l'en-tête, le panneau de gauche, la connexion et les états.

## Ce qui change par rapport à la v1.1

| Où | v1.1 | v1.2 |
|---|---|---|
| Couleurs, polices | `:root` de `styles.css` | remplacer par `tokens.css` ; copier `fonts/` dans `web/public/fonts/` |
| En-tête | blanc, 56 px | vert « établi » 64 px avec motif perforé ; marque + nom du site à gauche |
| Tout annuler | bouton dans l'en-tête | dans **Menu** seulement (« Tout annuler depuis le dernier enregistrement »), visible s'il y a des modifications |
| Enregistrer | bouton noir | touche jaune avec le nombre de modifications ; quand tout est en ligne : bouton en creux « ✓ Enregistré » (`aria-disabled`) |
| État | à gauche des boutons de taille | **juste avant Enregistrer** : « Tout est en ligne depuis 14 h 32 » · « 2 modifications pas encore en ligne » · « Mise en ligne… » · « En ligne à 14 h 32 » · « Pas enregistré » |
| Menu | texte « Menu » | icône + « Menu » (texte masqué sous 900 px, gardé pour les lecteurs d'écran) |
| Informations générales | « Informations générales du site » | « Infos du site » (dans la liste des pages + Menu + note en bas de la liste des sections) |
| Liste des sections | lignes à 48 px | étiquettes blanches 76 px min., icône dans un œillet, nom + phrase d'aide |
| « Toutes les sections » | | « Toutes les parties » |
| Compteur | toujours visible | à partir de 80 % de la limite (G4) |
| Plus de réglages, champs masqués | | nouveaux (G2, G3, G5) |
| Échec | bandeau sous l'en-tête | carte `.alerte` en haut du panneau, `role="alert"`, bouton Réessayer |
| Succès | texte vert | état + tampon sur le bouton + toast 4 s en bas à gauche |
| Mobile < 900 px | actions dans l'en-tête | en-tête : tuile « é », page, Menu. **Pied** : ligne d'état + annuler/rétablir, puis bascule Modifier/Aperçu + Enregistrer, sous le pouce |
| Taille Ordinateur/Mobile | | inchangée, restylée en bascule sur l'en-tête ; masquée sous 900 px comme avant |

Les tests qui cherchent le bouton « Enregistrer » quand rien n'est modifié trouveront « Enregistré » : le nom visible doit rester dans le nom accessible (RGAA 7.1 / WCAG 2.5.3), ne pas forcer un `aria-label`.

## Composants (classes de la maquette)

- `.entete` > `.entete__site` (`.marque`, `.marque-tuile` sous 900 px, `.entete__client`) · `.entete__page` (`.select-sombre`) · `.entete__droite` (`.taille`, `.historique-edition`, `.etat`, `.enregistrer`, `.menu`)
- `.panneau` > `.panneau__dedans` > `.panneau__tete`, `.panneau__aide`, `ul.sections` > `button.etiquette` (`.etiquette__oeillet`, `__nom`, `__aide`) · `.panneau__note`
- `section.reglages` > `.reglages__tete` (collante : `.retour`, `.reglages__titre`, `.reglages__aide`) · `.champs` > `.champ` · `fieldset.groupe` · `.photo` · `.ajouter` · `details.bloc` · `details.plus`
- `.compteur` (`--limite`), `.alerte`, `.toast`, `.vide`, `.vide-liste`, `.voile` > `.dialogue`, `.pied`
- Écran de connexion : `.connexion` > `.connexion__etabli` + `form.connexion__form` (les deux étapes)

Icônes : sprite en haut de `editeur.html`, à reprendre en composants React (`<Icone nom="vitrine" />`). La classe `.a` porte le détail jaune.

## Accessibilité

- Focus : 3 px bleu repère sur fond clair, **3 px jaune** sur l'en-tête, le pied mobile et l'écran de connexion (7,1:1).
- Contrastes AA vérifiés pour chaque couple texte/fond de `tokens.css` (valeurs en commentaire).
- Cibles : boutons 40 à 48 px, étiquettes 76 px, Enregistrer 44 px (48 px sur mobile).
- Statut : `.etat` en `role="status"` (un seul annoncé : celui de l'en-tête sur ordinateur, celui du pied sur mobile, l'autre en `display: none`). Toast en `role="status"`. Échec en `role="alert"`.
- Compteur : créé seulement à 80 %, `aria-live="polite"`, ajouté à l'`aria-describedby` du champ.
- `details.plus` : natif, clavier OK. Le bouton `.ajouter` met le focus dans le premier champ révélé.
- Menu : bouton de divulgation inchangé (Échap ferme et rend le focus).
- Mouvement réduit : toutes les transitions et animations coupées.

## Marqueurs de schéma proposés

`x-niveau`, `x-si`, `x-ajouter`, `x-icone` : détail dans `regles-affichage.md`. Sans eux l'éditeur applique des valeurs par défaut (`alt`, `seo`, `libelles` repliés ; icône `etiquette`). Les noms et phrases d'aide des sections de Croustill' sont proposés au §3 du même fichier ; ils vont dans les schémas du site (`title`, `description`).

## Choix anti-générique

Police : Bricolage Grotesque (titres) + Atkinson Hyperlegible Next (texte), pas d'Inter. Palette : vert d'établi + jaune de mètre ruban, un seul jaune à l'écran. Structure : étiquettes percées, panneau perforé, touche enfoncée, tirés de l'atelier. Détails dans `design/IDENTITE.md`.

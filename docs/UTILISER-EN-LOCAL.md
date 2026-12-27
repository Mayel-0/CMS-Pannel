# Utiliser le panel sur son ordinateur

La version locale est le même programme que le panel en ligne. Elle n'écoute que sur votre machine et n'est reliée à aucun serveur : ce que vous y faites reste chez vous.

## 1. Lancer

Avec le code source (Go 1.26 et Node 22) :

```sh
make local
```

Avec un programme déjà construit (`make release`, dossier `dist/`) :

```sh
./panel-mac-apple local        # Mac M1 et suivants (panel-mac-intel sinon)
./panel-linux local
panel-windows.exe local
```

Le terminal affiche l'adresse à ouvrir (http://localhost:8080) et le dossier où tout est rangé. Laissez-le ouvert : c'est lui qui affiche vos codes.

| Option | Effet | Par défaut |
|---|---|---|
| `-donnees DOSSIER` | où ranger les comptes, les sites et les versions | `donnees-cms` dans le dossier courant |
| `-port 9000` | autre port | `8080` |
| `-config sites.yaml` | ouvrir aussi des sites existants (voir `sites.example.yaml`) | aucun |

## 2. Créer son compte

1. « Créer un compte », avec votre adresse. Elle sert seulement à vous reconnaître : aucun email ne part.
2. Copiez le code d'activation affiché dans le terminal (ou ouvrez le lien juste en dessous).
3. Téléchargez votre fichier de clé et gardez-le : il est demandé à chaque connexion.
4. Connectez-vous avec la clé, puis le code à 6 chiffres du terminal.

Le premier compte activé est le propriétaire (administrateur) de cette copie.

## 3. Créer un site

« Créer un site », puis le choix qui compte :

- **Dans un dossier de cet ordinateur** : rien à relier. Chaque enregistrement garde une version (les 100 dernières), et « Versions enregistrées » permet de revenir en arrière.
- **Dans un dépôt GitHub** : pareil, et chaque enregistrement est aussi un commit. Il faut un jeton, voir [STUDIO.md](STUDIO.md#github).

On peut changer d'avis plus tard dans les réglages du site.

## 4. Où sont les fichiers

```
donnees-cms/
  accounts.db         comptes, liste des sites, jetons GitHub chiffrés
  coffre.key          clé qui déchiffre ces jetons : ne la partagez pas
  sites/<site>/
    content/          textes : manifest.json (les pages), une page = un fichier, schema/
    uploads/          photos
  versions/<site>/    une copie des textes par enregistrement
  corbeille/          sites supprimés, récupérables à la main
```

Sauvegarder, c'est copier ce dossier. Repartir de zéro, c'est le supprimer.

## 5. Mettre son site en ligne

Réglages du site, « Télécharger le site » : l'archive contient `index.html` et une page par dossier, avec les photos, la feuille de style et les polices. Déposez-la telle quelle chez un hébergeur de fichiers (GitHub Pages, Netlify, Nginx…).

## Si ça bloque

| Problème | Solution |
|---|---|
| « address already in use » | un autre programme prend le port : `-port 9000` |
| Page blanche | l'interface n'est pas construite : lancez `make local` et non `go run` |
| « navigateur trop ancien » | Chrome 137, Firefox 129 ou Safari 17 au minimum |
| Changer de clé | « Changer ma clé », sur « Vos sites » |
| Clé perdue | `./bin/panel account reissue -db donnees-cms/accounts.db -email vous@exemple.fr` donne un nouveau code d'activation |
| macOS refuse d'ouvrir le programme téléchargé | construisez-le vous-même avec `make local`, ou autorisez-le dans Réglages, Confidentialité et sécurité |

package blocs

import "fmt"

// Modele est une page proposée à la création d'un site.
type Modele struct {
	ID    string `json:"id"`
	Nom   string `json:"nom"`
	Aide  string `json:"aide"`
	Coche bool   `json:"coche,omitempty"` // proposée cochée
}

// Modeles : dans l'ordre d'affichage. L'accueil n'y est pas, il est toujours créé.
var Modeles = []Modele{
	{"contact", "Contact", "Vos coordonnées, vos horaires, le plan.", true},
	{"produits", "Produits", "Une liste avec photos et prix.", true},
	{"services", "Services", "Ce que vous proposez, une carte par service.", false},
	{"apropos", "À propos", "Qui vous êtes, avec une photo.", false},
	{"galerie", "Galerie", "Vos photos.", false},
	{"questions", "Questions fréquentes", "Des réponses qui s'ouvrent au clic.", false},
	{"mentions", "Mentions légales", "Obligatoires pour un site professionnel. Lien en pied de page.", false},
}

type o = map[string]any

func bloc(n int, typ string, v o) o {
	v["id"], v["type"] = fmt.Sprintf("b%d", n), typ
	return v
}

func page(titre string, blocs ...o) o {
	l := make([]any, len(blocs))
	for i, b := range blocs {
		l[i] = b
	}
	return o{"titre": titre, "description": "", "blocs": l}
}

// Les textes disent quoi écrire à leur place : aucun avis, chiffre ni nom inventé qui pourrait rester en ligne.
func contenuDe(modele, label string) o {
	entete := func(texte string) o {
		return bloc(1, "entete", o{"titre": label, "texte": texte, "presentation": "sobre"})
	}
	switch modele {
	case "accueil":
		return page("",
			bloc(1, "entete", o{"titre": "Dites ici ce que vous faites, et où", "texte": "Une phrase suffit : votre métier, votre commune, ce qui vous distingue.",
				"presentation": "cote", "photo": "", "bouton": "Nous contacter", "lien": "/contact"}),
			bloc(2, "duo", o{"titre": "Présentez-vous", "texte": "Racontez en quelques lignes votre activité.\n\nUne vraie photo de votre lieu ou de votre travail vaut mieux qu'une image trouvée en ligne.", "photo": "", "cote": "droite"}),
			bloc(3, "contact", o{"titre": "Nous trouver", "texte": "", "horaires": true, "carte": true}))
	case "contact":
		return page(label, entete("Le plus simple pour vous joindre : téléphone, email ou visite."),
			bloc(2, "contact", o{"titre": "Coordonnées", "texte": "", "horaires": true, "carte": true}))
	case "produits":
		return page(label, entete("Ce que vous vendez, avec les prix."),
			bloc(2, "produits", o{"titre": "", "presentation": "photos", "produits": []any{
				o{"nom": "Premier produit", "prix": "", "description": "Décrivez-le en une phrase.", "photo": ""},
				o{"nom": "Deuxième produit", "prix": "", "description": "", "photo": ""}}}))
	case "services":
		return page(label, entete("Ce que vous proposez, et pour qui."),
			bloc(2, "cartes", o{"titre": "", "colonnes": "2", "cartes": []any{
				o{"titre": "Premier service", "texte": "Ce que le client obtient, en une ou deux phrases.", "photo": ""},
				o{"titre": "Deuxième service", "texte": "", "photo": ""}}}))
	case "apropos":
		return page(label, entete("Votre parcours, votre lieu, votre façon de travailler."),
			bloc(2, "duo", o{"titre": "Notre histoire", "texte": "Quand et pourquoi vous avez commencé.", "photo": "", "cote": "droite"}))
	case "galerie":
		return page(label, entete(""), bloc(2, "galerie", o{"titre": "", "photos": []any{}}))
	case "questions":
		return page(label, entete("Les questions qu'on vous pose souvent."),
			bloc(2, "questions", o{"titre": "", "questions": []any{o{"question": "Une question qu'on vous pose souvent ?", "reponse": "Votre réponse."}}}))
	case "mentions":
		return page(label, bloc(1, "titre", o{"texte": label, "niveau": "grand"}),
			bloc(2, "texte", o{"texte": "Éditeur du site : nom, adresse, téléphone, email, numéro SIREN.\n\nDirecteur de la publication : nom.\n\nHébergeur : nom, adresse, téléphone."}))
	}
	return page(label, bloc(1, "titre", o{"texte": label, "niveau": "grand"}), bloc(2, "texte", o{"texte": "Écrivez ici votre texte."}))
}

func infosDe(d Demande) o {
	theme := d.Theme
	if _, ok := themes[theme]; !ok {
		theme = "foret"
	}
	return o{"nom": d.Nom, "logo": "", "slogan": "", "theme": theme, "couleur": "", "police": "atelier", "coins": "doux",
		"telephone": "", "email": "", "adresse": "", "horaires": []any{}, "reseaux": []any{}}
}

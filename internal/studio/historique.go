package studio

import (
	"net/http"

	"github.com/Mayel-0/CMS-Pannel/internal/api"
	"github.com/Mayel-0/CMS-Pannel/internal/history"
	"github.com/Mayel-0/CMS-Pannel/internal/versions"
)

// Historique renvoie les versions d'un site créé depuis le panel ; ok est faux pour un site de sites.yaml.
// L'identifiant, qui permet de restaurer, n'est donné qu'à qui gère le site.
func (s *Service) Historique(r *http.Request) (entries []history.Entry, ok bool, err error) {
	c, trouve := s.Acces(r)
	if !trouve || c.Site == nil {
		return nil, false, nil
	}
	list, err := versions.List(s.dossierVersions(c.ID))
	out := make([]history.Entry, 0, len(list))
	for _, v := range list {
		e := history.Entry{Date: v.Date, Page: v.Page, Note: v.Note, By: v.By}
		if c.Gerer {
			e.ID = v.ID
		}
		out = append(out, e)
	}
	return out, true, err
}

// Info complète GET /api/site pour l'éditeur.
func (s *Service) Info(r *http.Request) api.SiteInfo {
	info := api.SiteInfo{Contact: s.Registre.Contact()}
	c, ok := s.Acces(r)
	if !ok {
		return info
	}
	info.ID, info.Manage = c.ID, c.Gerer
	if c.Static != nil {
		info.Name = c.Static.Name
		return info
	}
	info.Name, info.Mode = c.Site.Name, c.Site.Mode
	if c.Gerer {
		info.Repo = c.Site.Repo
	}
	if c.Site.Public {
		info.Public = "/s/" + c.ID + "/"
	}
	return info
}

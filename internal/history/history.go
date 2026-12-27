// Package history construit le journal des modifications d'un site à partir des commits de main.
// Lecture seule : aucune fonction ne modifie le dépôt.
package history

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const (
	// DefaultLimit borne le journal renvoyé au client.
	DefaultLimit = 50

	subjectPrefix = "contenu: page "
	authorPrefix  = "Par: "
	fieldSep      = "\x1f"
	recordSep     = "\x1e"
	gitWaitDelay  = time.Second // voir publish : ne pas rester bloqué après la limite de temps
)

// Entry est une ligne du journal : quand, quelle page, par qui.
type Entry struct {
	Date time.Time `json:"date"`
	Page string    `json:"page"`
	By   string    `json:"by,omitempty"`
	// ID et Note : versions en fichiers seulement (sites créés depuis le panel). Un ID peut être restauré.
	ID   string `json:"id,omitempty"`
	Note string `json:"note,omitempty"`
}

// Read renvoie les dernières publications de main dans le clone dir, de la plus récente à la plus ancienne.
// Seuls les commits écrits par le panel (objet « contenu: page … ») apparaissent.
func Read(ctx context.Context, dir string, limit int) ([]Entry, error) {
	if limit <= 0 {
		limit = DefaultLimit
	}
	format := "--format=%aI" + fieldSep + "%s" + fieldSep + "%b" + recordSep
	cmd := exec.CommandContext(ctx, "git", "log", "main", "--no-merges", "--grep=^"+subjectPrefix, format)
	cmd.Dir = dir
	cmd.WaitDelay = gitWaitDelay
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git log : %w : %s", err, strings.TrimSpace(stderr.String()))
	}
	return parse(stdout.String(), limit)
}

func parse(raw string, limit int) ([]Entry, error) {
	entries := []Entry{}
	for _, rec := range strings.Split(raw, recordSep) {
		rec = strings.TrimSpace(rec)
		if rec == "" {
			continue
		}
		f := strings.SplitN(rec, fieldSep, 3)
		if len(f) != 3 || !strings.HasPrefix(f[1], subjectPrefix) {
			continue
		}
		date, err := time.Parse(time.RFC3339, f[0])
		if err != nil {
			return nil, fmt.Errorf("date de commit illisible : %w", err)
		}
		entries = append(entries, Entry{
			Date: date.UTC(),
			Page: strings.TrimPrefix(f[1], subjectPrefix),
			By:   author(f[2]),
		})
		if len(entries) == limit {
			break
		}
	}
	return entries, nil
}

func author(body string) string {
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, authorPrefix) {
			return strings.TrimSpace(strings.TrimPrefix(line, authorPrefix))
		}
	}
	return ""
}

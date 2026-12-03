package store

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

var allowedRoots = []string{"content", "uploads"}

const (
	dirMode  = 0o755
	fileMode = 0o644
)

// Local stocke le contenu d'un site dans un dossier du disque.
type Local struct {
	root string // chemin absolu, symlinks résolus
}

var _ ContentStore = (*Local)(nil)

// NewLocal crée un store sur le dossier racine d'un site.
func NewLocal(root string) (*Local, error) {
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, fmt.Errorf("racine du site %q : %w", root, err)
	}
	abs, err := filepath.Abs(resolved)
	if err != nil {
		return nil, err
	}
	return &Local{root: abs}, nil
}

// Read lit un fichier de content/** ou uploads/**.
func (l *Local) Read(p string) ([]byte, error) {
	full, err := l.resolve(p)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(full)
}

// Write écrit (de façon atomique) un fichier de content/** ou uploads/**.
func (l *Local) Write(p string, data []byte) error {
	full, err := l.resolve(p)
	if err != nil {
		return err
	}
	dir := filepath.Dir(full)
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return err
	}
	// Re-vérifie après création : un lien symbolique ne doit pas sortir du site.
	if _, err := l.resolve(p); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(fileMode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), full)
}

// resolve valide le chemin relatif et renvoie le chemin disque absolu.
func (l *Local) resolve(p string) (string, error) {
	rel, err := cleanRelative(p)
	if err != nil {
		return "", err
	}
	full := filepath.Join(l.root, filepath.FromSlash(rel))
	if err := l.ensureInside(full); err != nil {
		return "", err
	}
	return full, nil
}

// cleanRelative n'accepte que des chemins propres sous content/ ou uploads/.
func cleanRelative(p string) (string, error) {
	if p == "" || strings.ContainsAny(p, "\x00\\") || strings.HasPrefix(p, "/") {
		return "", ErrPathNotAllowed
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return "", ErrPathNotAllowed
		}
	}
	clean := path.Clean(p)
	for _, root := range allowedRoots {
		if strings.HasPrefix(clean, root+"/") {
			return clean, nil
		}
	}
	return "", ErrPathNotAllowed
}

// ensureInside suit les liens symboliques du plus profond ancêtre existant
// (et du fichier lui-même s'il existe) et exige de rester dans la racine.
func (l *Local) ensureInside(full string) error {
	probe := full
	for {
		resolved, err := filepath.EvalSymlinks(probe)
		if err == nil {
			if resolved != l.root && !strings.HasPrefix(resolved, l.root+string(filepath.Separator)) {
				return ErrPathNotAllowed
			}
			return nil
		}
		if !os.IsNotExist(err) {
			return err
		}
		next := filepath.Dir(probe)
		if next == probe {
			return ErrPathNotAllowed
		}
		probe = next
	}
}

// CheckPath indique si un chemin relatif est autorisé en écriture (content/** ou uploads/**).
func CheckPath(p string) error {
	_, err := cleanRelative(p)
	return err
}

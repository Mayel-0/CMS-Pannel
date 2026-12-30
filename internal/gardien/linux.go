//go:build linux

package gardien

import (
	"bufio"
	"bytes"
	"context"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Linux agit sur la vraie machine. Chaque commande est écrite ici en entier ; rien ne vient de la demande, sauf un nom
// de conteneur déjà vérifié contre la liste permise.
type Linux struct {
	docker *http.Client
	cpu    [2]uint64
}

const (
	priseDocker  = "/var/run/docker.sock"
	lignes       = 200
	maxJournal   = 64 << 10
	attenteSys   = 20 * time.Second
	attenteConte = 40 * time.Second
)

// NouveauLinux se relie à Docker par sa prise locale.
func NouveauLinux() *Linux {
	return &Linux{docker: &http.Client{Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", priseDocker)
	}}}}
}

func systemctl(ctx context.Context, args ...string) (string, error) {
	ctx, fin := context.WithTimeout(ctx, attenteSys)
	defer fin()
	out, err := exec.CommandContext(ctx, "/usr/bin/systemctl", args...).CombinedOutput() //nolint:gosec // arguments fixes
	if err != nil {
		return "", fmt.Errorf("systemctl %s : %w : %s", strings.Join(args, " "), err, bytes.TrimSpace(out))
	}
	return string(out), nil
}

func (l *Linux) Demarrer(ctx context.Context, u string) error {
	_, err := systemctl(ctx, "start", "--no-block", u)
	return err
}
func (l *Linux) Relancer(ctx context.Context, u string) error {
	_, err := systemctl(ctx, "restart", u)
	return err
}
func (l *Linux) Recharger(ctx context.Context, u string) error {
	_, err := systemctl(ctx, "reload", u)
	return err
}

func (l *Linux) appel(ctx context.Context, methode, chemin string, attente time.Duration, max int64) ([]byte, error) {
	ctx, fin := context.WithTimeout(ctx, attente)
	defer fin()
	req, err := http.NewRequestWithContext(ctx, methode, "http://docker"+chemin, nil)
	if err != nil {
		return nil, err
	}
	res, err := l.docker.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, max))
	if err == nil && res.StatusCode >= 400 {
		err = fmt.Errorf("docker : %d %s", res.StatusCode, bytes.TrimSpace(raw))
	}
	return raw, err
}

func (l *Linux) RelancerConteneur(ctx context.Context, nom string) error {
	if !NomConteneur.MatchString(nom) {
		return errors.New("nom de conteneur invalide")
	}
	_, err := l.appel(ctx, http.MethodPost, "/containers/"+url.PathEscape(nom)+"/restart?t=10", attenteConte, 4<<10)
	return err
}

func (l *Linux) JournalService(ctx context.Context, u string) (string, error) {
	ctx, fin := context.WithTimeout(ctx, attenteSys)
	defer fin()
	out, err := exec.CommandContext(ctx, "/usr/bin/journalctl", "-u", u, "-n", strconv.Itoa(lignes), "--no-pager", "-o", "short-iso", "--no-hostname").Output() //nolint:gosec
	return fin64(out), err
}

func fin64(b []byte) string {
	if len(b) > maxJournal {
		b = b[len(b)-maxJournal:]
	}
	return strings.ToValidUTF8(string(b), "?")
}

func (l *Linux) JournalConteneur(ctx context.Context, nom string) (string, error) {
	if !NomConteneur.MatchString(nom) {
		return "", errors.New("nom de conteneur invalide")
	}
	raw, err := l.appel(ctx, http.MethodGet, "/containers/"+url.PathEscape(nom)+"/logs?stdout=1&stderr=1&timestamps=1&tail="+strconv.Itoa(lignes), attenteSys, 1<<20)
	return fin64(demeler(raw)), err
}

// demeler retire les en-têtes de 8 octets que Docker met devant chaque morceau (absents si le conteneur a un terminal).
func demeler(b []byte) []byte {
	var out []byte
	for r := b; len(r) > 0; {
		if len(r) < 8 || r[0] > 2 || r[1] != 0 || r[2] != 0 || r[3] != 0 {
			return append(out, r...)
		}
		n := int(binary.BigEndian.Uint32(r[4:8]))
		r = r[8:]
		if n > len(r) {
			n = len(r)
		}
		out, r = append(out, r[:n]...), r[n:]
	}
	return out
}

// Mesurer lit l'état. Une information qui manque reste vide : le reste s'affiche quand même.
func (l *Linux) Mesurer(c Config) Etat {
	e := Etat{Date: time.Now().UTC(), Coeurs: runtime.NumCPU(), Services: []Service{}, Conteneurs: []ConteneurVu{}, Certificats: []Certificat{}}
	mem := nombres("/proc/meminfo")
	e.Memoire = Jauge{Pris: (mem["MemTotal"] - mem["MemAvailable"]) << 10, Total: mem["MemTotal"] << 10}
	e.Swap = Jauge{Pris: (mem["SwapTotal"] - mem["SwapFree"]) << 10, Total: mem["SwapTotal"] << 10}
	if raw, err := os.ReadFile("/proc/loadavg"); err == nil {
		_, _ = fmt.Sscan(string(raw), &e.Charge[0], &e.Charge[1], &e.Charge[2])
	}
	if raw, err := os.ReadFile("/proc/uptime"); err == nil {
		var s float64
		_, _ = fmt.Sscan(string(raw), &s)
		e.Allume = int64(s)
	}
	e.CPU = l.processeur()
	var fs syscall.Statfs_t
	if syscall.Statfs("/", &fs) == nil { // comme « df » : la place gardée pour root compte comme prise
		b := uint64(fs.Bsize) //nolint:gosec
		pris := (fs.Blocks - fs.Bfree) * b
		e.Disque = Jauge{Pris: pris, Total: pris + fs.Bavail*b}
	}
	for _, s := range c.Services {
		e.Services = append(e.Services, service(s))
	}
	e.Conteneurs, e.Docker = l.conteneurs()
	e.Sauvegardes, e.Certificats, e.Paquets = sauvegardes(c.Sauvegardes), certificats(), paquets()
	return e
}

func nombres(p string) map[string]uint64 {
	out := map[string]uint64{}
	f, err := os.Open(p)
	if err != nil {
		return out
	}
	defer f.Close()
	for s := bufio.NewScanner(f); s.Scan(); {
		if k, v, ok := strings.Cut(s.Text(), ":"); ok {
			n, _ := strconv.ParseUint(strings.TrimSuffix(strings.TrimSpace(v), " kB"), 10, 64)
			out[k] = n
		}
	}
	return out
}

func (l *Linux) processeur() float64 {
	raw, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0
	}
	ligne, _, _ := strings.Cut(string(raw), "\n")
	var tout, repos uint64
	for i, f := range strings.Fields(ligne) {
		n, _ := strconv.ParseUint(f, 10, 64)
		if i >= 1 && i <= 8 {
			tout += n
		}
		if i == 4 || i == 5 {
			repos += n
		}
	}
	dt, dr := tout-l.cpu[0], repos-l.cpu[1]
	l.cpu = [2]uint64{tout, repos}
	if dt == 0 || dr > dt {
		return 0
	}
	return float64(dt-dr) * 100 / float64(dt)
}

func service(nom string) Service {
	s := Service{Nom: nom, Etat: "inconnu"}
	out, err := systemctl(context.Background(), "show", "-p", "ActiveState,ActiveEnterTimestamp,MemoryCurrent,NRestarts,LoadState", "--", nom)
	if err != nil {
		return s
	}
	for _, l := range strings.Split(out, "\n") {
		k, v, _ := strings.Cut(l, "=")
		switch k {
		case "LoadState":
			if v == "not-found" {
				s.Etat = "absent"
			}
		case "ActiveState":
			if s.Etat != "absent" {
				s.Etat = v
			}
		case "ActiveEnterTimestamp":
			if t, err := time.Parse("Mon 2006-01-02 15:04:05 MST", v); err == nil {
				s.Depuis = t.UTC().Format(time.RFC3339)
			}
		case "MemoryCurrent":
			if n, err := strconv.ParseUint(v, 10, 64); err == nil && n < 1<<50 {
				s.Memoire = n
			}
		case "NRestarts":
			s.Relance, _ = strconv.Atoi(v)
		}
	}
	return s
}

func (l *Linux) conteneurs() ([]ConteneurVu, bool) {
	out := []ConteneurVu{}
	raw, err := l.appel(context.Background(), http.MethodGet, "/containers/json?all=1", 10*time.Second, 1<<20)
	if err != nil {
		return out, false
	}
	var liste []struct {
		Names         []string
		State, Status string
	}
	if json.Unmarshal(raw, &liste) != nil {
		return out, false
	}
	for _, c := range liste {
		if len(c.Names) > 0 {
			out = append(out, ConteneurVu{Nom: strings.TrimPrefix(c.Names[0], "/"), Etat: c.State, Texte: enFrancais(c.Status)})
		}
	}
	slices.SortFunc(out, func(a, b ConteneurVu) int { return strings.Compare(a.Nom, b.Nom) })
	return out, true
}

var motsDocker = strings.NewReplacer("About an hour", "une heure", "About a minute", "une minute", "Less than a second", "un instant", "an hour", "une heure", "a minute", "une minute",
	"seconds", "secondes", "second", "seconde", "hours", "heures", "hour", "heure", "days", "jours", "day", "jour", "weeks", "semaines", "week", "semaine", "months", "mois", "month", "mois", "years", "ans", "year", "an")

var sortie = regexp.MustCompile(`^Exited \((\d+)\) (.+) ago$`)

// enFrancais : « Exited (1) 2 hours ago » devient « arrêté il y a 2 heures (code 1) ».
func enFrancais(s string) string {
	if m := sortie.FindStringSubmatch(s); m != nil {
		return "arrêté il y a " + motsDocker.Replace(m[2]) + " (code " + m[1] + ")"
	}
	if d, ok := strings.CutPrefix(s, "Up "); ok {
		d = strings.NewReplacer("(healthy)", "(en forme)", "(unhealthy)", "(ne répond pas)", "(health: starting)", "(démarre)", "(Paused)", "(en pause)").Replace(d)
		return "depuis " + motsDocker.Replace(d)
	}
	return s
}

func sauvegardes(dir string) (s Sauvegardes) {
	l, _ := filepath.Glob(filepath.Join(dir, "cms-*.tar.gz"))
	for _, p := range l {
		i, err := os.Stat(p)
		if err != nil {
			continue
		}
		s.Nombre++
		if t := i.ModTime().UTC(); s.Derniere == nil || t.After(*s.Derniere) {
			s.Derniere, s.Taille = &t, i.Size()
		}
	}
	return s
}

func certificats() []Certificat {
	out := []Certificat{}
	l, _ := filepath.Glob("/etc/letsencrypt/live/*/cert.pem")
	for _, p := range l {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if b, _ := pem.Decode(raw); b != nil {
			if c, err := x509.ParseCertificate(b.Bytes); err == nil {
				out = append(out, Certificat{filepath.Base(filepath.Dir(p)), c.NotAfter.UTC()})
			}
		}
	}
	return out
}

var chiffres = regexp.MustCompile(`(?m)^(\d+) .*$`)

// paquets lit ce qu'Ubuntu a déjà compté ; rien n'est lancé.
func paquets() (p Paquets) {
	_, err := os.Stat("/var/run/reboot-required")
	p.Redemarrer = err == nil
	raw, err := os.ReadFile("/var/lib/update-notifier/updates-available")
	if err != nil {
		return p
	}
	for _, m := range chiffres.FindAllStringSubmatch(string(raw), -1) {
		n, _ := strconv.Atoi(m[1])
		if strings.Contains(m[0], "security") {
			p.Securite = n
		} else if p.Total == 0 {
			p.Total = n
		}
	}
	return p
}

// ——— Prise ———

// prise n'admet que le compte du panel (et root) : l'identité vient du noyau, pas du message.
type prise struct {
	net.Listener
	uid uint32
}

func (p prise) Accept() (net.Conn, error) {
	for {
		c, err := p.Listener.Accept()
		if err != nil {
			return nil, err
		}
		if uid, ok := uidDe(c); ok && (uid == p.uid || uid == 0) {
			return c, nil
		}
		c.Close()
	}
}

func uidDe(c net.Conn) (uid uint32, ok bool) {
	u, est := c.(*net.UnixConn)
	if !est {
		return 0, false
	}
	brut, err := u.SyscallConn()
	if err != nil {
		return 0, false
	}
	_ = brut.Control(func(fd uintptr) {
		if cred, err := syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED); err == nil {
			uid, ok = cred.Uid, true
		}
	})
	return uid, ok
}

// Prise reprend celle ouverte par systemd (cms-gardien.socket), déjà rangée au bon groupe.
func Prise(utilisateur string) (net.Listener, error) {
	u, err := user.Lookup(utilisateur)
	if err != nil {
		return nil, err
	}
	uid, err := strconv.ParseUint(u.Uid, 10, 32)
	if err != nil {
		return nil, err
	}
	if os.Getenv("LISTEN_PID") != strconv.Itoa(os.Getpid()) || os.Getenv("LISTEN_FDS") != "1" {
		return nil, errors.New("le gardien est démarré par cms-gardien.socket (systemd)")
	}
	f := os.NewFile(3, "prise")
	l, err := net.FileListener(f)
	f.Close()
	if err != nil {
		return nil, err
	}
	return prise{l, uint32(uid)}, nil
}

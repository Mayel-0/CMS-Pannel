// Essai de bout en bout de la connexion : compte jetable, vraie paire de clés,
// vrai email SMTP (config lue dans .env), puis session, CSRF et déconnexion.
//
// Usage : go run ./scripts/e2e-login -to vous@example.com
// Le code reçu par email se saisit dans le terminal. Tout est créé dans un
// dossier temporaire supprimé à la fin ; aucun vrai site n'est touché.
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Mayel-0/CMS-Pannel/internal/accounts"
)

const addr = "127.0.0.1:18080"

func main() {
	to := flag.String("to", "", "adresse qui reçoit le code")
	envFile := flag.String("env", ".env", "fichier des variables CMS_SMTP_*")
	flag.Parse()
	if err := run(*to, *envFile); err != nil {
		fmt.Fprintln(os.Stderr, "ÉCHEC :", err)
		os.Exit(1)
	}
	fmt.Println("OK : connexion, session, CSRF et déconnexion fonctionnent.")
}

func run(to, envFile string) error {
	if to == "" {
		return fmt.Errorf("indiquez -to <email>")
	}
	env, err := loadEnv(envFile)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "cms-e2e-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	siteDir := filepath.Join(dir, "site")
	if err := os.MkdirAll(filepath.Join(siteDir, "content"), 0o755); err != nil {
		return err
	}
	manifest := `{"schemaVersion":1,"pages":[]}`
	if err := os.WriteFile(filepath.Join(siteDir, "content", "manifest.json"), []byte(manifest), 0o644); err != nil {
		return err
	}
	cfg := fmt.Sprintf("sites:\n  - id: e2e\n    dir: %s\n    domain: e2e.invalid\n", siteDir)
	cfgPath := filepath.Join(dir, "sites.yaml")
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o644); err != nil {
		return err
	}

	dbPath := filepath.Join(dir, "accounts.db")
	priv, err := createAccount(dbPath, to)
	if err != nil {
		return err
	}

	bin := filepath.Join(dir, "panel")
	if out, err := exec.Command("go", "build", "-o", bin, "./cmd/panel").CombinedOutput(); err != nil {
		return fmt.Errorf("compilation : %v\n%s", err, out)
	}
	srv := exec.Command(bin, "-config", cfgPath, "-db", dbPath, "-addr", addr)
	srv.Env = append(os.Environ(), env...)
	srv.Stderr = os.Stderr
	if err := srv.Start(); err != nil {
		return err
	}
	defer func() { _ = srv.Process.Kill(); _ = srv.Wait() }()
	if err := waitReady(); err != nil {
		return err
	}
	return flow(to, priv)
}

func createAccount(dbPath, email string) (ed25519.PrivateKey, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	pubDER, _ := x509.MarshalPKIXPublicKey(pub)
	privDER, _ := x509.MarshalPKCS8PrivateKey(priv)
	pubPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})
	privPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER})

	st, err := accounts.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	token, err := st.CreateAccount(ctx, email, "e2e")
	if err != nil {
		return nil, err
	}
	return priv, st.ImportKeys(ctx, email, token, pubPEM, privPEM)
}

func flow(email string, priv ed25519.PrivateKey) error {
	var ch struct{ Nonce string }
	if err := call("POST", "/api/login/challenge", "", "", map[string]string{"email": email}, &ch); err != nil {
		return fmt.Errorf("défi : %w", err)
	}
	sig := ed25519.Sign(priv, accounts.SignedMessage(ch.Nonce))
	var lg struct{ Pending string }
	err := call("POST", "/api/login", "", "", map[string]string{
		"email": email, "nonce": ch.Nonce, "signature": base64.StdEncoding.EncodeToString(sig)}, &lg)
	if err != nil {
		return fmt.Errorf("connexion par clé : %w", err)
	}
	fmt.Printf("Clé acceptée, un code a été envoyé à %s.\nCode reçu : ", email)
	code, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	code = strings.TrimSpace(code)
	if code == "" {
		return fmt.Errorf("aucun code saisi (l'envoi de l'email, lui, est fait)")
	}

	var v struct{ CSRF string }
	cookie, err := callCookie("/api/login/verify", map[string]string{"pending": lg.Pending, "code": code}, &v)
	if err != nil {
		return fmt.Errorf("vérification du code : %w", err)
	}
	if err := call("GET", "/api/site", cookie, "", nil, nil); err != nil {
		return fmt.Errorf("lecture du site avec session : %w", err)
	}
	if err := call("POST", "/api/logout", cookie, "", nil, nil); err == nil {
		return fmt.Errorf("déconnexion sans CSRF acceptée")
	}
	if err := call("POST", "/api/logout", cookie, v.CSRF, nil, nil); err != nil {
		return fmt.Errorf("déconnexion : %w", err)
	}
	if err := call("GET", "/api/site", cookie, "", nil, nil); err == nil {
		return fmt.Errorf("session encore valide après déconnexion")
	}
	return nil
}

func callCookie(path string, body, out any) (string, error) {
	resp, err := do("POST", path, "", "", body)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if err := decode(resp, out); err != nil {
		return "", err
	}
	for _, c := range resp.Cookies() {
		if c.Name == "cms_session" {
			return c.Name + "=" + c.Value, nil
		}
	}
	return "", fmt.Errorf("pas de cookie de session")
}

func call(method, path, cookie, csrf string, body, out any) error {
	resp, err := do(method, path, cookie, csrf, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return decode(resp, out)
}

func do(method, path, cookie, csrf string, body any) (*http.Response, error) {
	var buf io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		buf = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, "http://"+addr+path, buf)
	if err != nil {
		return nil, err
	}
	if cookie != "" { // le cookie est Secure : le client Go ne le renverrait pas en http, on le pose à la main
		req.Header.Set("Cookie", cookie)
	}
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	return (&http.Client{Timeout: 30 * time.Second}).Do(req)
}

func decode(resp *http.Response, out any) error {
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d : %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func waitReady() error {
	for i := 0; i < 50; i++ {
		if resp, err := http.Get("http://" + addr + "/healthz"); err == nil {
			resp.Body.Close()
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("le panel ne démarre pas sur %s", addr)
}

// loadEnv lit KEY=VALUE (guillemets facultatifs) sans jamais afficher les valeurs.
func loadEnv(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("fichier d'environnement : %w", err)
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		k, v, ok := strings.Cut(line, "=")
		if !ok || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, strings.TrimSpace(k)+"="+strings.Trim(strings.TrimSpace(v), `"'`))
	}
	return out, sc.Err()
}

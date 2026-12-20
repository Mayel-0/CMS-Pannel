package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Mayel-0/CMS-Pannel/internal/config"
	"github.com/Mayel-0/CMS-Pannel/internal/publish"
)

type fakeMailer struct {
	to, subject, body string
	err               error
	calls             int
}

func (f *fakeMailer) Send(to, subject, body string) error {
	f.calls++
	f.to, f.subject, f.body = to, subject, body
	return f.err
}

func newClone(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "content"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "content/a.json"), []byte(`{"t":"a"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for p, c := range map[string]string{
		"content/manifest.json": `{"pages":[{"id":"a","file":"a.json","schema":"s.json"}]}`,
		"content/s.json":        `{"type":"object"}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, p), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@e.fr", "commit", "-q", "-m", "init"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v : %v\n%s", args, err, out)
		}
	}
	return dir
}

func newPublishing(t testing.TB, repo string, m *fakeMailer) *publishing {
	t.Helper()
	p := &publishing{mailer: m, alertTo: "mael@example.com", token: "ghp_SECRET"}
	p.site = func(*http.Request) (config.Site, error) { return config.Site{ID: "krusty", Repo: repo}, nil }
	return p
}

func TestPublishMergesPageOnMain(t *testing.T) {
	repo := newClone(t)
	p := newPublishing(t, repo, &fakeMailer{})
	res, err := p.publish(httptest.NewRequest("PUT", "/", nil), []publish.Page{
		{ID: "a", Files: []publish.File{{Path: "content/a.json", Data: []byte(`{"t":"b"}`)}}}})
	if err != nil || !res.Merged || !strings.HasPrefix(res.Branch, "client/") {
		t.Fatalf("res %+v err %v", res, err)
	}
	got, _ := os.ReadFile(filepath.Join(repo, "content/a.json"))
	if string(got) != `{"t":"b"}` {
		t.Fatalf("main non mis à jour : %s", got)
	}
}

func TestPublishGuardrailKeepsBranch(t *testing.T) {
	repo := newClone(t)
	p := newPublishing(t, repo, &fakeMailer{})
	_, err := p.publish(httptest.NewRequest("PUT", "/", nil), []publish.Page{
		{ID: "a", Files: []publish.File{{Path: "secret/x.json", Data: []byte(`{}`)}}}})
	var ge *publish.GuardrailError
	if !errors.As(err, &ge) {
		t.Fatalf("erreur attendue GuardrailError, reçu %v", err)
	}
	cmd := exec.Command("git", "branch", "--list", ge.Branch)
	cmd.Dir = repo
	if out, _ := cmd.Output(); !strings.Contains(string(out), ge.Branch) {
		t.Fatal("branche non conservée")
	}
}

func TestAlertSendsEmailWithoutSecret(t *testing.T) {
	m := &fakeMailer{}
	p := newPublishing(t, newClone(t), m)
	p.alert(httptest.NewRequest("PUT", "/", nil), "accueil", "push refusé avec ghp_SECRET")
	if m.calls != 1 || m.to != "mael@example.com" {
		t.Fatalf("email : %+v", m)
	}
	if strings.Contains(m.body, "ghp_SECRET") || !strings.Contains(m.body, "krusty") || !strings.Contains(m.body, "accueil") {
		t.Fatalf("corps : %s", m.body)
	}
}

func TestAlertSendFailureDoesNotPanicNorLoseBranch(t *testing.T) {
	repo := newClone(t)
	m := &fakeMailer{err: errors.New("smtp down")}
	p := newPublishing(t, repo, m)
	_, err := p.publish(httptest.NewRequest("PUT", "/", nil), []publish.Page{
		{ID: "a", Files: []publish.File{{Path: "secret/x.json", Data: []byte(`{}`)}}}})
	p.alert(httptest.NewRequest("PUT", "/", nil), "a", err.Error())
	cmd := exec.Command("git", "branch", "--list", "client/*")
	cmd.Dir = repo
	if out, _ := cmd.Output(); strings.TrimSpace(string(out)) == "" {
		t.Fatal("branche perdue")
	}
}

func TestSchemaGuardrailRefusesNonConformingPageAndKeepsBranch(t *testing.T) {
	repo := newClone(t)
	write := func(p, c string) {
		full := filepath.Join(repo, p)
		_ = os.MkdirAll(filepath.Dir(full), 0o755)
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("content/manifest.json", `{"pages":[{"id":"a","file":"a.json","schema":"s.json"}]}`)
	write("content/s.json", `{"type":"object","required":["t"],"properties":{"t":{"type":"string"}},"additionalProperties":false}`)
	for _, args := range [][]string{{"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@e.fr", "commit", "-q", "-m", "m"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	}
	p := newPublishing(t, repo, &fakeMailer{})
	pub := func(data string) error {
		pb := &publish.Publisher{Dir: repo, Name: "t", Email: "t@e.fr", Now: time.Now, Validate: schemaValidator(repo)}
		_, err := pb.Publish(context.Background(), []publish.Page{{ID: "a", Files: []publish.File{{Path: "content/a.json", Data: []byte(data)}}}})
		return err
	}
	_ = p
	var ge *publish.GuardrailError
	if err := pub(`{"t":42}`); !errors.As(err, &ge) || !strings.Contains(err.Error(), "schéma") {
		t.Fatalf("refus attendu, reçu %v", err)
	}
	if err := pub(`{"t":"ok"}`); err != nil {
		t.Fatalf("page conforme refusée : %v", err)
	}
}

// MAEL-450 : deux enregistrements lancés en même temps sur le même site passent l'un après l'autre,
// sans « index.lock » ni branche mélangée.
func TestConcurrentPublishesAreSerialized(t *testing.T) {
	repo := newClone(t)
	p := newPublishing(t, repo, &fakeMailer{})
	pages := func(v string) []publish.Page {
		return []publish.Page{{ID: "a", Files: []publish.File{{Path: "content/a.json", Data: []byte(`{"t":"` + v + `"}`)}}}}
	}
	errs := make(chan error, 2)
	for _, v := range []string{"x", "y"} {
		go func() {
			_, err := p.publish(httptest.NewRequest("PUT", "/", nil), pages(v))
			errs <- err
		}()
	}
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatalf("enregistrement simultané : %v", err)
		}
	}
	cmd := exec.Command("git", "branch", "--list", "client/*")
	cmd.Dir = repo
	out, _ := cmd.Output()
	if n := len(strings.Fields(string(out))); n != 2 {
		t.Fatalf("2 branches client/ attendues, obtenu %d : %s", n, out)
	}
}

// Durée d'un enregistrement sans dépôt distant : go test ./cmd/panel -run ^$ -bench Publish -benchtime 20x
// (au plus 100 branches par minute : garder -benchtime sous 100x).
func BenchmarkPublish(b *testing.B) {
	repo := newClone(b)
	p := newPublishing(b, repo, &fakeMailer{})
	for b.Loop() {
		data := []byte(`{"t":"` + time.Now().Format(time.RFC3339Nano) + `"}`)
		if _, err := p.publish(httptest.NewRequest("PUT", "/", nil), []publish.Page{
			{ID: "a", Files: []publish.File{{Path: "content/a.json", Data: data}}}}); err != nil {
			b.Fatal(err)
		}
	}
}

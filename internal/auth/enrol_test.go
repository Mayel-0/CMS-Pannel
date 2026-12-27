package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

type fakeEnroller struct {
	err    error
	called bool
}

func (f *fakeEnroller) ImportPublicKey(_ context.Context, _, _ string, _ []byte) error {
	f.called = true
	return f.err
}

func enrolServer(f *fakeEnroller) http.Handler {
	mux := http.NewServeMux()
	NewEnrolHandler(f).Routes(mux)
	return mux
}

const enrolBody = `{"email":"a@b.fr","token":"t","publicKey":"pub"}`

func TestEnrolSucceeds(t *testing.T) {
	f := &fakeEnroller{}
	rec := do(enrolServer(f), "POST", "/api/enrol", enrolBody, nil)
	if rec.Code != http.StatusOK || !f.called {
		t.Fatalf("code %d, appelé %v", rec.Code, f.called)
	}
}

func TestEnrolRefusalIsGeneric(t *testing.T) {
	f := &fakeEnroller{err: errors.New("jeton faux")}
	rec := do(enrolServer(f), "POST", "/api/enrol", enrolBody, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("code %d", rec.Code)
	}
	if got := rec.Body.String(); got == "" || strings.Contains(got, "jeton faux") {
		t.Fatalf("le message ne doit pas révéler la cause : %s", got)
	}
}

func TestEnrolRejectsIncompleteBody(t *testing.T) {
	f := &fakeEnroller{}
	rec := do(enrolServer(f), "POST", "/api/enrol", `{"email":"a@b.fr"}`, nil)
	if rec.Code != http.StatusBadRequest || f.called {
		t.Fatalf("code %d, appelé %v", rec.Code, f.called)
	}
}

// Un inconnu qui se trompe exprès ne doit pas empêcher la vraie personne d'activer son compte.
func TestEnrolDesInconnusNeBloquentPas(t *testing.T) {
	f := &fakeEnroller{err: errors.New("non")}
	h := enrolServer(f)
	for range 20 {
		do(h, "POST", "/api/enrol", enrolBody, nil)
	}
	f.err = nil
	if rec := do(h, "POST", "/api/enrol", enrolBody, nil); rec.Code != http.StatusOK {
		t.Fatalf("code %d", rec.Code)
	}
}

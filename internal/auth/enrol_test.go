package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeEnroller struct {
	err    error
	called bool
}

func (f *fakeEnroller) ImportKeys(_ context.Context, _, _ string, _, _ []byte) error {
	f.called = true
	return f.err
}

func enrolServer(f *fakeEnroller) http.Handler {
	mux := http.NewServeMux()
	NewEnrolHandler(f).Routes(mux)
	return mux
}

const enrolBody = `{"email":"a@b.fr","token":"t","publicKey":"pub","privateKey":"priv"}`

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

func TestEnrolLimitsAttemptsPerAddress(t *testing.T) {
	f := &fakeEnroller{err: errors.New("non")}
	h := enrolServer(f)
	var last *httptest.ResponseRecorder
	for i := 0; i < maxEnrolFailures+1; i++ {
		last = do(h, "POST", "/api/enrol", enrolBody, nil)
	}
	if last.Code != http.StatusTooManyRequests {
		t.Fatalf("code %d", last.Code)
	}
}

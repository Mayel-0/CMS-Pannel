package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeKeys struct{ ok bool }

func (f fakeKeys) Challenge(string) (string, error) { return "nonce", nil }
func (f fakeKeys) Authenticate(_ context.Context, email, _ string, _ []byte) (Identity, error) {
	if !f.ok {
		return Identity{}, errors.New("non")
	}
	return Identity{Email: email, SiteID: "krusty"}, nil
}

func newTestServer(t *testing.T, keysOK bool) (http.Handler, *fakeMailer) {
	t.Helper()
	svc, m, _ := newTestService(t)
	h := NewHandler(svc, fakeKeys{ok: keysOK})
	mux := http.NewServeMux()
	h.Routes(mux)
	mux.Handle("PUT /api/pages/x", h.Protect(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})))
	return mux, m
}

func do(h http.Handler, method, path, body string, hdr map[string]string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func loginFlow(t *testing.T, h http.Handler, m *fakeMailer) (*http.Cookie, string) {
	t.Helper()
	w := do(h, "POST", "/api/login", `{"email":"a@b.fr","nonce":"nonce","signature":"AAAA"}`, nil)
	if w.Code != 200 {
		t.Fatalf("login : %d %s", w.Code, w.Body)
	}
	pending := between(w.Body.String(), `"pending":"`, `"`)
	w = do(h, "POST", "/api/login/verify", `{"pending":"`+pending+`","code":"`+m.code(t)+`"}`, nil)
	if w.Code != 200 {
		t.Fatalf("verify : %d %s", w.Code, w.Body)
	}
	return w.Result().Cookies()[0], between(w.Body.String(), `"csrf":"`, `"`)
}

func between(s, a, b string) string {
	i := strings.Index(s, a) + len(a)
	return s[i : i+strings.Index(s[i:], b)]
}

func TestCookieFlags(t *testing.T) {
	h, m := newTestServer(t, true)
	c, _ := loginFlow(t, h, m)
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.MaxAge != 8*3600 {
		t.Fatalf("cookie mal réglé : %+v", c)
	}
}

func TestWriteWithoutCSRFIsRefused(t *testing.T) {
	h, m := newTestServer(t, true)
	c, csrf := loginFlow(t, h, m)
	if w := do(h, "PUT", "/api/pages/x", "{}", nil, c); w.Code != 403 {
		t.Fatalf("CSRF absent accepté : %d", w.Code)
	}
	if w := do(h, "PUT", "/api/pages/x", "{}", map[string]string{csrfHeader: "faux"}, c); w.Code != 403 {
		t.Fatalf("mauvais CSRF accepté : %d", w.Code)
	}
	if w := do(h, "PUT", "/api/pages/x", "{}", map[string]string{csrfHeader: csrf}, c); w.Code != 204 {
		t.Fatalf("CSRF valide refusé : %d", w.Code)
	}
}

func TestNoCookieIsUnauthorized(t *testing.T) {
	h, _ := newTestServer(t, true)
	if w := do(h, "GET", "/api/session", "", nil); w.Code != 401 {
		t.Fatalf("code %d", w.Code)
	}
}

func TestLogoutEndsSession(t *testing.T) {
	h, m := newTestServer(t, true)
	c, csrf := loginFlow(t, h, m)
	if w := do(h, "POST", "/api/logout", "", map[string]string{csrfHeader: csrf}, c); w.Code != 200 {
		t.Fatalf("logout : %d", w.Code)
	}
	if w := do(h, "GET", "/api/session", "", nil, c); w.Code != 401 {
		t.Fatalf("session encore valide : %d", w.Code)
	}
}

func TestLogoutWithoutCSRFIsRefused(t *testing.T) {
	h, m := newTestServer(t, true)
	c, _ := loginFlow(t, h, m)
	if w := do(h, "POST", "/api/logout", "", nil, c); w.Code != 403 {
		t.Fatalf("code %d", w.Code)
	}
}

func TestBadKeyGivesGenericRefusalAndNoEmail(t *testing.T) {
	h, m := newTestServer(t, false)
	w := do(h, "POST", "/api/login", `{"email":"a@b.fr","nonce":"n","signature":"AAAA"}`, nil)
	if w.Code != 401 || m.sent != 0 {
		t.Fatalf("code %d, emails %d", w.Code, m.sent)
	}
}

func TestFourthCodeAttemptIs429(t *testing.T) {
	h, m := newTestServer(t, true)
	w := do(h, "POST", "/api/login", `{"email":"a@b.fr","nonce":"n","signature":"AAAA"}`, nil)
	pending := between(w.Body.String(), `"pending":"`, `"`)
	_ = m
	body := `{"pending":"` + pending + `","code":"abcdef"}`
	codes := []int{}
	for i := 0; i < 3; i++ {
		codes = append(codes, do(h, "POST", "/api/login/verify", body, nil).Code)
	}
	if codes[0] != 401 || codes[1] != 401 || codes[2] != 429 {
		t.Fatalf("codes %v", codes)
	}
}

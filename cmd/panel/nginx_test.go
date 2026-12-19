package main

import (
	"os"
	"strings"
	"testing"
)

// L'exemple Nginx est la référence de durcissement : ce test empêche d'en
// retirer par mégarde une protection.
func TestNginxExampleKeepsHardening(t *testing.T) {
	raw, err := os.ReadFile("../../docs/nginx-panel.conf.example")
	if err != nil {
		t.Fatal(err)
	}
	conf := string(raw)
	for _, want := range []string{
		"server_name edit.mael-llado.com",
		"return 301 https://",
		"Strict-Transport-Security",
		"X-Content-Type-Options",
		"X-Frame-Options",
		"Content-Security-Policy",
		"frame-ancestors 'none'",
		"frame-src https://",
		"Referrer-Policy",
		"limit_req zone=cms_login",
		"(login|enrol)",
	} {
		if !strings.Contains(conf, want) {
			t.Errorf("exemple Nginx : %q manquant", want)
		}
	}
}

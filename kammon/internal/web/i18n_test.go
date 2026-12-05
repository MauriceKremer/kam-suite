package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kammon.bytecoder.nl/internal/config"
)

// langServer is a server whose node default language is lang. An empty lang
// means no configured language (D72).
func langServer(t *testing.T, lang string) (*Server, *httptest.Server) {
	t.Helper()
	cfg := config.Demo()
	cfg.Language = lang
	srv, err := New(Deps{Config: cfg, Now: func() time.Time { return t0 }})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return srv, ts
}

// noClient is a plain visitor: no cookies, no redirects followed.
func noClient() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// MON-L10n-2, D72: resolution per request — the cookie wins over the node's
// configured language, the configured language wins over Accept-Language, and
// with neither the browser header decides among shipped languages.
func TestResolveLangPerRequest(t *testing.T) {
	s, ts := langServer(t, "nl")
	req := func(set func(*http.Request)) *http.Request {
		r := httptest.NewRequest(http.MethodGet, ts.URL+"/login", nil)
		if set != nil {
			set(r)
		}
		return r
	}
	if got := s.resolveLang(req(nil)); got != "nl" {
		t.Fatalf("config language: got %q, want nl", got)
	}
	if got := s.resolveLang(req(func(r *http.Request) { r.AddCookie(&http.Cookie{Name: langCookie, Value: "fr"}) })); got != "fr" {
		t.Fatalf("cookie over config: got %q, want fr", got)
	}
	if got := s.resolveLang(req(func(r *http.Request) { r.AddCookie(&http.Cookie{Name: langCookie, Value: "pt"}) })); got != "nl" {
		t.Fatalf("unknown cookie falls to config: got %q, want nl", got)
	}
	if got := s.resolveLang(req(func(r *http.Request) { r.Header.Set("Accept-Language", "de-DE,de;q=0.9,en;q=0.8") })); got != "nl" {
		t.Fatalf("config over header: got %q, want nl", got)
	}
	plain, _ := langServer(t, "")
	header := plain.resolveLang(func() *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/login", nil)
		r.Header.Set("Accept-Language", "fr-FR,fr;q=0.9,en;q=0.5")
		return r
	}())
	if header != "fr" {
		t.Fatalf("header decides without config: got %q, want fr", header)
	}
	if got := plain.resolveLang(httptest.NewRequest(http.MethodGet, "/login", nil)); got != "en" {
		t.Fatalf("all empty: got %q, want en", got)
	}
}

// D76 smoke: with language set, the login page renders through the nl
// template set. The shipped templates carry no tr calls yet — that is the
// later shell sweep — so the rendered bytes must stay identical to English.
// A probe template proves each set's tr func speaks its bound language.
func TestLoginRendersViaLanguageTemplateSet(t *testing.T) {
	_, nlTS := langServer(t, "nl")
	_, enTS := langServer(t, "en")
	_, nlBody, _ := get(t, noClient(), nlTS.URL+"/login")
	_, enBody, _ := get(t, noClient(), enTS.URL+"/login")
	if nlBody != enBody {
		t.Fatal("the nl render must stay byte-identical to English until the sweep translates")
	}
	nl, _ := langServer(t, "nl")
	for _, c := range []struct{ lang, want string }{
		{"nl", "Overzicht"},
		{"de", "Übersicht"},
		{"fr", "Aperçu"},
		{"es", "Resumen"},
		{"en", "Overview"},
	} {
		probe, err := nl.tmpl[c.lang]["login"].Clone()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := probe.New("probe").Parse(`{{tr "Overview"}}`); err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		if err := probe.ExecuteTemplate(&out, "probe", nil); err != nil {
			t.Fatal(err)
		}
		if out.String() != c.want {
			t.Errorf("%s set: tr(Overview) = %q, want %q", c.lang, out.String(), c.want)
		}
	}
}

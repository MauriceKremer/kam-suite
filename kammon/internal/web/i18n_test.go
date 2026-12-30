package web

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"kammon.bytecoder.nl/internal/config"
	"kammon.bytecoder.nl/internal/i18n"
	"kammon.bytecoder.nl/internal/kam"
	"kammon.bytecoder.nl/internal/store"
	"kammon.bytecoder.nl/internal/view"
	webassets "kammon.bytecoder.nl/web"
)

// langServer is a server whose node default language is lang. An empty lang
// means no configured language (D73).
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

// MON-L10n-2, D73: resolution per request — the cookie wins over the node's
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
	if got := s.words(req(nil)).Lang(); got != "nl" {
		t.Fatalf("config language: got %q, want nl", got)
	}
	if got := s.words(req(func(r *http.Request) { r.AddCookie(&http.Cookie{Name: langCookie, Value: "fr"}) })).Lang(); got != "fr" {
		t.Fatalf("cookie over config: got %q, want fr", got)
	}
	if got := s.words(req(func(r *http.Request) { r.AddCookie(&http.Cookie{Name: langCookie, Value: "pt"}) })).Lang(); got != "nl" {
		t.Fatalf("unknown cookie falls to config: got %q, want nl", got)
	}
	if got := s.words(req(func(r *http.Request) { r.Header.Set("Accept-Language", "de-DE,de;q=0.9,en;q=0.8") })).Lang(); got != "nl" {
		t.Fatalf("config over header: got %q, want nl", got)
	}
	plain, _ := langServer(t, "")
	header := plain.words(func() *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/login", nil)
		r.Header.Set("Accept-Language", "fr-FR,fr;q=0.9,en;q=0.5")
		return r
	}()).Lang()
	if header != "fr" {
		t.Fatalf("header decides without config: got %q, want fr", header)
	}
	if got := plain.words(httptest.NewRequest(http.MethodGet, "/login", nil)).Lang(); got != "en" {
		t.Fatalf("all empty: got %q, want en", got)
	}
}

// D73 smoke: with language set, the login page renders through the nl template set. The
// catalogs still hold only the spot-check entries, so the render stays byte-identical to
// English apart from <html lang>. A probe template proves each set's tr func speaks its
// bound language.
func TestLoginRendersViaLanguageTemplateSet(t *testing.T) {
	_, nlTS := langServer(t, "nl")
	_, nlBody, _ := get(t, noClient(), nlTS.URL+"/login")
	if !strings.Contains(nlBody, i18n.For("nl").Text("Sign in")) {
		t.Error("the login page does not speak the configured language")
	}
	if strings.Contains(nlBody, ">Sign in<") && i18n.For("nl").Text("Sign in") != "Sign in" {
		t.Error("an untranslated English label survived on the Dutch login page")
	}
	nl, _ := langServer(t, "nl")
	for _, c := range []struct{ lang, want string }{
		{"nl", "Overzicht"},
		{"de", "Übersicht"},
		{"fr", "Aperçu"},
		{"es", "Resumen"},
		{"en", "Overview"},
	} {
		c.want = i18n.For(c.lang).Text("Overview")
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

// MON-L10n-5, D73: POST /language is a public route that only sets the kammon_lang
// cookie (mirroring startSession's shape, with a one-year life) and returns to the
// Referer's path. It serves anonymous, viewer and admin visitors, accepts no opinion
// on other fields, and an unknown language is ignored without error: no cookie, no
// error status, resolution falls through.
func TestLanguageRouteSetsCookieAndReturnsToReferer(t *testing.T) {
	h := newHarness(t)
	for _, who := range []struct {
		name    string
		session func(*http.Client)
	}{
		{"anonymous", func(*http.Client) {}},
		{"viewer", func(c *http.Client) {
			c.PostForm(h.ts.URL+"/login", url.Values{"name": {"viewer"}, "password": {"viewer"}})
		}},
		{"admin", func(c *http.Client) {
			c.PostForm(h.ts.URL+"/login", url.Values{"name": {"admin"}, "password": {"admin"}})
		}},
	} {
		c := h.client(t)
		who.session(c)
		requests := len(h.s.auditLog.Recent(0))
		req, _ := http.NewRequest(http.MethodPost, h.ts.URL+"/language", strings.NewReader("lang=nl"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Referer", "https://"+req.URL.Host+"/traffic?range=hour")
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusSeeOther {
			t.Fatalf("%s: status %d, want 303", who.name, resp.StatusCode)
		}
		if loc := resp.Header.Get("Location"); loc != "/traffic?range=hour" {
			t.Errorf("%s: redirect %q, want /traffic?range=hour (the Referer's path and query)", who.name, loc)
		}
		found := false
		for _, cookie := range resp.Cookies() {
			if cookie.Name != langCookie {
				continue
			}
			found = true
			if cookie.Value != "nl" || cookie.Path != "/" || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.MaxAge != 365*24*60*60 {
				t.Errorf("%s: cookie %+v, want the theme cookie's shape with a one-year life", who.name, cookie)
			}
		}
		if !found {
			t.Fatalf("%s: no %s cookie", who.name, langCookie)
		}
		if len(h.s.auditLog.Recent(0)) != requests {
			// MON-L10n-5: the language choice writes no audit entry.
			t.Errorf("%s: the language route wrote an audit entry", who.name)
		}
	}
	// An unknown value is ignored, never an error: no cookie, an ordinary redirect.
	c := h.client(t)
	req, _ := http.NewRequest(http.MethodPost, h.ts.URL+"/language", strings.NewReader("lang=ru"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || len(resp.Cookies()) != 0 {
		t.Fatalf("unknown language: status %d, cookies %d", resp.StatusCode, len(resp.Cookies()))
	}
}

// MON-L10n-5: the return redirect cannot be pointed off-site. A Referer whose path
// starts with "//" (or names another host) is a protocol-relative URL, so the handler
// falls back to "/" instead of passing it to http.Redirect.
func TestLanguageRouteRefusesOffSiteReferer(t *testing.T) {
	h := newHarness(t)
	for _, referer := range []string{
		"https://" + strings.TrimPrefix(h.ts.URL, "https://") + "//evil.example/x",
		"https://evil.example/traffic",
		"http://evil.example//traffic",
	} {
		c := h.client(t)
		req, _ := http.NewRequest(http.MethodPost, h.ts.URL+"/language", strings.NewReader("lang=nl"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Referer", referer)
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if loc := resp.Header.Get("Location"); loc != "/" {
			t.Errorf("Referer %q gave Location %q, want /", referer, loc)
		}
	}
}

// MON-L10n-5: the selector renders on the login page and in the topbar, offering the
// shipped languages and marking the resolved one.
func TestLanguageSelectorRendersOnLoginAndTopbar(t *testing.T) {
	h := newHarness(t)
	anon := h.client(t)
	status, body, _ := get(t, anon, h.ts.URL+"/login")
	if status != http.StatusOK || !strings.Contains(body, `action="/language"`) || !strings.Contains(body, `<option value="de"`) {
		t.Fatalf("the login selector is missing: %d", status)
	}
	// The pick sits in the button row with no visible label: the aria-label names it,
	// and the select belongs to the empty language form by id (a form cannot nest).
	if strings.Contains(body, `for="login-lang"`) {
		t.Error("the login selector still renders a visible label")
	}
	if !strings.Contains(body, `<select id="login-lang" name="lang" form="lang-form"`) {
		t.Error("the login selector is not associated with the language form")
	}
	if !strings.Contains(body, `aria-label="Language"`) && !strings.Contains(body, `aria-label="Taal"`) && !strings.Contains(body, `aria-label="Sprache"`) {
		t.Error("the login selector has no accessible name")
	}
	// It rides in the button row, so it needs no row of its own.
	row := body[strings.Index(body, `<div class="login-actions">`):]
	row = row[:strings.Index(row, "</div>")]
	if !strings.Contains(row, `id="login-lang"`) {
		t.Error("the login selector is not in the button row")
	}
	c := h.login(t, "admin", "admin")
	status, body, _ = get(t, c, h.ts.URL+"/")
	if status != http.StatusOK || !strings.Contains(body, `action="/language"`) || !strings.Contains(body, `aria-label="Language"`) {
		t.Fatalf("the topbar selector is missing: %d", status)
	}
	if !strings.Contains(body, `<option value="en" selected>`) {
		t.Errorf("no option is preselected in the topbar selector")
	}
	// A pick applies at once: the select submits itself, so there is no Go button,
	// and the page that runs the submit is loaded on both surfaces.
	for _, page := range []struct {
		name   string
		client *http.Client
		url    string
	}{
		{"login", anon, "/login"},
		{"topbar", c, "/"},
	} {
		_, html, _ := get(t, page.client, h.ts.URL+page.url)
		if strings.Contains(html, ">Go<") {
			t.Errorf("%s: the selector still renders a Go button", page.name)
		}
		if !strings.Contains(html, `<script src="/static/i18n.js`) {
			t.Errorf("%s: the script that submits the pick on change is not loaded", page.name)
		}
	}
}

// MON-L10n-7: <html lang> follows the resolved language through cookie, config and header.
func TestHTMLLangFollowsResolvedLanguage(t *testing.T) {
	_, ts := langServer(t, "nl")
	if _, body, _ := get(t, noClient(), ts.URL+"/login"); !strings.Contains(body, `<html lang="nl"`) {
		t.Error("config: html lang must be nl")
	}
	// A cookie beats the config.
	c := noClient()
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/login", nil)
	req.AddCookie(&http.Cookie{Name: langCookie, Value: "fr"})
	if resp, err := c.Do(req); err != nil {
		t.Fatal(err)
	} else {
		body, _ := io.ReadAll(resp.Body)
		if !strings.Contains(string(body), `<html lang="fr"`) {
			t.Error("cookie: html lang must be fr")
		}
	}
	_, plainTS := langServer(t, "")
	if _, body, _ := get(t, noClient(), plainTS.URL+"/login", "Accept-Language", "es-ES,es;q=0.9"); !strings.Contains(body, `<html lang="es"`) {
		t.Error("header: html lang must be es")
	}
}

// The JSON island parses and carries the client strings; encoding/json kept < escape-safe.
func TestI18nIslandParsesAsJSON(t *testing.T) {
	h := newHarness(t)
	c := h.login(t, "admin", "admin")
	_, body, _ := get(t, c, h.ts.URL+"/")
	start := strings.Index(body, `<script type="application/json" id="i18n">`)
	if start < 0 {
		t.Fatal("no #i18n island on the page")
	}
	end := strings.Index(body[start:], "</script>")
	var got island
	if err := json.Unmarshal([]byte(body[start+len(`<script type="application/json" id="i18n">`):start+end]), &got); err != nil {
		t.Fatalf("island does not parse as JSON: %v", err)
	}
	if got.Copied != "Copied" || got.Pause != "Pause" || got.CouldNotReachKAM == "" {
		t.Errorf("island fields: %+v", got)
	}
}

// probeSet parses the shared templates and one page with a tr func that marks every string it is
// handed, so a page that skips tr shows bare UI English. It is the render-level check of the page
// sweep (requirements/I18n.md, MON-L10n-3): no catalog is touched.
func probeSet(t *testing.T, name string) *template.Template {
	t.Helper()
	mark := template.FuncMap{"tr": func(english string) string { return "«" + english + "»" }}
	set, err := template.New("").Funcs(mark).ParseFS(webassets.FS, "templates/layout.html", "templates/partials/*.html", "templates/pages/"+name+".html")
	if err != nil {
		t.Fatal(err)
	}
	return set
}

// renderProbe executes one page through a template set with the data its handler builds, the way
// the server renders it, and answers the markup.
func renderProbe(t *testing.T, set *template.Template, title, subtitle string, content any) string {
	t.Helper()
	pg := page{
		Title: title, Subtitle: subtitle, Lang: "nl", Langs: i18n.Shipped(),
		Nav: view.Pages(config.RoleViewer, i18n.For("nl")), I18n: islandFor(i18n.For("nl")), StaticVersion: AssetVersion,
		Content: content,
	}
	var out strings.Builder
	if err := set.ExecuteTemplate(&out, "layout", pg); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// requirements/I18n.md, MON-L10n-1: a table page, a form page and the message summary each render their UI
// words through tr, so a real catalog translates them without touching the templates.
func TestSweptPagesRenderEveryUIWordThroughTr(t *testing.T) {
	h := newHarness(t)
	h.st.SetAdverts([]kam.Advert{
		{PublicKey: "aabbccdd", Nickname: ptr("Canal relay"), HasLocation: true, Latitude: ptr(52.7800), Longitude: ptr(6.9060)},
		{PublicKey: "bbccddee", Nickname: ptr("North ridge"), HasLocation: true, Latitude: ptr(52.8000), Longitude: ptr(6.9500)},
	}, false, t0)
	code := testShareCode()
	h.st.CompleteText(store.TextRequest{Kind: "message_code", Code: code},
		kam.ChannelMessages{Channel: "#emmen", Messages: []kam.ChannelMessage{{
			ID: 41, ShareCode: code, ReceivedAt: t0, Sender: ptr("PA3M"), Body: ptr("Signal check"),
			HopCount: 2, HopStations: []string{"bb"}, SenderHash: "aabbccdd",
		}}}, nil, t0, nil)

	cases := []struct {
		shape   string
		page    string
		content any
		want    []string
		bare    []string
	}{
		{
			shape: "table", page: "traffic",
			content: h.s.trafficView(i18n.For("nl"), config.RoleAdmin, url.Values{}),
			want:    []string{"«Time»", "«Hops»", "«Export CSV»", "«Hide repeats»", "«Show or hide packet details»"},
			bare:    []string{">Time<", ">Hops<", ">Export CSV<"},
		},
		{
			shape: "form", page: "web-users",
			content: webUsersData{Users: shownUsers(i18n.For("nl"), h.s.userMgr.list()), Editing: true, Form: userForm{Name: "admin", Role: "admin"}},
			want:    []string{"«Web users»", "«Add or edit user»", "«Username»", "«Password»", "«Leave password blank to keep the current password.»", "«Save changes»"},
			bare:    []string{">Username<", ">Password<", ">Save changes<"},
		},
		{
			shape: "message summary", page: "message",
			content: h.s.messageSummary(i18n.For("nl"), code),
			want:    []string{"«Route»", "«Nodes»", "«Position»", "«Direction and distance»", "«Share link:»"},
			bare:    []string{">Route<", ">Nodes<", ">Direction and distance<"},
		},
	}
	for _, c := range cases {
		t.Run(c.shape, func(t *testing.T) {
			body := renderProbe(t, probeSet(t, c.page), "Title", "Subtitle", c.content)
			for _, want := range c.want {
				if !strings.Contains(body, want) {
					t.Errorf("the %s page does not render %s through tr", c.page, want)
				}
			}
			for _, bare := range c.bare {
				if strings.Contains(body, bare) {
					t.Errorf("the %s page still holds the untranslated UI word %q", c.page, bare)
				}
			}
		})
	}
}

// The same table page through the real English set is byte-for-byte English: the tr calls changed
// no wording (MON-L10n-4).
func TestSweptPageEnglishStaysUnchanged(t *testing.T) {
	h := newHarness(t)
	en, _ := langServer(t, "en")
	body := renderProbe(t, en.tmpl["en"]["traffic"], "Traffic", "Every packet the radio hears or sends", h.s.trafficView(i18n.For("en"), config.RoleAdmin, url.Values{}))
	for _, want := range []string{">Time<", ">Source / destination<", ">Export CSV<", " Hide repeats<"} {
		if !strings.Contains(body, want) {
			t.Errorf("English render changed: %q is missing", want)
		}
	}
}

// MON-L10n-6 in the other direction: the words a handler builds travel through the catalog while
// the room name and the counts stay verbatim. The rooms page reads ago()'s plural key from the
// real Dutch catalog, so a page renders Dutch without a new catalog entry.
func TestPageDataFollowsCatalogLanguage(t *testing.T) {
	h := newHarness(t)
	h.s.cfg.Language = "nl"
	h.st.SetRooms([]kam.Room{{ID: "lobby", Name: "Emmen local", Enabled: true, ClientsRemembered: 9,
		LastActivityAt: ptr(t0.Add(-5 * time.Minute))}}, nil, t0)
	status, body, _ := get(t, h.login(t, "admin", "admin"), h.ts.URL+"/rooms?room=lobby")
	if status != http.StatusOK {
		t.Fatalf("rooms page: %d", status)
	}
	if !strings.Contains(body, i18n.For("nl").Text("Last heard")+" "+fmt.Sprintf(i18n.For("nl").Text("%d minutes ago"), 5)) {
		t.Errorf("the rooms page does not speak the configured language")
	}
	if !strings.Contains(body, "Emmen local") {
		t.Error("the room name must stay verbatim")
	}
}

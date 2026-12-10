// Package web holds KAMmon's routes, handlers and templates. Pages read the store, never KAM.
package web

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"kammon.bytecoder.nl/internal/audit"
	"kammon.bytecoder.nl/internal/auth"
	"kammon.bytecoder.nl/internal/config"
	"kammon.bytecoder.nl/internal/i18n"
	"kammon.bytecoder.nl/internal/kam"
	"kammon.bytecoder.nl/internal/store"
	"kammon.bytecoder.nl/internal/view"
	webassets "kammon.bytecoder.nl/web"
)

const (
	sessionCookie = "kammon_session"
	themeCookie   = "kammon_theme"
	langCookie    = "kammon_lang" // D73: the language choice, mirroring the theme cookie
)

// AssetVersion is the cache-buster of the shared static assets (kammon.css, the static scripts
// and the vendored MapLibre files the adverts map uses). Bump it when one of those files changes,
// so browsers drop their cached copy instead of running or styling the pages with the old rules.
const AssetVersion = "kammon-38"

type Deps struct {
	Config     config.Config
	ConfigPath string
	Store      *store.Store
	Now        func() time.Time
	Demo       bool
	// KAM is the client for the admin's script calls; nil keeps the pages reading the store
	// and the editor saying it is not connected (AGENTS rule 3).
	KAM kam.Admin
	// Audit is the trail of admin changes and sign-ins; a nil keeps a memory-only trail
	// (tests that do not care) instead of a panic (MON-AT-1..25).
	Audit *audit.Log
	// Sleep is the pause login slowdowns impose (MON-AX-6); tests substitute it.
	Sleep func(time.Duration)
}

type Server struct {
	cfg      config.Config
	store    *store.Store
	now      func() time.Time
	demo     bool
	userMgr  *userManager
	sessions *auth.Sessions
	slowdown *auth.Slowdown
	sleep    func(time.Duration)
	// tmpl is the parsed page template per language then per name (D74);
	// the language slice of the map is i18n.Shipped(), the parsed set is a
	// clone whose tr func speaks that language.
	tmpl   map[string]map[string]*template.Template
	static http.Handler
	// kam is the client of the script calls; pages never use it, only the automations admin
	// actions do (AGENTS rule 3).
	kam kam.Admin
	// auditLog is the append-only trail the admin actions and sign-ins write to.
	auditLog *audit.Log
}

// access is the role a route needs. There is no zero value, so a route cannot forget to say (MON-AX-11).
type access int

const (
	public access = iota + 1
	viewer
	// guest answers to an anonymous visitor while guest_access is on, and
	// otherwise behaves like viewer (redirect to login). Only read-only routes
	// use it (MON-MS-12).
	guest
	admin
)

type route struct {
	pattern string
	access  access
	handler http.HandlerFunc
}

func New(d Deps) (*Server, error) {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Sleep == nil {
		d.Sleep = time.Sleep
	}
	if d.Audit == nil {
		d.Audit = audit.NewMemory("")
	}
	s := &Server{
		cfg: d.Config, store: d.Store, now: d.Now, demo: d.Demo, kam: d.KAM, auditLog: d.Audit,
		userMgr:  newUserManager(d.ConfigPath, d.Demo, d.Config.Users),
		sessions: auth.NewSessions(d.Config.SessionIdle(), d.Now),
		slowdown: auth.NewSlowdown(),
		sleep:    d.Sleep,
	}
	// Each shipped language gets its own template set: a clone of the base
	// with page templates parsed into it, and a tr func bound to the language
	// (D74). English's tr is the identity, so English renders byte-identical.
	s.tmpl = map[string]map[string]*template.Template{}
	for _, lang := range i18n.Shipped() {
		tr := template.FuncMap{"tr": func(english string) string { return i18n.Lookup(lang, english) }}
		base, err := template.New("").Funcs(tr).ParseFS(webassets.FS, "templates/layout.html", "templates/partials/*.html")
		if err != nil {
			return nil, err
		}
		set := map[string]*template.Template{}
		for _, name := range []string{"overview", "placeholder", "login", "traffic", "channels", "rooms", "automations", "web-users", "adverts", "audit", "audit-version", "message"} {
			clone, err := base.Clone()
			if err != nil {
				return nil, err
			}
			if set[name], err = clone.ParseFS(webassets.FS, "templates/pages/"+name+".html"); err != nil {
				return nil, err
			}
		}
		s.tmpl[lang] = set
	}
	staticFS, err := fs.Sub(webassets.FS, "static")
	if err != nil {
		return nil, err
	}
	s.static = http.StripPrefix("/static/", http.FileServerFS(staticFS))
	return s, nil
}

// resolveLang follows the D73 precedence: the kammon_lang cookie when it names a
// shipped language, then the node's configured language, then the visitor's
// Accept-Language header among shipped languages, then English (MON-L10n-2).
func (s *Server) resolveLang(r *http.Request) string {
	cookie := ""
	if c, err := r.Cookie(langCookie); err == nil {
		cookie = c.Value
	}
	return i18n.Resolve(cookie, s.cfg.Language, r.Header.Get("Accept-Language"))
}

// templateFor returns the template set of the request's resolved language
// (MON-L10n-2): render selects the set, every set shares one structure.
func (s *Server) templateFor(r *http.Request, name string) *template.Template {
	set := s.tmpl[s.resolveLang(r)]
	if set == nil {
		set = s.tmpl["en"]
	}
	if tmpl := set[name]; tmpl != nil {
		return tmpl
	}
	// A page name with no template must not panic in ExecuteTemplate; the caller
	// renders a 500 through writeError instead.
	return nil
}

func (s *Server) routes() []route {
	routes := []route{
		{"GET /static/", public, cachedFS(s.static)},
		{"GET /login", public, s.loginPage},
		{"POST /login", public, s.loginSubmit},
		{"POST /login/guest", public, s.guestLogin}, // MON-AX-24
		// The language selector (MON-L10n-5, D73): the lowest level any anonymous visitor
		// reaches — the login routes are public, and guest answers anonymous visitors only
		// while guest_access is on. The route only sets a cookie: no store write, no KAM
		// call, no audit entry.
		{"POST /language", public, s.languageChoice},
		{"POST /logout", viewer, s.logout},
		{"GET /{$}", viewer, s.overviewPage},
		{"GET /{code}", guest, s.messageSummaryPage},
		{"GET /ui/message", guest, s.messagePartial},
		{"GET /ui/overview", viewer, s.overviewPartial},
		// Each overview region answers on its own URL (MON-OV-11); the factory names the template.
		{"GET /ui/overview/metrics", viewer, s.overviewPart("metrics")},
		{"GET /ui/overview/charts", viewer, s.overviewPart("charts")},
		{"GET /ui/overview/recent", viewer, s.overviewPart("recent")},
		{"GET /ui/overview/rooms", viewer, s.overviewPart("rooms")},
		{"GET /ui/overview/automation", viewer, s.overviewPart("automation")},
		{"GET /traffic", viewer, s.trafficPage},
		{"GET /ui/traffic", viewer, s.trafficPartial},
		{"GET /traffic.csv", viewer, s.csvPage},
		{"GET /adverts", viewer, s.advertsPage},
		{"GET /ui/adverts", viewer, s.advertsPartial},
		{"GET /channels", viewer, s.channelsPage},
		{"GET /ui/channel-messages", viewer, s.channelMessagesPartial},
		{"GET /ui/channel-metrics", viewer, s.channelMetricsPartial},
		{"GET /rooms", admin, s.roomsPage},
		{"GET /ui/room-posts", admin, s.roomPostsPartial},
		{"GET /ui/room-metrics", admin, s.roomMetricsPartial},
		{"GET /automations", admin, s.automationsPage},
		{"GET /web-users", admin, s.webUsersPage},
		{"POST /ui/web-users/save", admin, s.webUsersSave},
		{"DELETE /ui/web-users", admin, s.webUsersDelete},
		{"GET /audit", admin, s.auditPage},
		{"GET /ui/audit", admin, s.auditPartial},
		{"GET /audit/version", admin, s.auditVersionPage},
		{"GET /ui/script-list", admin, s.scriptListPartial},
		{"POST /ui/script-validate", admin, s.scriptValidateSubmit},
		{"POST /ui/script-dry-run", admin, s.scriptDryRunSubmit},
		{"POST /ui/script-save", admin, s.scriptSaveSubmit},
		{"POST /ui/script-toggle", admin, s.scriptToggleSubmit},
		{"POST /ui/script-recover", admin, s.scriptRecoverSubmit},
		{"DELETE /ui/script", admin, s.scriptDeleteSubmit},
	}
	// Placeholder routes for the pages that are not built yet. Built pages register their own
	// routes above; the overview and traffic pages take themselves out of this loop.
	for _, p := range view.Pages(config.RoleAdmin, "") {
		if p.Key == "overview" || p.Key == "traffic" || p.Key == "adverts" || p.Key == "channels" || p.Key == "rooms" || p.Key == "automations" || p.Key == "web-users" || p.Key == "audit" {
			continue
		}
		if p.External {
			continue // not a route of this server; the browser does the navigation
		}
		level := viewer
		if p.Admin {
			level = admin
		}
		routes = append(routes, route{"GET " + p.Path, level, s.placeholder(p.Key)})
	}
	return routes
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	for _, r := range s.routes() {
		mux.Handle(r.pattern, s.guard(r.access, r.handler))
	}
	return securityHeaders(mux)
}

// cachedFS lets shared caches (Cloudflare, browsers) hold static assets for
// four hours. Requests stay public GETs; the dynamic pages never carry this header.
func cachedFS(h http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// no-cache, not a long max-age: the versioned URL should make long caching safe, but a
		// browser cache did keep serving retired bytes for an unchanged URL (Safari 27, caught by
		// measuring inside the browser), and revalidating 21 kB on loopback costs nothing.
		w.Header().Set("Cache-Control", "no-cache")
		h.ServeHTTP(w, r)
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		policy := "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"
		if mapPage(r.URL.Path) {
			// The adverts map is the one page that reaches a third party (D57): OpenFreeMap's tiles,
			// glyphs and sprites, plus the blob workers MapLibre starts. Everything else stays 'self'.
			policy = "default-src 'self'; style-src 'self' 'unsafe-inline'; " +
				"img-src 'self' data: blob: https://tiles.openfreemap.org; " +
				"connect-src 'self' https://tiles.openfreemap.org; " +
				"worker-src 'self' blob:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"
		}
		h.Set("Content-Security-Policy", policy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

// mapPage reports whether a path is the adverts page or its live partial. Those responses carry the
// relaxed CSP of D57; the partial matters because a swapped-in map runs under the document's policy.
func mapPage(path string) bool {
	if path == "/adverts" || path == "/ui/adverts" {
		return true
	}
	// A message summary link is one path segment that decodes to a message code;
	// only those paths get the map's relaxed CSP, never arbitrary ones.
	if strings.HasPrefix(path, "/") && strings.Count(path, "/") == 1 {
		if isShareCode(strings.TrimPrefix(path, "/")) {
			return true
		}
	}
	return false
}

type principal struct {
	User config.User
	Role config.Role
}

type principalKey struct{}

func principalOf(r *http.Request) principal {
	p, _ := r.Context().Value(principalKey{}).(principal)
	return p
}

// guard enforces the role of a route on every request (MON-AX-2, MON-AX-8, MON-AX-11) and, for changes,
// that a browser-supplied Origin matches this host.
func (s *Server) guard(need access, h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if !sameOrigin(r) {
				http.Error(w, "Cross-site request refused.", http.StatusForbidden)
				return
			}
			// A state-changing route needs the htmx header on top of the Origin check (MON-AX-18);
			// pages that change state in a browser always carry it.
			if need != public && r.Header.Get("HX-Request") == "" {
				http.Error(w, "This route answers only to the in-page controls.", http.StatusBadRequest)
				return
			}
		}
		if need == public {
			h(w, r)
			return
		}
		user, ok := s.currentUser(r)
		if !ok && need == guest && s.cfg.GuestAccess {
			// An anonymous visitor reads a guest route as the built-in viewer,
			// but only while the operator turned guest access on (MON-MS-12).
			user, ok = guestUser, true
		}
		if !ok {
			if r.Header.Get("HX-Request") != "" {
				w.Header().Set("HX-Redirect", "/login")
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		// The session carries the role; KAMmon adds no transport rules, so the address that a
		// request comes from never changes what the role may do (MON-AX-8, D31).
		p := principal{User: user, Role: user.Role}
		r = r.WithContext(context.WithValue(r.Context(), principalKey{}, p))
		if need == admin && p.Role != config.RoleAdmin {
			lang := s.resolveLang(r)
			s.render(w, r, http.StatusForbidden, "placeholder", s.pageFor(r, "", i18n.Lookup(lang, "Not available"), i18n.Lookup(lang, "This page is for the administrator."), placeholderData{Text: i18n.Lookup(lang, "You can look at the other pages, but this one is only available to the administrator.")}))
			return
		}
		h(w, r)
	})
}

func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && u.Host == r.Host
}

func (s *Server) currentUser(r *http.Request) (config.User, bool) {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return config.User{}, false
	}
	return s.sessions.Get(c.Value)
}

func secure(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

func themeOf(r *http.Request) string {
	if c, err := r.Cookie(themeCookie); err == nil && (c.Value == "dark" || c.Value == "light") {
		return c.Value
	}
	return ""
}

type loginData struct {
	Theme, Error, Hint string
	// Lang is the request's resolved language (MON-L10n-2); the template set
	// already speaks it, the layout sweeps read it for <html lang>.
	Lang string
	// Langs are the shipped languages the selector offers (MON-L10n-5).
	Langs []string
	// I18n is the JSON island the static scripts read (D74): a safe JSON value
	// built by islandFor, no radio data.
	I18n islandJSON
	// GuestAccess shows the login page's Guest button (MON-AX-24).
	GuestAccess bool
	// StaticVersion is the static asset cache-buster, shared with the layout (AssetVersion).
	StaticVersion string
}

// guestUser is the anonymous login allowed by guest_access: a viewer with no password
// (MON-AX-24). It never exists in kammon.yml.
var guestUser = config.User{Name: "Guest", Role: config.RoleViewer}

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.currentUser(r); ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.renderLogin(w, r, http.StatusOK, "")
}

func (s *Server) renderLogin(w http.ResponseWriter, r *http.Request, status int, message string) {
	lang := s.resolveLang(r)
	data := loginData{Theme: themeOf(r), Lang: lang, Error: message, GuestAccess: s.cfg.GuestAccess, StaticVersion: AssetVersion, Langs: i18n.Shipped()}
	if s.demo {
		data.Hint = i18n.Lookup(lang, "Demo mode: admin / admin or viewer / viewer.")
		if s.cfg.GuestAccess {
			data.Hint += " " + i18n.Lookup(lang, "Or continue as Guest.")
		}
	}
	s.execute(w, status, s.templateFor(r, "login"), "login", data)
}

// languageChoice answers POST /language (MON-L10n-5, D73): it validates the submitted
// language against the shipped set and only sets the kammon_lang cookie — mirroring
// startSession's cookie shape, with a one-year life — then returns to the page the visitor
// came from. An unknown value is ignored without error: no cookie is set, and resolution
// falls through to its normal chain (MON-L10n-1).
func (s *Server) languageChoice(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Bad request.", http.StatusBadRequest)
		return
	}
	target := "/"
	// Return to the page the visitor came from, on this host only: a path that starts
	// with // or names another host would make the redirect point off-site.
	if u, err := url.Parse(r.Referer()); err == nil && u.Host == r.Host && strings.HasPrefix(u.Path, "/") && !strings.HasPrefix(u.Path, "//") {
		target = u.Path
		if u.RawQuery != "" {
			target += "?" + u.RawQuery // keep ?room=, ?channel= and ?script=
		}
	}
	lang := r.PostForm.Get("lang")
	if slices.Contains(i18n.Shipped(), lang) {
		http.SetCookie(w, &http.Cookie{
			Name: langCookie, Value: lang, Path: "/", MaxAge: 365 * 24 * 60 * 60,
			HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: secure(r),
		})
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (s *Server) loginSubmit(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Bad request.", http.StatusBadRequest)
		return
	}
	// MON-AX-6: after five failed logins in a minute, the answer waits two seconds.
	if d := s.slowdown.Delay(auth.RemoteHost(r), s.now()); d > 0 {
		s.sleep(d)
	}
	user, ok := auth.Check(s.userMgr.list(), r.PostForm.Get("name"), r.PostForm.Get("password"))
	if !ok {
		s.slowdown.Fail(auth.RemoteHost(r), s.now())
		// A failed sign-in is recorded with the name that was typed, never the password (MON-AT-22).
		s.auditSignIn(r, "login.failed", r.PostForm.Get("name"), "", audit.Failed, "Wrong name or password.")
		s.renderLogin(w, r, http.StatusUnauthorized, i18n.Lookup(s.resolveLang(r), "Wrong name or password."))
		return
	}
	s.auditSignIn(r, "login.success", user.Name, string(user.Role), audit.OK, "Signed in.")
	s.startSession(w, r, user)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// guestLogin starts a viewer session without a name or password, but only while kammon.yml
// answers guest_access: true (MON-AX-24).
func (s *Server) guestLogin(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.GuestAccess {
		http.NotFound(w, r)
		return
	}
	s.auditSignIn(r, "login.guest", guestUser.Name, string(guestUser.Role), audit.OK, "Signed in as Guest.")
	s.startSession(w, r, guestUser)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, user config.User) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: s.sessions.Create(user), Path: "/",
		HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: secure(r),
	})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		if u, ok := s.sessions.Get(c.Value); ok {
			s.auditSignIn(r, "logout", u.Name, string(u.Role), audit.OK, "Signed out.")
		}
		s.sessions.Delete(c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: secure(r)})
	if r.Header.Get("HX-Request") != "" {
		w.Header().Set("HX-Redirect", "/login")
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

type staleBar struct {
	Show, Down bool
	Text       string
}

type nodeBlock struct {
	Name, LinkText, LinkClass, Frequency, Radio, Uptime, Mode string
	KamTime, ClockNote                                        string
}

// statRow is one labelled line of the server block: a short label, the value (text, or a numbers
// only gauge from gaugeSVG), and the full detail the row shows on hover.
type statRow struct {
	Label  string
	Value  any
	Detail string
}

// statsBlock is the admin-only summary of the server's host, under the node block (MON-SV-1).
// Rows are already built from the status snapshot's system section (MON-SV-2); a section the OS
// cannot measure is left out, and Notice explains a KAM that offers no system snapshot.
type statsBlock struct {
	Notice string
	Rows   []statRow
}

type placeholderData struct{ Text, Slice, Doc string }

// page is everything the layout needs.
type page struct {
	Title, Subtitle, Active string
	Nav                     []view.Page
	UserName, RoleLabel     string
	Theme                   string
	// Lang is the request's resolved language (MON-L10n-2); the layout reads
	// it for <html lang> (MON-L10n-7) and the selector's selected option.
	Lang string
	// Langs are the shipped languages the selector offers (MON-L10n-5).
	Langs []string
	// IssueURL, SupportURL and CommunityURL are the operator's optional topbar
	// links: bug tracker, support page and community chat, drawn as a bug, a
	// coffee cup and a chat bubble next to the language selector. Empty means no
	// icon.
	IssueURL     string
	SupportURL   string
	CommunityURL string
	// I18n is the JSON island the static scripts read (D74): a safe JSON value
	// built by islandFor, no radio data.
	I18n islandJSON
	// StaticVersion is the static asset cache-buster (AssetVersion); the login
	// page links the same version, tests keep them equal.
	StaticVersion string
	Stale         staleBar
	Node          nodeBlock
	Server        *statsBlock
	Content       any
}

func (s *Server) pageFor(r *http.Request, active, title, subtitle string, content any) page {
	p := principalOf(r)
	lang := s.resolveLang(r)
	pg := page{
		Title: title, Subtitle: subtitle, Active: active, Nav: view.Pages(p.Role, lang),
		UserName: p.User.Name, Theme: themeOf(r),
		Lang:          lang,
		Langs:         i18n.Shipped(),
		IssueURL:      s.cfg.IssueTrackerURL,
		SupportURL:    s.cfg.SupportURL,
		CommunityURL:  s.cfg.CommunityURL,
		I18n:          islandFor(lang),
		StaticVersion: AssetVersion,
		Stale:         s.staleBar(lang), Node: s.nodeBlock(lang), Content: content,
	}
	pg.RoleLabel = i18n.Lookup(lang, "Viewer")
	if p.Role == config.RoleAdmin {
		pg.RoleLabel = i18n.Lookup(lang, "Admin")
	}
	pg.Server = s.serverStats(p.Role, lang)
	return pg
}

func (s *Server) staleBar(lang string) staleBar {
	now := s.now()
	f, last := s.store.Freshness(now)
	switch {
	case f == store.Fresh:
		return staleBar{}
	case last.IsZero():
		return staleBar{Show: true, Down: true, Text: i18n.Lookup(lang, "Waiting for KAM.")}
	default:
		text := fmt.Sprintf(i18n.Lookup(lang, "KAM has not answered for %s. Showing data from %s."), shortAge(now.Sub(last)), last.Local().Format("15:04:05"))
		return staleBar{Show: true, Down: f == store.Down, Text: text}
	}
}

func shortAge(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%d s", int(d/time.Second))
	}
	return fmt.Sprintf("%d min", int(d/time.Minute))
}

func (s *Server) nodeBlock(lang string) nodeBlock {
	now := s.now()
	st, _ := s.store.Status()
	// Link truth lives in the status snapshot: a stream of events alone proves KAM's ring, not
	// that the modem and duty cycle are current (MON-DS-13 per snapshot, MON-DS-17).
	f, _ := s.store.SnapshotFreshness("status", now)
	freqWord := i18n.Lookup(lang, "Freq.:")
	nb := nodeBlock{Name: "KAM", LinkText: i18n.Lookup(lang, "Waiting for KAM"), Frequency: freqWord + " —"}
	if s.demo {
		nb.Mode = "DEMO · GENERATED DATA"
	}
	if st.Epoch == "" {
		nb.LinkClass = "down"
		return nb
	}
	if st.NodeName != "" {
		nb.Name = st.NodeName
	}
	nb.LinkText = i18n.Lookup(lang, "KAM connected")
	switch f {
	case store.Stale:
		nb.LinkClass, nb.LinkText = "stale", i18n.Lookup(lang, "KAM slow to answer")
	case store.Down:
		nb.LinkClass, nb.LinkText = "down", i18n.Lookup(lang, "KAM not answering")
	}
	nb.Frequency = fmt.Sprintf("%s %.3f MHz", freqWord, float64(st.Radio.FrequencyHz)/1e6)
	nb.Radio = fmt.Sprintf("SF%d / BW%s / CR%d", st.Radio.SpreadingFactor, bandkHz(st.Radio.BandwidthHz), st.Radio.CodingRate)
	nb.Uptime = uptime(lang, st.Now.Sub(st.StartedAt))
	// KAM time on every screen: our clock corrected by the measured offset (MON-DS-15).
	if !st.Now.IsZero() {
		off := s.store.ClockOffset()
		nb.KamTime = now.Add(off).Local().Format("15:04:05")
		if a := absDuration(off); a > 2*time.Second {
			direction := i18n.Lookup(lang, "behind")
			if off > 0 {
				direction = i18n.Lookup(lang, "ahead of")
			}
			nb.ClockNote = fmt.Sprintf(i18n.Lookup(lang, "KAM clock %s %s this computer"), shortAge(a), direction)
		}
	}
	return nb
}

// bandkHz turns the stored Hertz into kHz for the radio summary (contract §5.2:
// KAMmon converts for display). 62500 Hz is "62.5", 125000 Hz is "125": whole
// values keep no trailing decimal.
func bandkHz(hz uint32) string {
	return strconv.FormatFloat(float64(hz)/1000, 'f', -1, 64)
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

func (s *Server) overviewPage(w http.ResponseWriter, r *http.Request) {
	lang := s.resolveLang(r)
	data := s.overview(principalOf(r).Role, lang, r.URL.Query().Get("range"))
	s.render(w, r, http.StatusOK, "overview", s.pageFor(r, "overview", i18n.Lookup(lang, "Network overview"), i18n.Lookup(lang, "Observed packets, airtime and rooms for this node"), data))
}

// partial is one named template in an htmx answer, with its data.
type partial struct {
	name string
	data any
}

// sideParts are the sidebar pieces a live refresh rides along out of band: the node block and,
// for admins, the server block (MON-SV-1). A viewer is sent neither the block nor its numbers.
func (s *Server) sideParts(r *http.Request) []partial {
	lang := s.resolveLang(r)
	parts := []partial{{"nodeblock", s.nodeBlock(lang)}}
	if sb := s.serverStats(principalOf(r).Role, lang); sb != nil {
		parts = append(parts, partial{"serverstats", *sb})
	}
	return parts
}

// serverStats builds the admin-only block under the node block (MON-SV-1) from the status
// snapshot the poller already fetched with ?system=true (MON-SV-2). The full numbers ride in
// each row's hover detail; a section the OS cannot measure is left out entirely. It reads the
// store only, asks KAM nothing, and shows nothing at all while KAM has not answered (MON-SV-3).
func (s *Server) serverStats(role config.Role, lang string) *statsBlock {
	if !view.CanSeeServerStats(role) {
		return nil
	}
	st, _ := s.store.Status()
	if st.Epoch == "" {
		return nil
	}
	sys := st.System
	if sys == nil {
		return &statsBlock{Notice: i18n.Lookup(lang, "Needs a newer KAM.")}
	}
	sb := &statsBlock{}
	if sys.CPU != nil {
		row := statRow{Label: "CPU", Value: "—"}
		row.Detail = detailOf(lang, sys.CPU)
		if sys.CPU.Load1m != nil && sys.CPU.Load5m != nil && sys.CPU.Load15m != nil {
			row.Value = fmt.Sprintf("%.2f | %.2f | %.2f", *sys.CPU.Load1m, *sys.CPU.Load5m, *sys.CPU.Load15m)
		}
		sb.Rows = append(sb.Rows, row)
	}
	if sys.Memory != nil {
		sb.Rows = append(sb.Rows, statRow{
			Label: "MEM",
			Value: gaugeSVG(lang, sys.Memory.UsedPercent),
			Detail: fmt.Sprintf(i18n.Lookup(lang, "%s of %s used (%.1f%%) · %s available"),
				sizeBytes(sys.Memory.UsedBytes), sizeBytes(sys.Memory.TotalBytes), sys.Memory.UsedPercent, sizeBytes(sys.Memory.AvailableBytes)),
		})
	}
	if sys.Disk != nil {
		sb.Rows = append(sb.Rows, statRow{
			Label: "DISC",
			Value: gaugeSVG(lang, sys.Disk.UsedPercent),
			Detail: fmt.Sprintf(i18n.Lookup(lang, "%s of %s used (%.1f%%) on %s · %s available"),
				sizeBytes(sys.Disk.UsedBytes), sizeBytes(sys.Disk.TotalBytes), sys.Disk.UsedPercent, sys.Disk.Path, sizeBytes(sys.Disk.AvailableBytes)),
		})
	}
	if sys.Database != nil {
		value, detail := sizeBytes(sys.Database.SizeBytes), fmt.Sprintf("%s · %s", sys.Database.Path, sizeBytes(sys.Database.SizeBytes))
		if sys.Database.WalSizeBytes != nil && *sys.Database.WalSizeBytes > 0 {
			value += " | " + sizeBytes(*sys.Database.WalSizeBytes) + " WAL"
			detail += "; WAL " + sizeBytes(*sys.Database.WalSizeBytes)
		}
		sb.Rows = append(sb.Rows, statRow{Label: "DB", Value: value, Detail: detail})
	}
	return sb
}

// detailOf words the CPU row's hover detail: the model when the OS exposes it, the core count,
// and the load averages or their absence (the contract leaves them null, never zero).
func detailOf(lang string, cpu *kam.SystemCPU) string {
	detail := ""
	if cpu.Model != nil && *cpu.Model != "" {
		detail = *cpu.Model + " · "
	}
	detail += fmt.Sprintf(i18n.Lookup(lang, "%d cores"), cpu.Cores)
	if cpu.Load1m != nil && cpu.Load5m != nil && cpu.Load15m != nil {
		return detail + " · " + fmt.Sprintf(i18n.Lookup(lang, "1/5/15-minute load: %.2f, %.2f, %.2f"), *cpu.Load1m, *cpu.Load5m, *cpu.Load15m)
	}
	return detail + " · " + i18n.Lookup(lang, "load averages unknown on this system")
}

// overviewPartial is the whole overview page in one answer: the metric strip as the main swap,
// the other four regions and the sidebar rides out of band. The range tabs ask for it, so all
// regions change range together (MON-OV-4) and the browser URL follows.
func (s *Server) overviewPartial(w http.ResponseWriter, r *http.Request) {
	data := s.overview(principalOf(r).Role, s.resolveLang(r), r.URL.Query().Get("range"))
	parts := append([]partial{
		{"overview-metrics-live", data},
		{"overview-charts-live-oob", data},
		{"overview-recent-live-oob", data},
		{"overview-rooms-live-oob", data},
		{"overview-automation-live-oob", data},
		{"stalebar", s.staleBar(s.resolveLang(r))},
	}, s.sideParts(r)...)
	s.writeParts(w, r, parts)
}

// overviewPart answers exactly one polled region of the overview page (MON-OV-11, DESIGN.md
// §7.1): a two-second round then never redraws the heading, the tabs or the other regions, and
// text selected in one region survives the rest. The metric strip carries the stale bar and the
// sidebar rides, so a KAM outage or stale snapshot stays visible while everything else polls.
func (s *Server) overviewPart(part string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data := s.overview(principalOf(r).Role, s.resolveLang(r), r.URL.Query().Get("range"))
		parts := []partial{{"overview-" + part + "-live", data}}
		if part == "metrics" {
			parts = append(parts, partial{"stalebar", s.staleBar(s.resolveLang(r))})
			parts = append(parts, s.sideParts(r)...)
		}
		s.writeParts(w, r, parts)
	}
}

// writeParts renders the named templates of an htmx answer into a buffer first, so a template
// error never sends half an answer. The named templates come from the template set of the
// request's resolved language (MON-L10n-2).
func (s *Server) writeParts(w http.ResponseWriter, r *http.Request, parts []partial) {
	var buf bytes.Buffer
	t := s.templateFor(r, "overview")
	for _, part := range parts {
		if err := t.ExecuteTemplate(&buf, part.name, part.data); err != nil {
			http.Error(w, "Template error.", http.StatusInternalServerError)
			return
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = buf.WriteTo(w)
}

var placeholders = map[string]placeholderData{
	"channels": {Text: "Channel activity and decoded messages.", Slice: "slice 3", Doc: "docs/requirements/Channels.md"},
	"rooms":    {Text: "Room activity, remembered clients and posts.", Slice: "slice 3", Doc: "docs/requirements/Rooms.md"},
	"modem":    {Text: "KISS modem snapshot, queries and radio settings.", Slice: "slice 5", Doc: "docs/requirements/KissModem.md"},
}

func (s *Server) placeholder(key string) http.HandlerFunc {
	p, _ := view.Find(key)
	return func(w http.ResponseWriter, r *http.Request) {
		lang := s.resolveLang(r)
		ph := placeholders[key]
		// Literal keys, one per placeholder (MON-L10n-3): a lookup built from ph.Text
		// at run time could never be translated.
		switch key {
		case "channels":
			ph.Text = i18n.Lookup(lang, "Channel activity and decoded messages.")
		case "rooms":
			ph.Text = i18n.Lookup(lang, "Room activity, remembered clients and posts.")
		case "modem":
			ph.Text = i18n.Lookup(lang, "KISS modem snapshot, queries and radio settings.")
		}
		s.render(w, r, http.StatusOK, "placeholder", s.pageFor(r, key, p.Title, i18n.Lookup(lang, "Not built yet"), ph))
	}
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, status int, name string, pg page) {
	s.execute(w, status, s.templateFor(r, name), "layout", pg)
}

// execute renders into a buffer first so a template error never sends half a page.
func (s *Server) execute(w http.ResponseWriter, status int, t *template.Template, name string, data any) {
	var buf bytes.Buffer
	// A missing page template must answer 500, not panic in ExecuteTemplate.
	if t == nil {
		http.Error(w, "Template error.", http.StatusInternalServerError)
		return
	}
	if err := t.ExecuteTemplate(&buf, name, data); err != nil {
		http.Error(w, "Template error.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

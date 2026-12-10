package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kammon.bytecoder.nl/internal/i18n"
)

func write(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "kammon.yml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// A file that still carries the retired viewer_text_channels key loads; the key is ignored
// because KAM's per-channel viewable setting decides now (MON-AX-13).
func TestLoadAppliesDefaultsAndIgnoresRetiredAllowList(t *testing.T) {
	cfg, err := Load(write(t, "viewer_text_channels: [Public, \"#Makers\"]\nusers:\n  - {name: a, password: p, role: admin}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Listen != ":8080" || cfg.KamMonitorURL != "http://127.0.0.1:8766" || cfg.SessionIdle().Hours() != 8 {
		t.Fatalf("defaults not applied: %+v", cfg)
	}
}

func TestPollDefaultsAndOverrides(t *testing.T) {
	cfg, err := Load(write(t, "poll:\n  events: 500ms\n  status: 5s\nusers:\n  - {name: a, password: p, role: viewer}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Poll.Events != 500*time.Millisecond || cfg.Poll.Status != 5*time.Second {
		t.Fatalf("poll overrides not applied: %+v", cfg.Poll)
	}
	if cfg.Poll.Rooms != 10*time.Second || cfg.Poll.Channels != 30*time.Second || cfg.Poll.Adverts != 60*time.Second || cfg.Poll.Timeout != 3*time.Second {
		t.Fatalf("poll defaults not kept: %+v", cfg.Poll)
	}
	if got := cfg.Poll.Every()["events"]; got != 500*time.Millisecond {
		t.Fatalf("Every()[events] = %v", got)
	}
}

func TestFreshnessDefaultsAndOverrides(t *testing.T) {
	cfg, err := Load(write(t, "freshness:\n  stale_after: 15s\n  down_after: 3m\nusers:\n  - {name: a, password: p, role: viewer}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Freshness.StaleAfter != 15*time.Second || cfg.Freshness.DownAfter != 3*time.Minute {
		t.Fatalf("freshness overrides not applied: %+v", cfg.Freshness)
	}
	if cfg.Poll.NotServed != 10*time.Minute {
		t.Fatalf("poll default not kept: %+v", cfg.Poll)
	}
}

func TestLoadRejectsBadConfig(t *testing.T) {
	cases := map[string]string{
		"no users":         "listen: ':1'\n",
		"bad role":         "users:\n  - {name: a, password: p, role: root}\n",
		"empty password":   "users:\n  - {name: a, password: '', role: viewer}\n",
		"duplicate name":   "users:\n  - {name: a, password: p, role: viewer}\n  - {name: a, password: q, role: admin}\n",
		"bad url":          "kam_monitor_url: not-a-url\nusers:\n  - {name: a, password: p, role: viewer}\n",
		"zero idle":        "session_idle_hours: 0\nusers:\n  - {name: a, password: p, role: viewer}\n",
		"negative poll":    "poll: {events: -1s}\nusers:\n  - {name: a, password: p, role: viewer}\n",
		"zero timeout":     "poll: {timeout: 0s}\nusers:\n  - {name: a, password: p, role: viewer}\n",
		"zero not served":  "poll: {not_served: 0s}\nusers:\n  - {name: a, password: p, role: viewer}\n",
		"zero stale after": "freshness: {stale_after: 0s}\nusers:\n  - {name: a, password: p, role: viewer}\n",
		"stale after down": "freshness: {stale_after: 3m, down_after: 2m}\nusers:\n  - {name: a, password: p, role: viewer}\n",
		"latitude only":    "location: {latitude: 52.7}\nusers:\n  - {name: a, password: p, role: viewer}\n",
		"latitude range":   "location: {latitude: 91, longitude: 6}\nusers:\n  - {name: a, password: p, role: viewer}\n",
		"longitude range":  "location: {latitude: 52, longitude: -181}\nusers:\n  - {name: a, password: p, role: viewer}\n",
		"bad hostaddress":  "hostaddress: not-a-url\nusers:\n  - {name: a, password: p, role: viewer}\n",
		"hostaddress path": "hostaddress: 'https://x.example/a?b=1'\nusers:\n  - {name: a, password: p, role: viewer}\n",
	}
	for name, body := range cases {
		if _, err := Load(write(t, body)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

// MON-AX-24: guest access is opt-in; a missing setting means off.
func TestGuestAccessIsOptIn(t *testing.T) {
	for _, c := range []struct {
		name string
		yaml string
		want bool
	}{
		{"missing", "", false},
		{"on", "guest_access: true\n", true},
		{"off", "guest_access: false\n", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg, err := Load(write(t, c.yaml+"users:\n  - {name: a, password: p, role: viewer}\n"))
			if err != nil {
				t.Fatal(err)
			}
			if cfg.GuestAccess != c.want {
				t.Fatalf("guest_access = %v, want %v", cfg.GuestAccess, c.want)
			}
		})
	}
}

// MON-AX-24: GuestAccessFrom reads only the guest_access key, so -demo can honour it.
func TestGuestAccessFrom(t *testing.T) {
	for _, c := range []struct {
		name string
		yaml string
		want bool
	}{
		{"true", "guest_access: true\n", true},
		{"false", "guest_access: false\n", false},
		{"missing", "listen: ':1'\n", false},
		{"empty", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := GuestAccessFrom(write(t, c.yaml)); got != c.want {
				t.Fatalf("GuestAccessFrom = %v, want %v", got, c.want)
			}
		})
	}
	if GuestAccessFrom(filepath.Join(t.TempDir(), "nope.yml")) {
		t.Fatal("a missing file must answer false")
	}
}

func TestHostAddressIsOptionalAndNormalized(t *testing.T) {
	if cfg, err := Load(write(t, "users:\n  - {name: a, password: p, role: viewer}\n")); err != nil || cfg.HostAddress != "" {
		t.Fatalf("hostaddress must stay optional: %q, %v", cfg.HostAddress, err)
	}
	cfg, err := Load(write(t, "hostaddress: https://mon.example.org/\nusers:\n  - {name: a, password: p, role: viewer}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HostAddress != "https://mon.example.org" {
		t.Fatalf("hostaddress = %q, want the trailing slash trimmed", cfg.HostAddress)
	}
}

func TestIssueTrackerURLIsOptionalAndValidated(t *testing.T) {
	users := "users:\n  - {name: a, password: p, role: viewer}\n"
	if cfg, err := Load(write(t, users)); err != nil || cfg.IssueTrackerURL != "" {
		t.Fatalf("issue_tracker_url must stay optional: %q, %v", cfg.IssueTrackerURL, err)
	}
	if _, err := Load(write(t, "issue_tracker_url: ftp://example.org\n"+users)); err == nil {
		t.Fatal("a non-http issue_tracker_url must be refused")
	}
}

// -demo shows its own bug link, and an issue_tracker_url in kammon.yml wins over it.
func TestIssueTrackerURLFromReadsOnlyThatKey(t *testing.T) {
	if got := IssueTrackerURLFrom(filepath.Join(t.TempDir(), "nope.yml")); got != "" {
		t.Fatalf("a missing file must answer empty, got %q", got)
	}
	want := "https://example.org/issues"
	if got := IssueTrackerURLFrom(write(t, "issue_tracker_url: "+want+"\nusers: [oops\n")); got != "" {
		t.Fatalf("broken YAML must answer empty, got %q", got)
	}
	if got := IssueTrackerURLFrom(write(t, "issue_tracker_url: "+want+"\nlanguage: nl\n")); got != want {
		t.Fatalf("IssueTrackerURLFrom = %q, want %q", got, want)
	}
	if Demo().IssueTrackerURL == "" {
		t.Fatal("the demo must carry a bug link of its own")
	}
}

func TestSupportURLIsOptionalAndValidated(t *testing.T) {
	users := "users:\n  - {name: a, password: p, role: viewer}\n"
	if cfg, err := Load(write(t, users)); err != nil || cfg.SupportURL != "" {
		t.Fatalf("support_url must stay optional: %q, %v", cfg.SupportURL, err)
	}
	if _, err := Load(write(t, "support_url: ftp://example.org\n"+users)); err == nil {
		t.Fatal("a non-http support_url must be refused")
	}
}

// -demo shows its own coffee link, and a support_url in kammon.yml wins over it. Both topbar
// links are read from a file full of nested keys, which the reader must not trip over.
func TestSupportURLFromReadsOnlyThatKey(t *testing.T) {
	want := "https://ko-fi.com/example"
	if got := SupportURLFrom(write(t, "support_url: "+want+"\nusers: [oops\n")); got != "" {
		t.Fatalf("broken YAML must answer empty, got %q", got)
	}
	if got := SupportURLFrom(write(t, "support_url: "+want+"\nissue_tracker_url: https://example.org/i\nusers:\n  - {name: a, password: p, role: viewer}\n")); got != want {
		t.Fatalf("SupportURLFrom = %q, want %q", got, want)
	}
	if got := IssueTrackerURLFrom(write(t, "support_url: "+want+"\nissue_tracker_url: https://example.org/i\nusers:\n  - {name: a, password: p, role: viewer}\n")); got != "https://example.org/i" {
		t.Fatalf("IssueTrackerURLFrom = %q with a nested file", got)
	}
	if Demo().SupportURL == "" {
		t.Fatal("the demo must carry a coffee link of its own")
	}
}

func TestLocationIsOptionalAndValidated(t *testing.T) {
	cfg, err := Load(write(t, "location: {latitude: 52.7792, longitude: 6.9069}\nusers:\n  - {name: a, password: p, role: viewer}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Location == nil || cfg.Location.Latitude == nil || *cfg.Location.Latitude != 52.7792 || cfg.Location.Longitude == nil || *cfg.Location.Longitude != 6.9069 {
		t.Fatalf("location = %+v", cfg.Location)
	}
	if plain, err := Load(write(t, "users:\n  - {name: a, password: p, role: viewer}\n")); err != nil || plain.Location != nil {
		t.Fatalf("location must stay optional: %+v, %v", plain.Location, err)
	}
}

func TestUserLogValueHidesPassword(t *testing.T) {
	v := User{Name: "a", Password: "secret", Role: RoleAdmin}.LogValue()
	if strings.Contains(v.String(), "secret") {
		t.Fatalf("password leaked: %s", v)
	}
}

// MON-L10n-1: the language setting takes the shipped codes, and absence or empty
// means follow the visitor's browser (D73).
func TestLanguageAcceptsShippedAndEmpty(t *testing.T) {
	for _, lang := range i18n.Shipped() {
		cfg, err := Load(write(t, "language: "+lang+"\nusers:\n  - {name: a, password: p, role: viewer}\n"))
		if err != nil {
			t.Fatalf("language: %s: %v", lang, err)
		}
		if cfg.Language != lang {
			t.Fatalf("language = %q, want %q", cfg.Language, lang)
		}
	}
	for _, c := range []struct{ name, body string }{
		{"absent", "users:\n  - {name: a, password: p, role: viewer}\n"},
		{"empty", "language: ''\nusers:\n  - {name: a, password: p, role: viewer}\n"},
	} {
		cfg, err := Load(write(t, c.body))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if cfg.Language != "" {
			t.Fatalf("%s: language = %q, want empty", c.name, cfg.Language)
		}
	}
}

// MON-L10n-1: an unknown language is a config error, fail-closed per D76 —
// tier-2 languages validate only once their catalog ships.
func TestLanguageRejectsUnknownValue(t *testing.T) {
	for _, lang := range []string{"it", "pl", "NL", "klingon"} {
		if _, err := Load(write(t, "language: "+lang+"\nusers:\n  - {name: a, password: p, role: viewer}\n")); err == nil {
			t.Errorf("language %q: expected an error", lang)
		}
	}
}

func TestExampleConfigLoads(t *testing.T) {
	if _, err := Load("../../kammon.yml"); err != nil {
		t.Fatal(err)
	}
}

// MON-AX-21: optional TLS needs both halves and readable files.
func TestTLSConfigPairs(t *testing.T) {
	write := func(name, content string) string {
		p := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	cert := write("cert.pem", "fake")
	key := write("key.pem", "fake")
	missing := filepath.Join(t.TempDir(), "missing.pem")

	cases := []struct {
		name string
		yaml string
		want string
	}{
		{"plain http", "users: [{name: a, password: p, role: viewer}]", ""},
		{"cert without key", "tls_cert: " + missing + "\nusers: [{name: a, password: p, role: viewer}]", "go together"},
		{"key without cert", "tls_key: " + missing + "\nusers: [{name: a, password: p, role: viewer}]", "go together"},
		{"missing cert file", "tls_cert: " + missing + "\ntls_key: " + key + "\nusers: [{name: a, password: p, role: viewer}]", "tls_cert:"},
		{"missing key file", "tls_cert: " + cert + "\ntls_key: " + missing + "\nusers: [{name: a, password: p, role: viewer}]", "tls_key:"},
		{"valid pair", "tls_cert: " + cert + "\ntls_key: " + key + "\nusers: [{name: a, password: p, role: viewer}]", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "kammon.yml")
			if err := os.WriteFile(path, []byte(c.yaml), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg, err := Load(path)
			switch {
			case c.want == "" && err != nil:
				t.Fatalf("%s: %v", c.name, err)
			case c.want == "" && cfg.TLSCert != cert && c.name == "valid pair":
				t.Fatalf("%s: cert not kept", c.name)
			case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
				t.Fatalf("%s: err = %v, want it to contain %q", c.name, err, c.want)
			}
		})
	}
}

// The audit trail lives beside the configuration unless the operator says otherwise (MON-AT-12).
func TestAuditFileDefaultsNextToConfig(t *testing.T) {
	path := write(t, "users:\n  - {name: a, password: p, role: admin}\n")
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(filepath.Dir(path), "kammon.audit.jsonl"); cfg.AuditFile != want {
		t.Fatalf("audit_file = %q, want %q", cfg.AuditFile, want)
	}
}

func TestAuditFileOverride(t *testing.T) {
	path := write(t, "audit_file: /var/log/kammon-audit.jsonl\nusers:\n  - {name: a, password: p, role: admin}\n")
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AuditFile != "/var/log/kammon-audit.jsonl" {
		t.Fatalf("audit_file = %q, want the override", cfg.AuditFile)
	}
}

package web

import (
	"testing"
	"time"
)

// MON-L10n-6, D75: relative age wording travels with the request's language; the counts
// and unit letters stay verbatim, English stays byte-identical, and a placeholder catalog
// entry proves the plurals reach the words.
func TestAgoWordingSpotCheck(t *testing.T) {
	cases := []struct {
		lang string
		d    time.Duration
		want string
	}{
		{"en", 0, "just now"},
		{"en", 1 * time.Minute, "1 minute ago"},
		{"en", 2 * time.Minute, "2 minutes ago"},
		{"en", 90 * time.Minute, "1 hour ago"},
		{"en", 50 * time.Hour, "2 days ago"},
		{"nl", 2 * time.Minute, "2 minuten geleden"},
		{"nl", 1 * time.Minute, "1 minute ago"}, // untranslated singular falls back
		{"de", 2 * time.Minute, "vor 2 Minuten"},
		{"fr", 2 * time.Minute, "il y a 2 minutes"},
		{"es", 2 * time.Minute, "hace 2 minutos"},
	}
	for _, c := range cases {
		if got := ago(c.lang, c.d); got != c.want {
			t.Errorf("ago(%q, %v) = %q, want %q", c.lang, c.d, got, c.want)
		}
	}
}

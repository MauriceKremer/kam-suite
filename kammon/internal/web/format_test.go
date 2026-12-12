package web

import (
	"fmt"
	"testing"
	"time"

	"kammon.bytecoder.nl/internal/i18n"
)

// MON-L10n-6, D75: relative age wording travels with the request's words; the counts
// and unit letters stay verbatim, English stays byte-identical, and each language's own
// catalog wording is what comes out (asserted through the catalog, not a pinned translation).
// The plural forms themselves are Words.Count's, tested in the i18n package.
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
		{"nl", 1 * time.Minute, i18n.For("nl").Text("1 minute ago")},
		{"nl", 2 * time.Minute, fmt.Sprintf(i18n.For("nl").Text("%d minutes ago"), 2)},
		{"de", 2 * time.Minute, fmt.Sprintf(i18n.For("de").Text("%d minutes ago"), 2)},
		{"fr", 2 * time.Minute, fmt.Sprintf(i18n.For("fr").Text("%d minutes ago"), 2)},
		{"es", 2 * time.Minute, fmt.Sprintf(i18n.For("es").Text("%d minutes ago"), 2)},
	}
	for _, c := range cases {
		if got := ago(i18n.For(c.lang), c.d); got != c.want {
			t.Errorf("ago(%q, %v) = %q, want %q", c.lang, c.d, got, c.want)
		}
	}
}

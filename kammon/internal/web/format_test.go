package web

import (
	"fmt"
	"testing"
	"time"

	"kammon.bytecoder.nl/internal/i18n"
)

// MON-L10n-6, D75: relative age wording travels with the request's language; the counts
// and unit letters stay verbatim, English stays byte-identical, and each language's own
// catalog wording is what comes out (asserted through Lookup, not a pinned translation).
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
		{"nl", 1 * time.Minute, i18n.Lookup("nl", "1 minute ago")},
		{"nl", 2 * time.Minute, fmt.Sprintf(i18n.Lookup("nl", "%d minutes ago"), 2)},
		{"de", 2 * time.Minute, fmt.Sprintf(i18n.Lookup("de", "%d minutes ago"), 2)},
		{"fr", 2 * time.Minute, fmt.Sprintf(i18n.Lookup("fr", "%d minutes ago"), 2)},
		{"es", 2 * time.Minute, fmt.Sprintf(i18n.Lookup("es", "%d minutes ago"), 2)},
	}
	for _, c := range cases {
		if got := ago(c.lang, c.d); got != c.want {
			t.Errorf("ago(%q, %v) = %q, want %q", c.lang, c.d, got, c.want)
		}
	}
}

// D75: a count with its unit takes the one form for 1 and the other form otherwise, in the
// request's language, and an unknown language answers the English key (MON-L10n-4).
func TestCountWording(t *testing.T) {
	cases := []struct {
		lang      string
		n         int
		one, many string
		want      string
	}{
		{"en", 1, "1 hop", "%d hops", "1 hop"},
		{"en", 2, "1 hop", "%d hops", "2 hops"},
		{"en", 1, "1 minute", "%d minutes", "1 minute"},
		{"en", 15, "1 minute", "%d minutes", "15 minutes"},
		{"nl", 3, "1 hop", "%d hops", fmt.Sprintf(i18n.Lookup("nl", "%d hops"), 3)},
		{"zz", 1, "1 reply", "%d replies", "1 reply"},
	}
	for _, c := range cases {
		if got := countIn(c.lang, c.n, c.one, c.many); got != c.want {
			t.Errorf("countIn(%q, %d, %q, %q) = %q, want %q", c.lang, c.n, c.one, c.many, got, c.want)
		}
	}
}

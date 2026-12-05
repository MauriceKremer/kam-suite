package i18n

import (
	"testing"
)

// MON-L10n-1: the five launch languages ship, sorted.
func TestShippedIsSortedLaunchSet(t *testing.T) {
	got := Shipped()
	if len(got) != 5 || got[0] != "de" || got[1] != "en" || got[2] != "es" || got[3] != "fr" || got[4] != "nl" {
		t.Fatalf("Shipped() = %v", got)
	}
	// Mutating the answer must not touch the package state (D72 callers are concurrent).
	got[0] = "zz"
	if Shipped()[0] != "de" {
		t.Fatal("Shipped() leaked its backing array")
	}
}

// MON-L10n-4, D73: an English key never renders blank — English itself, a
// missing or empty entry and an unknown language all answer the English text.
func TestLookupFallsBackToEnglish(t *testing.T) {
	cases := []struct{ lang, english, want string }{
		{"en", "Overview", "Overview"},
		{"en", "Sign out", "Sign out"},
		{"nl", "Overview", "Overzicht"},
		{"nl", "Sign out", "Sign out"}, // untranslated key falls back
		{"zz", "Overview", "Overview"}, // unknown language falls back
		{"", "Overview", "Overview"},
	}
	for _, c := range cases {
		if got := Lookup(c.lang, c.english); got != c.want {
			t.Errorf("Lookup(%q, %q) = %q, want %q", c.lang, c.english, got, c.want)
		}
	}
	for lang, catalog := range catalogs {
		if lang == "" {
			lang = "en"
		}
		for key := range catalog {
			if got := Lookup(lang, key); got == "" {
				t.Errorf("Lookup(%q, %q) rendered empty", lang, key)
			}
		}
	}
}

// D72, MON-L10n-2: cookie beats config beats Accept-Language beats en;
// unknown, empty and malformed values are skipped, never errors.
func TestResolvePrecedenceMatrix(t *testing.T) {
	cases := []struct {
		name                string
		cookie, cfg, header string
		want                string
	}{
		{"cookie wins", "nl", "de", "en;q=0.5", "nl"},
		{"config beats header", "", "de", "nl;q=0.5", "de"},
		{"unknown cookie skipped", "pt", "de", "nl;q=0.5", "de"},
		{"unknown config skipped", "", "it", "fr;q=0.5", "fr"},
		{"unknown everywhere falls to header", "xx", "yy", "es;q=0.4", "es"},
		{"browser example header", "", "", "nl-NL,nl;q=0.9,en;q=0.8", "nl"},
		{"header only english", "", "", "en-GB,en;q=0.5", "en"},
		{"no header match", "", "", "sv;q=1.0,ru;q=0.7", "en"},
		{"all empty", "", "", "", "en"},
		{"malformed header", "", "", ";; , ,en:q=0.9;;;", "en"},
		{"unknown cookie beats valid config", "nl", "de", "en;q=0.9", "nl"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Resolve(c.cookie, c.cfg, c.header); got != c.want {
				t.Fatalf("Resolve(%q, %q, %q) = %q, want %q", c.cookie, c.cfg, c.header, got, c.want)
			}
		})
	}
}

// MON-L10n-2: the hand-rolled Accept-Language parser, entry by entry.
func TestAcceptLanguageParser(t *testing.T) {
	cases := []struct{ header, want string }{
		{"nl-NL,nl;q=0.9,en;q=0.8", "nl"}, // the spec's example: default q=1 wins
		{"en-US,de;q=0.9", "en"},          // a missing q defaults to 1, so en-US wins
		{"de;q=0.9,en-US;q=0.8", "de"},
		{"EN", "en"},                // case-insensitive on the primary subtag
		{"DE-de", "de"},             // and on the subtag pair
		{"es;q=.5", "es"},           // a leading decimal point is a legal q
		{"es;Q=0.5", "es"},          // uppercase q is tolerated
		{"fr;q=1.0", "fr"},          // q=1 explicit
		{"en;q=abc,nl;q=0.2", "nl"}, // malformed q skipped, next entry used
		{"en;q=2,nl;q=0.3", "nl"},   // out-of-range q skipped
		{"nl;q=0,en;q=0.5", "en"},   // q=0 excludes, per the Accept-Language rules
		{"*,en;q=0.5", "en"},        // the wildcard names nothing shipped
		{"*", "en"},
		{"", "en"},
		{"sv;q=1.0,ru;q=0.9,es;q=0.8", "es"}, // unshipped languages skipped
		{"fr;q=0.6,de;q=0.6", "fr"},          // a tie keeps the first entry
		{"nl;q=0.9,nl-NL;q=0.95", "nl"},      // both tags map to the same language
		{"de-DE,de;q=0.9,en-US;q=0.8", "de"}, // regional tags match their language
	}
	for _, c := range cases {
		t.Run(c.header, func(t *testing.T) {
			if got := bestFromHeader(c.header); got != c.want {
				t.Fatalf("bestFromHeader(%q) = %q, want %q", c.header, got, c.want)
			}
		})
	}
}

// D74: every shipped language is one-vs-other; unknown languages fall back to
// the same family.
func TestPluralFormPerFamily(t *testing.T) {
	for _, lang := range append(Shipped(), "zz") {
		if PluralForm(lang, 1) != "one" {
			t.Errorf("PluralForm(%q, 1) = %q, want one", lang, PluralForm(lang, 1))
		}
		for _, n := range []int{0, 2, 5, -1} {
			if got := PluralForm(lang, n); got != "other" {
				t.Errorf("PluralForm(%q, %d) = %q, want other", lang, n, got)
			}
		}
	}
}

// D76: every shipped non-English catalog has the same key set as the others,
// and no entry renders empty — a language ships complete or not at all.
func TestCatalogsMatchEnglishKeysAndAreComplete(t *testing.T) {
	en := Shipped() // sorted; en sits second
	var reference map[string]string
	for _, lang := range en {
		if lang == "en" {
			continue
		}
		catalog := catalogs[lang]
		if len(catalog) == 0 {
			t.Errorf("%s ships an empty catalog", lang)
			continue
		}
		if reference == nil {
			reference = catalog
			continue
		}
		if len(catalog) != len(reference) {
			t.Errorf("%s has %d entries, %s has %d", lang, len(catalog), "reference", len(reference))
		}
		for key := range catalog {
			if _, ok := reference[key]; !ok {
				t.Errorf("%s has %q, which the other catalogs lack", lang, key)
			}
		}
		for key := range reference {
			if _, ok := catalog[key]; !ok {
				t.Errorf("%s misses %q", lang, key)
			}
		}
		for key, value := range catalog {
			if value == "" {
				t.Errorf("%s: %q translates to an empty string", lang, key)
			}
		}
	}
}

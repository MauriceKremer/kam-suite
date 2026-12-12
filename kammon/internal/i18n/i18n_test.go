package i18n

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// MON-L10n-1: the five launch languages ship, sorted.
func TestShippedIsSortedLaunchSet(t *testing.T) {
	got := Shipped()
	if len(got) != 5 || got[0] != "de" || got[1] != "en" || got[2] != "es" || got[3] != "fr" || got[4] != "nl" {
		t.Fatalf("Shipped() = %v", got)
	}
	// Mutating the answer must not touch the package state (D73 callers are concurrent).
	got[0] = "zz"
	if Shipped()[0] != "de" {
		t.Fatal("Shipped() leaked its backing array")
	}
}

// MON-L10n-4, D73: an English key never renders blank — English itself, a key no
// catalog holds, and an unknown or empty language all answer the English text.
func TestWordsFallBackToEnglish(t *testing.T) {
	const absent = "This key is in no catalog." // a test-only literal, never shipped
	cases := []struct{ lang, english, want string }{
		{"en", "Overview", "Overview"},
		{"nl", "Overview", For("nl").Text("Overview")}, // the catalog's own answer
		{"nl", absent, absent},                         // a key no catalog holds falls back
		{"zz", "Overview", "Overview"},                 // unknown language falls back
		{"", "Overview", "Overview"},
	}
	for _, c := range cases {
		if got := For(c.lang).Text(c.english); got != c.want {
			t.Errorf("For(%q).Text(%q) = %q, want %q", c.lang, c.english, got, c.want)
		}
	}
	if For("nl").Text("Overview") == "Overview" {
		t.Error("the Dutch catalog does not translate the sidebar's first title")
	}
	for lang, catalog := range catalogs {
		for key := range catalog {
			if got := For(lang).Text(key); got == "" {
				t.Errorf("For(%q).Text(%q) rendered empty", lang, key)
			}
		}
	}
}

// D78: the zero value speaks English, and Lang names the language the template set and
// <html lang> need. A language no catalog holds is not echoed back as if it were served.
func TestWordsLangAndZeroValue(t *testing.T) {
	var zero Words
	if got := zero.Lang(); got != "en" {
		t.Errorf("zero Words Lang() = %q, want en", got)
	}
	if got := zero.Text("Overview"); got != "Overview" {
		t.Errorf("zero Words Text(Overview) = %q, want Overview", got)
	}
	for _, c := range []struct{ in, want string }{
		{"nl", "nl"}, {"en", "en"}, {"", "en"}, {"zz", "en"}, {"NL", "en"},
	} {
		if got := For(c.in).Lang(); got != c.want {
			t.Errorf("For(%q).Lang() = %q, want %q", c.in, got, c.want)
		}
	}
}

// D75: Count picks the singular form only where the plural rule says one, and falls back
// to English wording for a language no catalog holds.
func TestWordsCount(t *testing.T) {
	const one, other = "1 hop", "%d hops"
	for _, c := range []struct {
		lang string
		n    int
		want string
	}{
		{"en", 1, "1 hop"},
		{"en", 2, "2 hops"},
		{"en", 0, "0 hops"},
		{"nl", 1, For("nl").Text(one)},
		{"nl", 3, fmt.Sprintf(For("nl").Text(other), 3)},
		{"zz", 1, "1 hop"},
		{"zz", 4, "4 hops"},
		{"", 1, "1 hop"},
	} {
		if got := For(c.lang).Count(c.n, one, other); got != c.want {
			t.Errorf("For(%q).Count(%d) = %q, want %q", c.lang, c.n, got, c.want)
		}
	}
}

// D73, MON-L10n-2: cookie beats config beats Accept-Language beats en;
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
		{"nl;charset=utf-8", "nl"},           // an unknown parameter is not a malformed q
		{"nl; charset=utf-8; q=0.8", "nl"},   // the q parameter found among others still counts
		{"fr;charset=utf-8", "fr"},           // and it does not drop the entry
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
		if pluralForm(lang, 1) != "one" {
			t.Errorf("pluralForm(%q, 1) = %q, want one", lang, pluralForm(lang, 1))
		}
		for _, n := range []int{0, 2, 5, -1} {
			if got := pluralForm(lang, n); got != "other" {
				t.Errorf("pluralForm(%q, %d) = %q, want other", lang, n, got)
			}
		}
	}
}

// D77, MON-L10n-3: every shipped non-English catalog has the same key set as the others,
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

// usedKeys gathers every English key the code looks up: the tr "..." literals in
// the templates and the Words.Text("...") / Words.Count(n, "...", "...") literals in
// the Go sources (D78 narrowed the lookup to one interface, so the patterns are two).
// MON-L10n-3 and D77 say a language ships complete, so the catalogs are compared
// against what the code actually asks for — not against one another, which cannot
// catch a key that is missing everywhere.
func usedKeys(t *testing.T) map[string]string {
	t.Helper()
	type source struct {
		match  func(path string) bool
		re     *regexp.Regexp
		groups []int // 1-based submatch indexes that are keys
	}
	sources := []source{
		{ // tr "..." in the templates
			match:  func(p string) bool { return strings.HasSuffix(p, ".html") },
			re:     regexp.MustCompile(`tr\s+"((?:[^"\\]|\\.)*)"`),
			groups: []int{1},
		},
		{ // words.Text("...") in the Go sources
			match:  func(p string) bool { return strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") },
			re:     regexp.MustCompile(`\.Text\("((?:[^"\\]|\\.)*)"`),
			groups: []int{1},
		},
		{ // words.Count(n, "...", "...") carries its one/other keys as literals (D75)
			match:  func(p string) bool { return strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") },
			re:     regexp.MustCompile(`\.Count\([^,]+,\s*"((?:[^"\\]|\\.)*)",\s*"((?:[^"\\]|\\.)*)"\)`),
			groups: []int{1, 2},
		},
	}
	keys := map[string]string{}
	for _, src := range sources {
		err := filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && (d.Name() == "testdata" || d.Name() == "static" || d.Name() == "i18n" || d.Name() == "prototype") {
				return fs.SkipDir
			}
			if !src.match(path) {
				return nil
			}
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, m := range src.re.FindAllStringSubmatch(string(body), -1) {
				for _, g := range src.groups {
					// Unquote so "\n" in the source matches a real newline in the catalog.
					key, err := strconv.Unquote(`"` + m[g] + `"`)
					if err != nil {
						key = m[g]
					}
					keys[key] = path
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk sources: %v", err)
		}
	}
	return keys
}

// D77/MON-L10n-3: every key the code uses appears in every non-English catalog,
// and no catalog carries a key the code never asks for (a stale key means English
// wording changed and the translations were not updated). This is what makes
// "all catalogs pass" real evidence that a page speaks the language.
func TestEveryUsedKeyIsInEveryCatalog(t *testing.T) {
	keys := usedKeys(t)
	if len(keys) < 100 { // guard: a broken walk must not make this test vacuous
		t.Fatalf("only %d keys found; the extractor is broken", len(keys))
	}
	for _, lang := range Shipped() {
		if lang == "en" {
			continue
		}
		catalog := catalogs[lang]
		for key, where := range keys {
			if _, ok := catalog[key]; !ok {
				t.Errorf("%s misses %q (used at %s)", lang, key, where)
			}
		}
		for key := range catalog {
			if _, ok := keys[key]; !ok {
				t.Errorf("%s has %q, which no code asks for", lang, key)
			}
		}
		for key, value := range catalog {
			if value == "" {
				t.Errorf("%s: %q translates to an empty string", lang, key)
			}
		}
	}
}

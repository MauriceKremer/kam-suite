// Package i18n resolves KAMmon's UI language and holds the shipped catalogs
// (MON-L10n-1..4, D73..D75). The mechanism is compile-time Go string maps: the
// English string is the key, English itself needs no catalog, and a missing,
// empty or unknown key always renders as its English text — never blank.
// Per-request resolution follows D73: cookie, then config, then the visitor's
// Accept-Language header, then English.
package i18n

import (
	"slices"
	"strconv"
	"strings"
)

var catalogs = map[string]map[string]string{
	"en": {},
	"nl": nlCatalog,
	"de": deCatalog,
	"fr": frCatalog,
	"es": esCatalog,
}

// shipped is derived from catalogs so the two lists cannot drift apart: every
// catalog KAMmon holds is a language it offers.
var shipped = func() []string {
	codes := make([]string, 0, len(catalogs))
	for code := range catalogs {
		codes = append(codes, code)
	}
	slices.Sort(codes)
	return codes
}()

// Shipped returns the language codes KAMmon serves, sorted (MON-L10n-1).
func Shipped() []string {
	return slices.Clone(shipped)
}

// Lookup returns lang's translation of the English text (D74, MON-L10n-4):
// English itself, an unknown language, or a missing or empty entry answers
// the English text, so a template never renders blank for an English key.
func Lookup(lang, english string) string {
	if translation, ok := catalogs[lang][english]; ok && translation != "" {
		return translation
	}
	return english
}

// Resolve implements the D73 precedence chain (MON-L10n-1): a valid kammon_lang
// cookie wins, then the node's configured language, then the best shipped
// match in the visitor's Accept-Language header, then English. Unknown, empty
// and malformed values are skipped, never errors.
func Resolve(cookieVal, configVal, acceptHeader string) string {
	for _, value := range []string{cookieVal, configVal} {
		if known(value) {
			return value
		}
	}
	return bestFromHeader(acceptHeader)
}

// known reports whether lang names a shipped language.
func known(lang string) bool {
	_, ok := catalogs[lang]
	return ok
}

// bestFromHeader walks a raw Accept-Language header ("nl-NL,nl;q=0.9,en;q=0.8")
// and answers the shipped language with the highest q-value, matching
// case-insensitively on the primary subtag. Malformed entries, explicit q=0
// exclusions and the * wildcard are skipped; with no shipped match the answer
// is English (MON-L10n-4). The header never needs to be trusted for anything
// but a hint, so the parser is forgiving by construction.
func bestFromHeader(header string) string {
	best, bestQ := "en", 0.0
	for _, entry := range strings.Split(header, ",") {
		entry = strings.TrimSpace(entry)
		tag, params, hasParams := strings.Cut(entry, ";")
		tag = strings.TrimSpace(tag)
		if tag == "" || tag == "*" {
			continue
		}
		q := 1.0
		if hasParams {
			// Only the q parameter matters; other parameters (charset, level) are
			// ignored rather than making a valid entry count as malformed.
			q = 1.0
			found := false
			for _, param := range strings.Split(params, ";") {
				name, value, ok := strings.Cut(strings.TrimSpace(strings.ToLower(param)), "=")
				if !ok || strings.TrimSpace(name) != "q" {
					continue
				}
				found = true
				parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
				if err != nil || parsed <= 0 || parsed > 1 {
					q = -1 // malformed or excluded (q=0); skip this entry
					break
				}
				q = parsed
			}
			if !found {
				q = 1.0 // parameters without q carry no ranking
			}
			if q < 0 {
				continue
			}
		}
		if primary := strings.ToLower(strings.SplitN(tag, "-", 2)[0]); known(primary) && q > bestQ {
			best, bestQ = primary, q
		}
	}
	return best
}

// PluralForm names the form a count takes in a language (D75): "one" or
// "other". Every shipped language belongs to the one-vs-other family; the
// proposed community languages (pl, cs) later get their own form rules here,
// and format helpers build the form into their key, as in "%d minutes ago".
func PluralForm(lang string, n int) string {
	if n == 1 {
		return "one"
	}
	return "other"
}

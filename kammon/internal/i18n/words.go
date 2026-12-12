package i18n

import "fmt"

// Words is the wording of one resolved language: the value a request resolves once
// and hands down, so no caller carries a language code around (D78). Its zero value
// speaks English, so an unset Words is safe and never blank.
type Words struct {
	lang string
}

// For returns the Words of lang. An empty or unknown language speaks English, which
// is also what the zero value answers (MON-L10n-4).
func For(lang string) Words {
	if !known(lang) {
		return Words{}
	}
	return Words{lang: lang}
}

// Lang is the language code the words speak, "en" for the zero value. The layout reads
// it for <html lang> (MON-L10n-7) and the server picks the template set with it (D74).
func (w Words) Lang() string {
	if w.lang == "" {
		return "en"
	}
	return w.lang
}

// Text returns the translation of an English key: for English itself, an unknown
// language, or a missing or empty entry, the English key comes back unchanged, so a
// template never renders blank (D74, MON-L10n-4).
func (w Words) Text(english string) string {
	return lookup(w.Lang(), english)
}

// Count words one count (D75): the "one" form carries the literal singular wording,
// the "other" form a "%d <unit>s" key with the count substituted after lookup. Both
// keys are literals supplied by the caller, never built from parts: a composed key can
// never be translated, because no catalog can hold what the code invents at run time.
func (w Words) Count(n int, one, other string) string {
	if pluralForm(w.Lang(), n) == "one" {
		return lookup(w.Lang(), one)
	}
	return fmt.Sprintf(lookup(w.Lang(), other), n)
}

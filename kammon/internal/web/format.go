package web

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"kammon.bytecoder.nl/internal/i18n"
)

// agoIn words one count: the "one" form carries the literal singular wording, the
// "other" form the "%d <unit>s ago" key (D75) with the count substituted after lookup.
// Both keys are literals supplied by the caller, never built from parts: a composed key
// can never be translated, because no catalog can hold what the code invents at run time.
func agoIn(lang string, n int, one, other string) string {
	if i18n.PluralForm(lang, n) == "one" {
		return i18n.Lookup(lang, one)
	}
	return fmt.Sprintf(i18n.Lookup(lang, other), n)
}

// countIn words one count and its unit, for example "1 hop" or "2 hops" (D75).
// Literal one/other keys, as agoIn does.
func countIn(lang string, n int, one, other string) string {
	if i18n.PluralForm(lang, n) == "one" {
		return i18n.Lookup(lang, one)
	}
	return fmt.Sprintf(i18n.Lookup(lang, other), n)
}

// ago turns an age into words for screens, for example "2 minutes ago".
func ago(lang string, d time.Duration) string {
	switch {
	case d < 2*time.Second:
		return i18n.Lookup(lang, "just now")
	case d < time.Minute:
		return agoIn(lang, int(d/time.Second), "1 second ago", "%d seconds ago")
	case d < time.Hour:
		return agoIn(lang, int(d/time.Minute), "1 minute ago", "%d minutes ago")
	case d < 48*time.Hour:
		return agoIn(lang, int(d/time.Hour), "1 hour ago", "%d hours ago")
	default:
		return agoIn(lang, int(d/(24*time.Hour)), "1 day ago", "%d days ago")
	}
}

// uptime formats a duration as "3d 14h 26m" (the count and unit letters stay verbatim,
// MON-L10n-6); only the leading word travels.
func uptime(lang string, d time.Duration) string {
	if d < 0 {
		d = 0
	}
	days, hours, minutes := int(d/(24*time.Hour)), int(d/time.Hour)%24, int(d/time.Minute)%60
	switch {
	case days > 0:
		return i18n.Lookup(lang, "Uptime") + fmt.Sprintf(" %dd %dh %dm", days, hours, minutes)
	case hours > 0:
		return i18n.Lookup(lang, "Uptime") + fmt.Sprintf(" %dh %dm", hours, minutes)
	default:
		return i18n.Lookup(lang, "Uptime") + fmt.Sprintf(" %dm", minutes)
	}
}

// sizeBytes writes a byte count for people, trimming whole decimals: "8 KB", "1.2 MB", "24 GB".
func sizeBytes(n uint64) string {
	value, unit := float64(n), "B"
	switch {
	case n >= 1<<40:
		value, unit = float64(n)/(1<<40), "TB"
	case n >= 1<<30:
		value, unit = float64(n)/(1<<30), "GB"
	case n >= 1<<20:
		value, unit = float64(n)/(1<<20), "MB"
	case n >= 1<<10:
		value, unit = float64(n)/(1<<10), "KB"
	}
	return strings.TrimSuffix(strconv.FormatFloat(value, 'f', 1, 64), ".0") + " " + unit
}

// thousands writes 1284 as "1,284".
func thousands(n int) string {
	s := strconv.Itoa(n)
	if n < 0 {
		return "-" + thousands(-n)
	}
	var out strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out.WriteByte(',')
		}
		out.WriteRune(r)
	}
	return out.String()
}

// orDash renders an empty string as a dash (MON-TR-8).
func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

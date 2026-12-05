// Package view holds the visibility rules: what each role may see (docs/requirements/Access.md §3).
// Templates never decide this; they receive values that are already filtered (MON-AX-14).
package view

import (
	"fmt"
	"slices"
	"time"

	"kammon.bytecoder.nl/internal/config"
	"kammon.bytecoder.nl/internal/i18n"
	"kammon.bytecoder.nl/internal/kam"
)

// Indicator is the activity indicator of a room client (Rooms.md §3.1). Colour comes from the CSS
// class, the shape belongs to the class too, and Title and Text carry the words (MON-RM-7).
type Indicator struct{ Class, Title, Text string }

// Activity picks the indicator state for a last-heard time, computed from KAM's clock (MON-RM-4, 5).
// The words travel in the visitor's language (MON-L10n-6 keeps times and numbers outside);
// an untranslated key falls back to its English text (MON-L10n-4).
func Activity(lang string, now time.Time, at *time.Time) Indicator {
	if at == nil {
		return Indicator{Class: "unknown", Title: i18n.Lookup(lang, "Unknown: no time is recorded."), Text: i18n.Lookup(lang, "Unknown")}
	}
	switch age := now.Sub(*at); {
	case age < 5*time.Minute:
		return Indicator{Class: "fresh", Title: i18n.Lookup(lang, "Heard under 5 minutes ago."), Text: i18n.Lookup(lang, "Fresh")}
	case age < time.Hour:
		return Indicator{Class: "recent", Title: i18n.Lookup(lang, "Heard 5 to 60 minutes ago."), Text: i18n.Lookup(lang, "Recent")}
	case age <= 24*time.Hour:
		return Indicator{Class: "older", Title: i18n.Lookup(lang, "Heard 1 to 24 hours ago."), Text: i18n.Lookup(lang, "Older")}
	default:
		return Indicator{Class: "stale", Title: i18n.Lookup(lang, "Stale Node: silent for over 24 hours."), Text: i18n.Lookup(lang, "Stale Node")}
	}
}

// ClientRow is what a role may see of a room client's activity (MON-OV-9, MON-RM-8).
type ClientRow struct {
	Label string
	Ind   Indicator
}

// RecentClients are the two most recently active clients, newest first, unknown times last. A viewer
// gets no rows, because client names and keys are admin-only (MON-RM-12).
func RecentClients(lang string, role config.Role, clients []kam.RoomClient, nowKAM time.Time) []ClientRow {
	if role != config.RoleAdmin {
		return nil
	}
	sorted := append([]kam.RoomClient(nil), clients...)
	slices.SortFunc(sorted, func(a, b kam.RoomClient) int {
		switch {
		case a.LastActivityAt == nil && b.LastActivityAt == nil:
			return 0
		case a.LastActivityAt == nil:
			return 1
		case b.LastActivityAt == nil:
			return -1
		default:
			return b.LastActivityAt.Compare(*a.LastActivityAt)
		}
	})
	if len(sorted) > 2 {
		sorted = sorted[:2]
	}
	rows := make([]ClientRow, 0, len(sorted))
	for _, c := range sorted {
		label := c.PublicKey
		if c.Label != nil && *c.Label != "" {
			label = *c.Label
		}
		rows = append(rows, ClientRow{Label: label, Ind: Activity(lang, nowKAM, c.LastActivityAt)})
	}
	return rows
}

// Page is one entry of the sidebar.
type Page struct {
	Key, Title, Path string
	Icon             string
	Admin            bool
	External         bool // true opens a different site in a new browser tab; never this server's route
}

var pages = []Page{
	{Key: "overview", Title: "Overview", Path: "/", Icon: "activity"},
	{Key: "traffic", Title: "Traffic", Path: "/traffic", Icon: "radio-tower"},
	{Key: "adverts", Title: "Adverts", Path: "/adverts", Icon: "map-pin"},
	{Key: "channels", Title: "Channels", Path: "/channels", Icon: "hash"},
	{Key: "rooms", Title: "Rooms", Path: "/rooms", Icon: "messages-square", Admin: true},
	{Key: "web-users", Title: "Web users", Path: "/web-users", Icon: "shield-check", Admin: true},
	{Key: "audit", Title: "Audit trail", Path: "/audit", Icon: "scroll-text", Admin: true},
	{Key: "automations", Title: "Automations", Path: "/automations", Icon: "workflow", Admin: true},
	{Key: "modem", Title: "KISS modem", Path: "/modem", Icon: "cpu", Admin: true},
	{Key: "manuals", Title: "Manuals", Path: manualsRoot, Icon: "arrow-up-right", External: true},
}

// Pages lists the sidebar entries a role may use (MON-AX-12). The manuals link (D38) is not a page: it lists with every role and has no route.
// Titles travel in the visitor's language; an empty or unknown lang keeps the English title (MON-L10n-4).
func Pages(role config.Role, lang string) []Page {
	// The titles are looked up through literals so the key extractor can see them
	// (MON-L10n-3); a lookup built from p.Title at run time could never be translated.
	titles := map[string]string{
		"overview":    i18n.Lookup(lang, "Overview"),
		"traffic":     i18n.Lookup(lang, "Traffic"),
		"adverts":     i18n.Lookup(lang, "Adverts"),
		"channels":    i18n.Lookup(lang, "Channels"),
		"rooms":       i18n.Lookup(lang, "Rooms"),
		"web-users":   i18n.Lookup(lang, "Web users"),
		"audit":       i18n.Lookup(lang, "Audit trail"),
		"automations": i18n.Lookup(lang, "Automations"),
	}
	out := make([]Page, 0, len(pages))
	for _, p := range pages {
		if !p.Admin || role == config.RoleAdmin {
			if title := titles[p.Key]; title != "" {
				p.Title = title
			}
			if p.Key == "manuals" {
				p.Path = manualsPath(lang)
			}
			out = append(out, p)
		}
	}
	return out
}

// manualsRoot is the published manuals site (D38): Pages publishes docs/, so the
// English reader manual sits at manuals/KAMSuite.html and each language tree at
// manuals/<code>/KAMSuite.html (MONO-09, DOC-MAN-01). No tree has an index page.
const manualsRoot = "https://mauricekremer.github.io/kam-suite/manuals/KAMSuite.html"

// manualsPath sends the visitor to the reader manual in their own language when that
// tree exists, and to the English one otherwise. Only the three reader manuals are
// translated (MONO-10), so English and the four trees are the known set here.
func manualsPath(lang string) string {
	switch lang {
	case "nl", "de", "fr", "es":
		return "https://mauricekremer.github.io/kam-suite/manuals/" + lang + "/KAMSuite.html"
	default:
		return manualsRoot
	}
}

// Find returns a page by key.
func Find(key string) (Page, bool) {
	for _, p := range pages {
		if p.Key == key {
			return p, true
		}
	}
	return Page{}, false
}

// CanReadChannelText: admins read every channel; viewers only the channels KAM marks viewable,
// passed in as their names (MON-AX-13, API-CH-5).
func CanReadChannelText(role config.Role, viewable []string, channel string) bool {
	return role == config.RoleAdmin || slices.Contains(viewable, config.NormalizeChannel(channel))
}

// VisibleEvent is ev as role may see it. A channel KAM does not mark viewable is hidden from a
// viewer completely: its name and the sender are removed, so the packet reads like a group text
// KAM could not decode (MON-AX-13, API-CH-5). Admins see every event unchanged.
func VisibleEvent(role config.Role, viewable []string, ev kam.Event) kam.Event {
	if ev.Channel == "" || CanReadChannelText(role, viewable, ev.Channel) {
		return ev
	}
	ev.Channel = ""
	if ev.PayloadType == "GRP_TXT" {
		ev.Name = ""
	}
	return ev
}

// CanReadMessage: admins read every message; viewers only a message KAM marks viewable
// (MON-AX-13, API-CH-5).
func CanReadMessage(role config.Role, viewable bool) bool {
	return role == config.RoleAdmin || viewable
}

// CanEditScripts: editors, dry runs and every script action are admin-only; viewers see the
// list's names, state, revision and run information but never the source (MON-AU-4, §6).
func CanEditScripts(role config.Role) bool {
	return role == config.RoleAdmin
}

// CanSeeServerStats: KAMmon's own operating numbers are for the administrator; a viewer is never
// sent them (MON-SV-1).
func CanSeeServerStats(role config.Role) bool {
	return role == config.RoleAdmin
}

// PacketLabel is the source or destination text of a packet event (docs/requirements/Traffic.md §3.1).
// A channel a viewer may not read is hidden with its sender (VisibleEvent) and never appears in the page.
// Events carry room ids, not room names; the caller supplies a resolver against the room snapshot.
// The words travel in the visitor's language; names, hashes and "KAM" stay verbatim (MON-L10n-6).
func PacketLabel(lang string, role config.Role, allow []string, ev kam.Event, roomName func(id string) string) string {
	ev = VisibleEvent(role, allow, ev)
	resolve := func(room string) string {
		if room == "" {
			return "—"
		}
		if roomName != nil && roomName(room) != "" {
			return roomName(room)
		}
		return room
	}
	switch {
	case ev.Kind == kam.KindTX:
		switch ev.Origin {
		case "room":
			return "KAM → " + resolve(ev.Room)
		case "advert":
			return i18n.Lookup(lang, "KAM advert")
		default:
			if ev.Channel != "" {
				return "KAM → " + ev.Channel
			}
			return "KAM"
		}
	case ev.PayloadType == "ADVERT":
		if ev.Name == "" {
			return i18n.Lookup(lang, "Unnamed advert")
		}
		return ev.Name
	case ev.PayloadType == "GRP_TXT" && ev.Channel == "":
		return i18n.Lookup(lang, "Unknown channel")
	case ev.PayloadType == "GRP_TXT":
		if ev.Name != "" {
			return fmt.Sprintf("%s → %s", ev.Name, ev.Channel)
		}
		return fmt.Sprintf(i18n.Lookup(lang, "Unknown sender → %s"), ev.Channel)
	case ev.Room != "":
		return fmt.Sprintf(i18n.Lookup(lang, "→ %s (probable)"), resolve(ev.Room))
	case ev.DestHash != "":
		return ev.PayloadType + " → " + ev.DestHash
	default:
		return ev.PayloadType
	}
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// traffic.go builds the Traffic page from the store's event ring alone (docs/requirements/Traffic.md,
// MON-TR-1). The filter combines free text on the rendered source / destination text, packet type,
// direction and a hide-repeats toggle; the state lives in the URL query string (MON-TR-5, 6).
// Each row carries the full record of its packet as the detail that a click opens under the row
// (MON-TR-14); the templates stay dumb and detail.js only shows or hides it.
package web

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"kammon.bytecoder.nl/internal/config"
	"kammon.bytecoder.nl/internal/i18n"
	"kammon.bytecoder.nl/internal/kam"
	"kammon.bytecoder.nl/internal/store"
	"kammon.bytecoder.nl/internal/view"
)

const rowsPerLoad = 100 // MON-TR-2

type typeCount struct{ Name, Count, Percent string }

// detailField is one label-value line in the expandable detail under a row (MON-TR-14).
type detailField struct{ Label, Value string }

type trafficRow struct {
	Time, Dir, Type, TypeClass, Label, Hops string
	Repeat                                  bool
	Seq                                     uint64
	Details                                 []detailField
}

type trafficData struct {
	Text, Type, Direction string
	HideRepeats           bool

	TypeOptions []string
	Types       []typeCount
	Summary     string

	Rows        []trafficRow
	MoreURL     string
	LiveURL     string
	PushURL     string
	CSVURL      string
	HistoryNote string
}

// trafficView filters the event ring and returns the page state for one request.
func (s *Server) trafficView(words i18n.Words, role config.Role, q url.Values) trafficData {
	allow := s.viewableChannels()
	f := trafficFilterFrom(q)
	data := trafficData{Text: f.text, Type: f.typ, Direction: f.dir, HideRepeats: f.hide}
	matches := s.trafficMatches(words, role, allow, f)

	total := len(matches)
	rx, tx := 0, 0
	for _, ev := range matches {
		if ev.Kind == kam.KindRX {
			rx++
		} else {
			tx++
		}
	}
	data.Summary = fmt.Sprintf(words.Text("%s matching · %s RX · %s TX"), thousands(total), thousands(rx), thousands(tx))

	// The type summary covers everything the filter matches, not only the visible rows (MON-TR-7).
	data.Types = typeCounts(countTypes(matches), total)
	data.TypeOptions = typeOptions(s.store.Recent(store.EventRingSize))

	// Newest first, rowsPerLoad rows from skip (MON-TR-2).
	skip := skipFrom(q)
	begin, end := min(skip, total), min(skip+rowsPerLoad, total)
	if begin < end {
		for _, ev := range matches[begin:end] {
			data.Rows = append(data.Rows, s.trafficRowFor(words, role, allow, ev))
		}
	}

	base := f.query()
	data.PushURL = "/traffic?" + base
	data.CSVURL = "/traffic.csv?" + base
	data.LiveURL = "/ui/traffic?" + f.querySkip(skip)
	if end < total {
		data.MoreURL = "/ui/traffic?" + f.querySkip(end)
	} else {
		// The store holds fewer events than asked for (MON-TR-12).
		if oldest := s.store.OldestEventAt(); total > 0 {
			data.HistoryNote = fmt.Sprintf(words.Text("History starts at %s."), oldest.Local().Format("15:04"))
		} else {
			data.HistoryNote = words.Text("No packets in the store yet.")
		}
	}
	return data
}

// trafficMatches is every packet event in the ring that passes the filter, newest first.
func (s *Server) trafficMatches(words i18n.Words, role config.Role, allow []string, f trafficFilter) []kam.Event {
	all := s.store.Recent(store.EventRingSize)
	matches := make([]kam.Event, 0, 256)
	for _, ev := range all {
		if ev.Kind != kam.KindRX && ev.Kind != kam.KindTX {
			continue // room, script and modem activity are not packets (MON-TR-4)
		}
		// A hidden channel's name never reaches a viewer, not even through the text filter or
		// the row details (MON-AX-13).
		ev = view.VisibleEvent(role, allow, ev)
		if !f.matches(ev, view.PacketLabel(words, role, allow, ev, s.roomNames())) {
			continue
		}
		matches = append(matches, ev)
	}
	return matches
}

func (s *Server) trafficRowFor(words i18n.Words, role config.Role, allow []string, ev kam.Event) trafficRow {
	roomName := s.roomNames()
	label := view.PacketLabel(words, role, allow, ev, roomName)
	row := trafficRow{
		Time:  ev.At.Local().Format("15:04:05"),
		Dir:   "RX",
		Type:  orDash(ev.PayloadType),
		Label: label,
		Hops:  hopCount(words, ev),
	}
	if ev.Kind == kam.KindTX {
		row.Dir = "TX"
	}
	row.TypeClass = typeClass(ev.PayloadType)
	// SNR and RSSI stay in the event data but are not displayed: behind a local repeater they say
	// how well KAM heard the repeater, not anything about the sender (docs/DECISIONS.md D19).
	row.Repeat = ev.Duplicate
	row.Seq = ev.Seq
	row.Details = eventDetails(words, label, ev, roomName)
	return row
}

// hopCount is the table's hops column: the count alone, because the route type lives in the
// details. A dash when the event carries none, since zero is never used to mean unknown (MON-TR-8).
func hopCount(words i18n.Words, ev kam.Event) string {
	if ev.Hops == 0 {
		return "—"
	}
	return words.Count(ev.Hops, "1 hop", "%d hops")
}

// routeText renders the route and hops (Traffic.md §1): "flood · 2 hops", or a dash when the event
// carries none. Zero is never used to mean unknown (MON-TR-8).
func routeText(words i18n.Words, ev kam.Event) string {
	switch {
	case ev.Route == "" && ev.Hops == 0:
		return "—"
	case ev.Route == "":
		return words.Count(ev.Hops, "1 hop", "%d hops")
	case ev.Hops > 0:
		return ev.Route + " · " + words.Count(ev.Hops, "1 hop", "%d hops")
	default:
		return ev.Route
	}
}

// eventDetails is the full record behind one traffic row (docs/requirements/Traffic.md §4,
// MON-TR-14). It repeats the row's own values so the detail reads on its own and adds what the
// table does not show: the event number, the exact time with the date, the packet length, the
// hashes and, for KAM's own sends, the origin and result. It never shows SNR or RSSI (D19) and
// never adds a sender's name beyond the row label, so the viewer rules keep holding (MON-AX-14).
func eventDetails(words i18n.Words, label string, ev kam.Event, roomName func(id string) string) []detailField {
	when := words.Text("Received")
	dir := "RX"
	if ev.Kind == kam.KindTX {
		when = words.Text("Sent")
		dir = "TX"
	}
	d := []detailField{
		{words.Text("Source / destination"), label},
		{words.Text("Event number"), fmt.Sprintf("%d", ev.Seq)},
		// The non-breaking space keeps date and time together in the three-column detail.
		{when, strings.ReplaceAll(ev.At.Local().Format("2006-01-02 15:04:05"), " ", "\u00a0")},
		{words.Text("Direction"), dir},
		{words.Text("Type"), orDash(ev.PayloadType)},
		{words.Text("Packet length"), bytesDetail(words, ev.Len)},
		{words.Text("Route"), routeText(words, ev)},
	}
	if ev.AirtimeMS != nil {
		d = append(d, detailField{words.Text("Est. airtime"), fmt.Sprintf("%s ms", thousands(*ev.AirtimeMS))})
	}
	d = append(d, detailField{words.Text("Repeat"), yesNo(words, ev.Duplicate)})
	if ev.Channel != "" {
		d = append(d, detailField{words.Text("Channel"), ev.Channel})
	}
	if ev.Kind == kam.KindTX {
		d = append(d, detailField{words.Text("Send result"), sendResult(words, ev.OK)})
		if ev.Origin != "" {
			d = append(d, detailField{words.Text("Send origin"), originDetail(words, ev.Origin)})
		}
	}
	if ev.PayloadType == "ADVERT" && ev.AdvertRole != "" {
		d = append(d, detailField{words.Text("Advert role"), ev.AdvertRole})
	}
	if ev.DestHash != "" {
		d = append(d, detailField{words.Text("Destination hash"), ev.DestHash})
	}
	if ev.Room != "" {
		d = append(d, detailField{words.Text("Room"), roomDetail(ev.Room, roomName)})
	}
	return d
}

// bytesDetail says "87 bytes", or a dash when the event carries no length: zero is never used to
// mean unknown (MON-TR-8).
func bytesDetail(words i18n.Words, n int) string {
	if n == 0 {
		return "—"
	}
	return fmt.Sprintf(words.Text("%d bytes"), n)
}

func yesNo(words i18n.Words, b bool) string {
	if b {
		return words.Text("Yes")
	}
	return words.Text("No")
}

// sendResult reads the tx `ok` flag the way the contract defines it (docs/kam-api §6.2): the modem
// reported TxDone, the send failed, or the writer gave up before the modem answered.
func sendResult(words i18n.Words, ok *bool) string {
	switch {
	case ok == nil:
		return words.Text("Abandoned")
	case *ok:
		return words.Text("Sent")
	default:
		return words.Text("Failed")
	}
}

// originDetail is who made KAM send: `automation`, `room`, `advert` or `other`. Unknown values
// carry as they are, like every other protocol value.
func originDetail(words i18n.Words, origin string) string {
	switch origin {
	case "automation":
		return words.Text("Automation")
	case "room":
		return words.Text("Room")
	case "advert":
		return words.Text("Advert")
	case "other":
		return words.Text("Other")
	default:
		return origin
	}
}

// roomDetail resolves the room id against the room snapshot, like the row label does; an unknown
// id carries as it is (Traffic.md §3.1).
func roomDetail(id string, roomName func(id string) string) string {
	if roomName != nil && roomName(id) != "" {
		return roomName(id)
	}
	return id
}

func typeClass(payload string) string {
	switch payload {
	case "ADVERT":
		return "advert"
	case "ACK":
		return "ack"
	}
	return ""
}

func countTypes(events []kam.Event) map[string]int {
	out := map[string]int{}
	for _, ev := range events {
		out[ev.PayloadType]++
	}
	return out
}

// typeCounts orders per type, count first, name second.
func typeCounts(types map[string]int, total int) []typeCount {
	type pair struct {
		name  string
		count int
	}
	list := make([]pair, 0, len(types))
	for n, c := range types {
		list = append(list, pair{n, c})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].count != list[j].count {
			return list[i].count > list[j].count
		}
		return list[i].name < list[j].name
	})
	out := make([]typeCount, 0, len(list))
	for _, p := range list {
		out = append(out, typeCount{
			Name: p.name, Count: thousands(p.count),
			Percent: fmt.Sprintf("%.0f%%", float64(p.count)/float64(max(total, 1))*100),
		})
	}
	return out
}

// typeOptions is every packet type the store holds — the select stays complete across filters.
func typeOptions(events []kam.Event) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(seen))
	for _, ev := range events {
		if ev.Kind != kam.KindRX && ev.Kind != kam.KindTX {
			continue
		}
		if !seen[ev.PayloadType] {
			seen[ev.PayloadType] = true
			out = append(out, ev.PayloadType)
		}
	}
	sort.Strings(out)
	return out
}

// trafficFilter is the AND of the four filter controls (MON-TR-5). The text matches the rendered
// source / destination text only, so a viewer cannot find a hidden sender by searching (§6).
type trafficFilter struct {
	text, typ, dir string
	hide           bool
}

func trafficFilterFrom(q url.Values) trafficFilter {
	f := trafficFilter{
		text: strings.TrimSpace(q.Get("text")),
		typ:  q.Get("type"),
		dir:  q.Get("dir"),
		hide: q.Get("hide") != "",
	}
	if f.dir != "rx" && f.dir != "tx" {
		f.dir = ""
	}
	return f
}

func (f trafficFilter) matches(ev kam.Event, label string) bool {
	if f.hide && ev.Duplicate {
		return false
	}
	if f.typ != "" && ev.PayloadType != f.typ {
		return false
	}
	switch {
	case f.dir == "rx" && ev.Kind != kam.KindRX:
		return false
	case f.dir == "tx" && ev.Kind != kam.KindTX:
		return false
	}
	if f.text != "" && !strings.Contains(strings.ToLower(label), strings.ToLower(f.text)) {
		return false
	}
	return true
}

// query encodes the filter state for the URL (MON-TR-6), without the paging position.
func (f trafficFilter) query() string {
	q := f.values()
	return q.Encode()
}

func (f trafficFilter) querySkip(skip int) string {
	q := f.values()
	if skip > 0 {
		q.Set("skip", fmt.Sprintf("%d", skip))
	}
	return q.Encode()
}

func (f trafficFilter) values() url.Values {
	q := url.Values{}
	if f.text != "" {
		q.Set("text", f.text)
	}
	if f.typ != "" {
		q.Set("type", f.typ)
	}
	if f.dir != "" {
		q.Set("dir", f.dir)
	}
	if f.hide {
		q.Set("hide", "1")
	}
	return q
}

func skipFrom(q url.Values) int {
	v := q.Get("skip")
	if v == "" || len(v) > 6 {
		return 0
	}
	n := 0
	for _, r := range v {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	if n < 0 {
		n = 0
	}
	return n
}

// trafficPage renders the full page.
func (s *Server) trafficPage(w http.ResponseWriter, r *http.Request) {
	words := s.words(r)
	data := s.trafficView(words, principalOf(r).Role, r.URL.Query())
	s.render(w, r, http.StatusOK, "traffic", s.pageFor(r, words, "traffic", words.Text("Traffic"), words.Text("Every packet the radio hears or sends"), data))
}

// trafficPartial is what htmx polls every two seconds and what a filter change or a
// "Show 100 more" click replaces (MON-TR-3).
func (s *Server) trafficPartial(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("HX-Request") == "" {
		// A shared plain link with the filter query goes to the full page (MON-TR-6).
		q := ""
		if r.URL.RawQuery != "" {
			q = "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, "/traffic"+q, http.StatusSeeOther)
		return
	}
	words := s.words(r)
	data := s.trafficView(words, principalOf(r).Role, r.URL.Query())
	var buf bytes.Buffer
	t := s.templateFor(r, "traffic")
	parts := append([]partial{{"traffic-live", data}, {"stalebar", s.staleBar(words)}}, s.sideParts(r, words)...)
	for _, part := range parts {
		if err := t.ExecuteTemplate(&buf, part.name, part.data); err != nil {
			http.Error(w, "Template error.", http.StatusInternalServerError)
			return
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = buf.WriteTo(w)
}

// csvPage exports every matching row the store holds, not only the visible ones (MON-TR-10).
func (s *Server) csvPage(w http.ResponseWriter, r *http.Request) {
	role := principalOf(r).Role
	allow := s.viewableChannels()
	f := trafficFilterFrom(r.URL.Query())
	matches := s.trafficMatches(i18n.For("en"), role, allow, f)

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"kammon-traffic-%s.csv\"", s.now().UTC().Format("20060102T150405")))
	w.Header().Set("Cache-Control", "no-store")

	cw := csv.NewWriter(w)
	words := i18n.For("en") // the export stays English whatever the visitor's language (MON-L10n-6)
	_ = cw.Write([]string{"Time", "Direction", "Type", "Source / destination", "Route", "Est. airtime (ms)", "Repeat"})
	for _, ev := range matches {
		row := s.trafficRowFor(words, role, allow, ev)
		at, _ := ev.At.MarshalText()
		airtime := ""
		if ev.AirtimeMS != nil {
			airtime = fmt.Sprintf("%d", *ev.AirtimeMS)
		}
		repeat := ""
		if row.Repeat {
			repeat = "repeat"
		}
		_ = cw.Write([]string{string(at), row.Dir, csvGuard(row.Type), csvGuard(row.Label), csvGuard(routeText(words, ev)), csvGuard(airtime), csvGuard(repeat)})
	}
	cw.Flush()
}

// csvGuard prefixes a leading apostrophe to any value a spreadsheet would treat as a formula
// (MON-TR-11), because names come from the radio.
func csvGuard(v string) string {
	if v != "" {
		switch v[0] {
		case '=', '+', '-', '@':
			return "'" + v
		}
	}
	return v
}

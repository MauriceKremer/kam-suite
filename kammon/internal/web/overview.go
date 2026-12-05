package web

import (
	"fmt"
	"time"

	"kammon.bytecoder.nl/internal/config"
	"kammon.bytecoder.nl/internal/i18n"
	"kammon.bytecoder.nl/internal/kam"
	"kammon.bytecoder.nl/internal/store"
	"kammon.bytecoder.nl/internal/view"
)

type rangeOption struct {
	Key, Label string
	Dur        time.Duration
}

var ranges = []rangeOption{
	{"15m", "15m", 15 * time.Minute},
	{"1h", "1h", time.Hour},
	{"24h", "24h", 24 * time.Hour},
}

func pickRange(key string) rangeOption {
	for _, r := range ranges {
		if r.Key == key {
			return r
		}
	}
	return ranges[1]
}

type rangeLink struct {
	Key, Label string
	Active     bool
}

type metric struct {
	Label, Value, Unit, Caption string
	Warn                        bool
}

type classRow struct{ Key, Name, Count, Percent string }

type packetRow struct{ Time, Type, TypeClass, Label string }

type roomRow struct {
	Name, Activity string
	Remembered     int
	Posts          string
	Clients        []view.ClientRow
}

type automationData struct {
	Line, Queue, LastRun, Note, Age string
}

// axisTick is one percent label the template lays over the chart's gutter: Top is its height over
// the chart as a percent, so the label rides its grid line at every window width.
type axisTick struct {
	Label string
	Top   string
	Base  bool
}

type overviewData struct {
	Range, RangeLabel string
	Ranges            []rangeLink
	Metrics           []metric
	Chart             chartMarkup
	ChartAlt          string
	YTicks            []axisTick
	SlotText          string
	Labels            []string
	Marks             []string
	Classes           []classRow
	Recent            []packetRow
	Rooms             []roomRow
	RoomsNote         string
	RoomsAge          string
	EventsAge         string
	ClientsNote       string
	Automation        automationData
}

// overview builds the Overview from the store alone (MON-OV-1).
func (s *Server) overview(role config.Role, lang string, rangeKey string) overviewData {
	now := s.now()
	opt := pickRange(rangeKey)
	w := s.store.Window(now, opt.Dur)
	hour := s.store.Window(now, time.Hour)
	status, _ := s.store.Status()
	haveStatus := status.Epoch != ""

	// The event stream answers separately from the status and room jobs (MON-DS-13): say its age
	// instead of letting the metrics, chart and recent table look current while they are not.
	chart, axisTop := chartSVG(w)
	var ticks []axisTick
	for v := 0.0; v <= axisTop; v += 10 {
		ticks = append(ticks, axisTick{
			Label: fmt.Sprintf("%.0f%%", v),
			Top:   fmt.Sprintf("%.2f%%", 100*(1-v/axisTop)),
			Base:  v == 0,
		})
	}
	data := overviewData{
		Range: opt.Key, RangeLabel: opt.Label, Chart: chart, YTicks: ticks,
		SlotText: fmt.Sprintf(i18n.Lookup(lang, "%d bars of %s"), len(w.Slots), slotWidthText(lang, w.SlotWidth)),
		ChartAlt: fmt.Sprintf(i18n.Lookup(lang, "Observed packet airtime over the last %s: average %.1f%%, busiest bar %.1f%%. Healthy under 10%%, busy 10 to 20%%, congested over 20%%, hold-back line at 25%%. %d marks."), opt.Label, w.AirtimePercent, w.PeakPercent, len(w.Marks)),
	}
	if evF, evAt := s.store.SnapshotFreshness("events", now); evF != store.Fresh && !evAt.IsZero() {
		switch evF {
		case store.Stale:
			data.EventsAge = fmt.Sprintf(i18n.Lookup(lang, "Packets from %s · KAM slow to answer."), evAt.Local().Format("15:04:05"))
		default:
			data.EventsAge = fmt.Sprintf(i18n.Lookup(lang, "Packets from %s · KAM not answering."), evAt.Local().Format("15:04:05"))
		}
	}
	for _, r := range ranges {
		data.Ranges = append(data.Ranges, rangeLink{Key: r.Key, Label: r.Label, Active: r.Key == opt.Key})
	}
	for i := 0; i <= 4; i++ {
		layout := "15:04"
		if opt.Dur > 24*time.Hour-time.Second {
			layout = "02 15:04"
		}
		data.Labels = append(data.Labels, w.From.Add(time.Duration(i)*opt.Dur/4).Local().Format(layout))
	}
	for _, m := range s.store.Marks() {
		if m.At.Before(w.From) {
			continue
		}
		switch m.Kind {
		case "restart":
			data.Marks = append(data.Marks, fmt.Sprintf(i18n.Lookup(lang, "KAM restarted at %s."), m.At.Local().Format("15:04")))
		case "gap":
			data.Marks = append(data.Marks, fmt.Sprintf(i18n.Lookup(lang, "Some events were missed at %s."), m.At.Local().Format("15:04")))
		}
	}

	data.Metrics = []metric{
		{Label: i18n.Lookup(lang, "Observed packet airtime"), Value: fmt.Sprintf("%.1f", w.AirtimePercent), Unit: "%", Caption: airtimeCaption(lang, w)},
		dutyMetric(lang, status, haveStatus),
		{Label: i18n.Lookup(lang, "Packets observed"), Value: thousands(w.RX + w.TX), Caption: fmt.Sprintf(i18n.Lookup(lang, "%s RX / %s TX · %s repeats"), thousands(w.RX), thousands(w.TX), thousands(w.Repeats))},
		postsMetric(lang, hour.Posts, s.store, status, haveStatus),
	}
	if haveStatus && status.Rooms.Enabled && s.store.RoomEventsSeen() {
		data.Metrics[3].Unit = fmt.Sprintf(i18n.Lookup(lang, "/ %d rooms"), status.Rooms.Count)
	}

	var total int
	for _, n := range w.Count {
		total += n
	}
	for _, c := range []store.Class{store.ClassGroupText, store.ClassAdvert, store.ClassRoom, store.ClassOther} {
		pct := 0.0
		if total > 0 {
			pct = float64(w.Count[c]) / float64(total) * 100
		}
		data.Classes = append(data.Classes, classRow{Key: c.Key(), Name: className(lang, c), Count: thousands(w.Count[c]), Percent: fmt.Sprintf("%.0f%%", pct)})
	}

	allow := s.viewableChannels()
	for _, ev := range s.store.Recent(120) {
		if len(data.Recent) == 6 {
			break
		}
		if ev.Kind != kam.KindRX && ev.Kind != kam.KindTX {
			continue
		}
		data.Recent = append(data.Recent, s.packetRowFor(lang, role, allow, view.VisibleEvent(role, allow, ev)))
	}

	rooms, clients := s.store.Rooms()
	// The activity indicator is computed from KAM's clock (MON-RM-4); fall back to the local one.
	kamNow := now
	if haveStatus && !status.Now.IsZero() {
		kamNow = status.Now
	}
	_, roomsAt := s.store.SnapshotFreshness("rooms", now)
	for _, room := range rooms {
		if !room.Enabled {
			continue
		}
		activity := i18n.Lookup(lang, "No activity recorded")
		if room.LastActivityAt != nil {
			activity = fmt.Sprintf(i18n.Lookup(lang, "Last activity %s"), ago(lang, now.Sub(*room.LastActivityAt)))
		}
		posts := ""
		if s.store.RoomEventsSeen() {
			posts = fmt.Sprintf(i18n.Lookup(lang, "%s posts last hour"), thousands(hour.PostsByRoom[room.Name]+hour.PostsByRoom[room.ID]))
		}
		data.Rooms = append(data.Rooms, roomRow{
			Name: room.Name, Activity: activity, Remembered: room.ClientsRemembered,
			Posts: posts,
			// Admin only: the two newest clients with the activity indicator (MON-OV-9).
			Clients: view.RecentClients(lang, role, clients[room.ID], kamNow),
		})
	}
	switch {
	case s.store.NotServed("rooms", now):
		data.RoomsNote = i18n.Lookup(lang, "Needs a newer KAM.")
	case haveStatus && !status.Rooms.Enabled:
		data.RoomsNote = i18n.Lookup(lang, "Rooms are not enabled.")
	default:
		data.RoomsNote = i18n.Lookup(lang, "No rooms yet.")
	}
	// Keep the room snapshot visible as old instead of letting the reader assume it is current.
	if roomsF, _ := s.store.SnapshotFreshness("rooms", now); roomsF != store.Fresh {
		switch roomsF {
		case store.Stale:
			data.RoomsAge = fmt.Sprintf(i18n.Lookup(lang, "Rooms from %s · KAM slow to answer."), roomsAt.Local().Format("15:04:05"))
		default:
			data.RoomsAge = fmt.Sprintf(i18n.Lookup(lang, "Rooms from %s · KAM not answering."), roomsAt.Local().Format("15:04:05"))
		}
	}
	if len(data.Rooms) > 0 && role != config.RoleAdmin {
		data.ClientsNote = i18n.Lookup(lang, "Client activity and posts are visible to the administrator.")
	}
	st := status.Automation
	statusFresh, statusAtTS := s.store.SnapshotFreshness("status", now)
	switch {
	case !haveStatus:
		data.Automation.Note = i18n.Lookup(lang, "Waiting for KAM.")
	case !st.Enabled:
		data.Automation.Note = i18n.Lookup(lang, "Automation is off.")
	default:
		data.Automation.Line = fmt.Sprintf(i18n.Lookup(lang, "%s scripts ready"), thousands(st.ScriptsEnabled))
		data.Automation.Queue = fmt.Sprintf(i18n.Lookup(lang, "Queue depth %s · dropped %s"), thousands(st.QueueDepth), thousands(int(st.EventsDropped)))
		// The time of the last run comes from GET /scripts (MON-OV-10); until KAM ships it (phase 5)
		// the block shows only the counts.
		if statusFresh != store.Fresh {
			data.Automation.Age = fmt.Sprintf(i18n.Lookup(lang, "Counts from %s."), statusAtTS.Local().Format("15:04:05"))
		}
	}
	return data
}

// airtimeCaption keeps the “Received + transmitted packets” line and says when measurements are
// missing (MON-DS: unknown airtime is not silence on the channel).
func airtimeCaption(lang string, w store.Window) string {
	caption := i18n.Lookup(lang, "Received + transmitted packets")
	if w.AirtimeUnknown > 0 {
		caption += fmt.Sprintf(i18n.Lookup(lang, " · %s without measured airtime, so the percentage is too low"), thousands(w.AirtimeUnknown))
	}
	return caption
}

// postsMetric shows “—” while the KAM sends no room-post events: a measured zero would claim the
// rooms were silent, which the store cannot prove (MON-OV-8, KAM phase 1 has only rx and tx).
func postsMetric(lang string, posts int, st *store.Store, status kam.Status, haveStatus bool) metric {
	if !st.RoomEventsSeen() {
		return metric{Label: i18n.Lookup(lang, "Room posts · last hour"), Value: "—", Caption: i18n.Lookup(lang, "Unavailable: this KAM sends no room-post events yet")}
	}
	return metric{Label: i18n.Lookup(lang, "Room posts · last hour"), Value: thousands(posts), Caption: i18n.Lookup(lang, "Accepted posts, all rooms")}
}

// Room display names come from the room snapshot; the store, not view, holds it.
func (s *Server) roomNames() func(id string) string {
	rooms, _ := s.store.Rooms()
	names := make(map[string]string, len(rooms))
	for _, room := range rooms {
		names[room.ID] = room.Name
		names[room.Name] = room.Name // events may carry either the id or the name
	}
	return func(id string) string { return names[id] }
}

func (s *Server) packetRowFor(lang string, role config.Role, allow []string, ev kam.Event) packetRow {
	row := packetRow{
		Time:  ev.At.Local().Format("15:04:05"),
		Type:  ev.PayloadType,
		Label: view.PacketLabel(lang, role, allow, ev, s.roomNames()),
	}
	switch ev.PayloadType {
	case "ADVERT":
		row.TypeClass = "advert"
	case "ACK":
		row.TypeClass = "ack"
	}
	if ev.Duplicate {
		row.Label += i18n.Lookup(lang, " (repeat)")
	}
	if ev.Kind == kam.KindTX {
		row.Type = "TX " + row.Type
	}
	return row
}

func dutyMetric(lang string, st kam.Status, have bool) metric {
	m := metric{Label: i18n.Lookup(lang, "Node TX duty cycle"), Value: "—", Caption: i18n.Lookup(lang, "Waiting for KAM")}
	if !have || st.DutyCycle.WindowS == 0 {
		return m
	}
	used := float64(st.DutyCycle.UsedMS) / float64(st.DutyCycle.WindowS*1000) * 100
	limit := st.DutyCycle.ConfiguredPercent
	m.Value, m.Unit = fmt.Sprintf("%.1f", used), "%"
	switch {
	case limit <= 0:
		m.Caption = i18n.Lookup(lang, "No limit configured")
	case used > limit:
		m.Caption, m.Warn = fmt.Sprintf(i18n.Lookup(lang, "Above the %.1f%% limit"), limit), true
	case used >= 0.8*limit:
		m.Caption, m.Warn = fmt.Sprintf(i18n.Lookup(lang, "Close to the %.1f%% limit"), limit), true
	default:
		m.Caption = fmt.Sprintf(i18n.Lookup(lang, "Within limit · %.1f%% configured"), limit)
	}
	return m
}

func slotWidthText(lang string, d time.Duration) string {
	return countIn(lang, int(d/time.Minute), "1 minute", "%d minutes")
}

// className names a packet class (store.Class) in the request's language. The words are
// literals, one per class, because a lookup built from c.String() could never be translated.
func className(lang string, c store.Class) string {
	switch c {
	case store.ClassGroupText:
		return i18n.Lookup(lang, "Group text")
	case store.ClassAdvert:
		return i18n.Lookup(lang, "Adverts")
	case store.ClassRoom:
		return i18n.Lookup(lang, "Room traffic")
	default:
		return i18n.Lookup(lang, "Other")
	}
}

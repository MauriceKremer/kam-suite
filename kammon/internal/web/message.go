package web

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strings"

	"kammon.bytecoder.nl/internal/audit"
	"kammon.bytecoder.nl/internal/auth"
	"kammon.bytecoder.nl/internal/i18n"
	"kammon.bytecoder.nl/internal/kam"
	"kammon.bytecoder.nl/internal/store"
	"kammon.bytecoder.nl/internal/view"
)

// messageNode is one node on the message's path: the sender, a located relay,
// an unlocated relay, or the base node (KAM at location in kammon.yml).
type messageNode struct {
	Number   int
	Name     string
	Located  bool
	Base     bool
	Position string
	lat      float64
	lon      float64
}

// messageLeg is the measured hop between two consecutive located nodes.
// Hops counts the radio hops that leg covers, so an unlocated relay in
// between raises it above 1 (MON-MS-15).
type messageLeg struct {
	From, To, Distance, Direction string
	Hops                          int
}

type messageView struct {
	NotFound, Loading               bool
	Channel, Sender, Body, Received string
	ShareLink, Note, MapNote        string
	Code, LiveURL                   string
	Hops                            int
	HopsText                        string
	HasMap                          bool
	SenderNoPosition                bool // the line starts after the sender (MON-MS-14)
	GeoJSON                         string
	Nodes                           []messageNode
	Legs                            []messageLeg
	viewable                        bool // KAM's flag for the message (API-CH-5); never rendered
}

// isShareCode reports whether code has the shape of a share code: a base64url
// token of eight bytes (eleven characters). Arbitrary paths are not accepted.
func isShareCode(code string) bool {
	if len(code) != 11 {
		return false
	}
	decoded, err := base64.RawURLEncoding.DecodeString(code)
	return err == nil && len(decoded) == 8
}

// messageSummaryPage serves GET /{code}: one message and the route it took.
func (s *Server) messageSummaryPage(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	lang := s.resolveLang(r)
	if !isShareCode(code) {
		s.render(w, r, http.StatusNotFound, "message", s.pageFor(r, "", i18n.Lookup(lang, "Message"), i18n.Lookup(lang, "One message and the route it took"), messageView{
			NotFound: true,
			Note:     i18n.Lookup(lang, "This link is not a valid message link."),
		}))
		return
	}
	data := s.messageSummary(lang, code)
	// A summary page shows message text, so it follows the message's own viewable
	// flag from KAM, as the Channels page does (MON-MS-8, API-CH-5). The channel is only known
	// once the message is resolved; until then the page shows a loading note.
	if data.Channel != "" && !view.CanReadMessage(principalOf(r).Role, data.viewable) {
		http.Error(w, "Not found.", http.StatusNotFound)
		return
	}
	status := http.StatusOK
	if data.NotFound {
		status = http.StatusNotFound
	}
	s.render(w, r, status, "message", s.pageFor(r, "", i18n.Lookup(lang, "Message"), i18n.Lookup(lang, "One message and the route it took"), data))
	// After the response, so the trail's sync does not sit in front of the first byte.
	s.auditMessageView(r, data)
}

// messagePartial re-renders the summary while the first on-demand read is in
// flight, so a deep link fills in without a manual reload.
func (s *Server) messagePartial(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	if !isShareCode(code) {
		http.Error(w, "Not found.", http.StatusNotFound)
		return
	}
	data := s.messageSummary(s.resolveLang(r), code)
	if data.Channel != "" && !view.CanReadMessage(principalOf(r).Role, data.viewable) {
		http.Error(w, "Not found.", http.StatusNotFound)
		return
	}
	s.execute(w, http.StatusOK, s.templateFor(r, "message"), "message-live", data)
	s.auditMessageView(r, data)
}

func (s *Server) messageSummary(lang, code string) messageView {
	v := messageView{Code: code, ShareLink: s.shareLink(code)}
	page, _, exists, fresh := s.store.RequestText(store.TextRequest{Kind: "message_code", Code: code}, s.now())
	switch {
	case !exists:
		v.Loading = true
		v.Note = i18n.Lookup(lang, "Loading the message from KAM.")
		v.LiveURL = "/ui/message?code=" + url.QueryEscape(code)
		return v
	case len(page.Messages) == 0:
		v.NotFound = true
		v.Note = i18n.Lookup(lang, "This message is no longer stored. It may have been pruned by retention.")
		return v
	}
	v.Channel = page.Channel
	msg := page.Messages[0]
	v.viewable = msg.Viewable
	if msg.Sender != nil && *msg.Sender != "" {
		v.Sender = *msg.Sender
	} else {
		v.Sender = i18n.Lookup(lang, "Unknown sender")
	}
	if msg.Body != nil {
		v.Body = *msg.Body
	}
	v.Received = msg.ReceivedAt.Local().Format("2006-01-02 15:04:05")
	v.Hops = msg.HopCount
	v.HopsText = countIn(lang, v.Hops, "1 hop", "%d hops")
	if !fresh {
		v.Note = i18n.Lookup(lang, "Showing a cached copy; it may be out of date.")
	}
	adverts, _, _ := s.store.Adverts()
	v.Nodes = s.messageRoute(lang, msg, adverts)
	v.Legs = messageLegs(v.Nodes)
	v.GeoJSON = messageGeoJSON(v.Nodes)
	locatedPoints := 0
	for _, node := range v.Nodes {
		if node.Located {
			locatedPoints++
		}
	}
	v.HasMap = locatedPoints >= 2
	v.SenderNoPosition = v.HasMap && len(v.Nodes) > 0 && !v.Nodes[0].Located
	if v.HasMap {
		v.MapNote = i18n.Lookup(lang, "The line follows the sender's key prefix and the message's hop hashes through nodes that advertised a position to your node. Hashes can collide, so the path is probable, not proven.")
	} else {
		v.MapNote = i18n.Lookup(lang, "Not enough positioned nodes to draw a route. Nodes that advertised no position are listed below and skipped for distance and direction.")
	}
	return v
}

// auditMessageView records one visit at the moment the page shows the message: the full page,
// or the single partial that delivers it after a cold start (MON-AT-30). The loading state, a
// message that is no longer stored and a refused message record nothing, and no message text,
// sender or share link enters the record (MON-AT-6).
func (s *Server) auditMessageView(r *http.Request, data messageView) {
	if data.Loading || data.NotFound || data.Channel == "" {
		return
	}
	p := principalOf(r)
	s.auditAppend(s.resolveLang(r), audit.Record{
		At: s.now(), Actor: p.User.Name, Role: string(p.Role), Action: "message.view",
		Target:  &audit.Target{Type: "message", ID: data.Code, Name: data.Channel},
		Outcome: audit.OK, Detail: data.Channel, Remote: auth.RemoteHost(r),
	})
}

func (s *Server) shareLink(code string) string {
	if s.cfg.HostAddress == "" {
		return ""
	}
	return s.cfg.HostAddress + "/" + code
}

func (s *Server) homePoint() *mapPoint {
	if s.cfg.Location == nil || s.cfg.Location.Latitude == nil || s.cfg.Location.Longitude == nil {
		return nil
	}
	return &mapPoint{lat: *s.cfg.Location.Latitude, lon: *s.cfg.Location.Longitude}
}

// messageRoute resolves the message's path to nodes: the sender first, then
// the hop stations in path order, then the base node. The sender is matched by
// the payload's key prefix exactly like a hop hash (D67/D71); the message's
// own stated name wins over the matched advert's nickname, which supplies only
// a position (MON-MS-4). A hash with no located match stays an unlocated row
// and is never guessed onto the map (MON-MS-6, D59/D64).
func (s *Server) messageRoute(lang string, msg kam.ChannelMessage, adverts []kam.Advert) []messageNode {
	type located struct {
		lat, lon float64
		name     string
		key      string
	}
	locatedNodes := make([]located, 0, len(adverts))
	for _, advert := range adverts {
		if !advert.HasLocation || advert.Latitude == nil || advert.Longitude == nil {
			continue
		}
		if math.Abs(*advert.Latitude) <= noFixDegrees && math.Abs(*advert.Longitude) <= noFixDegrees {
			continue // a missing GPS fix, not a place (D43, D48)
		}
		locatedNodes = append(locatedNodes, located{lat: *advert.Latitude, lon: *advert.Longitude, name: advertName(lang, advert), key: strings.ToLower(advert.PublicKey)})
	}
	// match resolves a hash prefix to a located node, newest heard first;
	// nil when the hash is empty or matches nothing.
	match := func(hash string) *located {
		hash = strings.ToLower(strings.TrimSpace(hash))
		if hash == "" {
			return nil
		}
		for i := range locatedNodes {
			if strings.HasPrefix(locatedNodes[i].key, hash) {
				return &locatedNodes[i] // one-byte hashes collide; the first (newest heard) match stands in
			}
		}
		return nil
	}
	atLocation := func(name string, hit *located) messageNode {
		if hit == nil {
			return messageNode{Name: name}
		}
		return messageNode{Name: name, Located: true, Position: fmt.Sprintf("%.5f, %.5f", hit.lat, hit.lon), lat: hit.lat, lon: hit.lon}
	}
	sender := i18n.Lookup(lang, "Unknown sender")
	if msg.Sender != nil && *msg.Sender != "" {
		sender = *msg.Sender
	}
	nodes := make([]messageNode, 0, len(msg.HopStations)+2)
	if hit := match(msg.SenderHash); hit != nil {
		nodes = append(nodes, atLocation(sender, hit))
		// A first hop that resolves to the sender's own node is not a hop:
		// a node can repeat its own message.
		if len(msg.HopStations) > 0 {
			if first := match(msg.HopStations[0]); first != nil && first.key == hit.key {
				msg.HopStations = msg.HopStations[1:]
			}
		}
	} else {
		nodes = append(nodes, messageNode{Name: sender})
	}
	for _, hop := range msg.HopStations {
		if hit := match(hop); hit != nil {
			nodes = append(nodes, atLocation(hit.name, hit))
			continue
		}
		hop = strings.ToLower(strings.TrimSpace(hop))
		name := i18n.Lookup(lang, "Relay")
		if hop != "" {
			name = fmt.Sprintf(i18n.Lookup(lang, "Relay %s"), hop)
		}
		nodes = append(nodes, messageNode{Name: name})
	}
	if home := s.homePoint(); home != nil {
		nodes = append(nodes, messageNode{Name: i18n.Lookup(lang, "Your node (KAM)"), Located: true, Base: true, Position: fmt.Sprintf("%.5f, %.5f", home.lat, home.lon), lat: home.lat, lon: home.lon})
	}
	for i := range nodes {
		nodes[i].Number = i + 1
	}
	return nodes
}

// messageLegs measures direction and distance only between consecutive nodes
// that have a position, so an unlocated relay is skipped, never estimated.
func messageLegs(nodes []messageNode) []messageLeg {
	legs := make([]messageLeg, 0, len(nodes))
	prev := -1
	for i := range nodes {
		if !nodes[i].Located {
			continue
		}
		if prev >= 0 {
			a, b := nodes[prev], nodes[i]
			distance := haversineKm(a.lat, a.lon, b.lat, b.lon)
			bearing := bearingDeg(a.lat, a.lon, b.lat, b.lon)
			legs = append(legs, messageLeg{From: a.Name, To: b.Name, Hops: i - prev, Distance: formatDistance(distance), Direction: formatBearing(bearing)})
		}
		prev = i
	}
	return legs
}

// messageGeoJSON marshals the route as one LineString through the located
// nodes in travel order plus one Point per located node, numbered like the
// nodes table; co-located nodes stay separate overlapping dots. It carries no
// radio text, so the map stays numbers-only (rule 5).
func messageGeoJSON(nodes []messageNode) string {
	var line [][2]float64
	// A gap is the straight segment that spans one or more unlocated relays: the
	// point halfway along it carries their count, the only text-free way to say
	// how many were skipped (MON-MS-13).
	type gap struct {
		lon, lat float64
		count    int
	}
	var gaps []gap
	prev := -1
	for i, node := range nodes {
		if !node.Located {
			continue
		}
		if prev >= 0 {
			if skipped := i - prev - 1; skipped > 0 {
				a, b := nodes[prev], node
				gaps = append(gaps, gap{lon: (a.lon + b.lon) / 2, lat: (a.lat + b.lat) / 2, count: skipped})
			}
		}
		prev = i
		line = append(line, [2]float64{node.lon, node.lat})
	}
	if len(line) < 2 {
		return ""
	}
	features := make([]any, 0, len(nodes)+1)
	features = append(features, map[string]any{
		"type":       "Feature",
		"geometry":   map[string]any{"type": "LineString", "coordinates": line},
		"properties": map[string]any{"kind": "route"},
	})
	for _, node := range nodes {
		if !node.Located {
			continue
		}
		features = append(features, map[string]any{
			"type":       "Feature",
			"geometry":   map[string]any{"type": "Point", "coordinates": []float64{node.lon, node.lat}},
			"properties": map[string]any{"kind": "node", "number": node.Number},
		})
	}
	for _, g := range gaps {
		features = append(features, map[string]any{
			"type":       "Feature",
			"geometry":   map[string]any{"type": "Point", "coordinates": []float64{g.lon, g.lat}},
			"properties": map[string]any{"kind": "gap", "count": g.count},
		})
	}
	raw, err := json.Marshal(map[string]any{"type": "FeatureCollection", "features": features})
	if err != nil {
		return ""
	}
	return string(raw)
}
func haversineKm(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadiusKm = 6371.0088
	dLat := radians(lat2 - lat1)
	dLon := radians(lon2 - lon1)
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(radians(lat1))*math.Cos(radians(lat2))*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * earthRadiusKm * math.Asin(math.Sqrt(a))
}

// bearingDeg is the initial bearing from the first point to the second, 0-360.
func bearingDeg(lat1, lon1, lat2, lon2 float64) float64 {
	dLon := radians(lon2 - lon1)
	y := math.Sin(dLon) * math.Cos(radians(lat2))
	x := math.Cos(radians(lat1))*math.Sin(radians(lat2)) - math.Sin(radians(lat1))*math.Cos(radians(lat2))*math.Cos(dLon)
	return math.Mod(math.Atan2(y, x)*180/math.Pi+360, 360)
}

func radians(degrees float64) float64 { return degrees * math.Pi / 180 }

func formatDistance(km float64) string {
	if km < 1 {
		return fmt.Sprintf("%.0f m", km*1000)
	}
	return fmt.Sprintf("%.1f km", km)
}

func formatBearing(degrees float64) string {
	return fmt.Sprintf("%.0f° %s", degrees, compassPoint(degrees))
}

func compassPoint(degrees float64) string {
	points := []string{"N", "NE", "E", "SE", "S", "SW", "W", "NW"}
	idx := int(math.Round(numMod(degrees, 360)/45)) % 8
	return points[idx]
}

func numMod(value, modulus float64) float64 {
	m := math.Mod(value, modulus)
	if m < 0 {
		m += modulus
	}
	return m
}

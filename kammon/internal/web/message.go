package web

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strings"

	"kammon.bytecoder.nl/internal/kam"
	"kammon.bytecoder.nl/internal/store"
	"kammon.bytecoder.nl/internal/view"
)

// messageNode is one node on the message's path: a located relay, an unlocated
// relay, or the base node (KAM at location in kammon.yml).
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
type messageLeg struct {
	From, To, Distance, Direction string
}

type messageView struct {
	NotFound, Loading               bool
	Channel, Sender, Body, Received string
	ShareLink, Note, MapNote        string
	Code, LiveURL                   string
	Hops                            int
	HasMap                          bool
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
	if !isShareCode(code) {
		s.render(w, r, http.StatusNotFound, "message", s.pageFor(r, "", "Message", "One message and the route it took", messageView{
			NotFound: true,
			Note:     "This link is not a valid message link.",
		}))
		return
	}
	data := s.messageSummary(code)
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
	s.render(w, r, status, "message", s.pageFor(r, "", "Message", "One message and the route it took", data))
}

// messagePartial re-renders the summary while the first on-demand read is in
// flight, so a deep link fills in without a manual reload.
func (s *Server) messagePartial(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	if !isShareCode(code) {
		http.Error(w, "Not found.", http.StatusNotFound)
		return
	}
	data := s.messageSummary(code)
	if data.Channel != "" && !view.CanReadMessage(principalOf(r).Role, data.viewable) {
		http.Error(w, "Not found.", http.StatusNotFound)
		return
	}
	s.execute(w, http.StatusOK, s.pages["message"], "message-live", data)
}

func (s *Server) messageSummary(code string) messageView {
	v := messageView{Code: code, ShareLink: s.shareLink(code)}
	page, _, exists, fresh := s.store.RequestText(store.TextRequest{Kind: "message_code", Code: code}, s.now())
	switch {
	case !exists:
		v.Loading = true
		v.Note = "Loading the message from KAM."
		v.LiveURL = "/ui/message?code=" + url.QueryEscape(code)
		return v
	case len(page.Messages) == 0:
		v.NotFound = true
		v.Note = "This message is no longer stored. It may have been pruned by retention."
		return v
	}
	v.Channel = page.Channel
	msg := page.Messages[0]
	v.viewable = msg.Viewable
	if msg.Sender != nil && *msg.Sender != "" {
		v.Sender = *msg.Sender
	} else {
		v.Sender = "Unknown sender"
	}
	if msg.Body != nil {
		v.Body = *msg.Body
	}
	v.Received = msg.ReceivedAt.Local().Format("2006-01-02 15:04:05")
	v.Hops = msg.HopCount
	if !fresh {
		v.Note = "Showing a cached copy; it may be out of date."
	}
	adverts, _, _ := s.store.Adverts()
	v.Nodes = s.messageRoute(msg.HopStations, adverts)
	v.Legs = messageLegs(v.Nodes)
	points := routePoints(v.Nodes)
	v.GeoJSON = messageGeoJSON(points)
	v.HasMap = len(points) >= 2
	if v.HasMap {
		v.MapNote = "The line follows the message's hop hashes through nodes that advertised a position to your node. Hop hashes can collide, so the path is probable, not proven."
	} else {
		v.MapNote = "Not enough positioned nodes to draw a route. Nodes that advertised no position are listed below and skipped for distance and direction."
	}
	return v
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

// messageRoute resolves the message's hop stations to located nodes, in path
// order, then appends the base node. A hop with no located match is kept as an
// unlocated node, never guessed onto the map (MON-MS-6, D59/D64).
func (s *Server) messageRoute(hopStations []string, adverts []kam.Advert) []messageNode {
	type located struct {
		lat, lon float64
		name     string
		key      string
	}
	var locatedNodes []located
	for _, advert := range adverts {
		if !advert.HasLocation || advert.Latitude == nil || advert.Longitude == nil {
			continue
		}
		if math.Abs(*advert.Latitude) <= noFixDegrees && math.Abs(*advert.Longitude) <= noFixDegrees {
			continue // a missing GPS fix, not a place (D43, D48)
		}
		locatedNodes = append(locatedNodes, located{lat: *advert.Latitude, lon: *advert.Longitude, name: advertName(advert), key: strings.ToLower(advert.PublicKey)})
	}

	nodes := make([]messageNode, 0, len(hopStations)+1)
	for _, hop := range hopStations {
		hop = strings.ToLower(strings.TrimSpace(hop))
		matched := false
		if hop != "" {
			for _, candidate := range locatedNodes {
				if strings.HasPrefix(candidate.key, hop) {
					nodes = append(nodes, messageNode{Name: candidate.name, Located: true, Position: fmt.Sprintf("%.5f, %.5f", candidate.lat, candidate.lon), lat: candidate.lat, lon: candidate.lon})
					matched = true
					break // one-byte hashes collide; the first (newest heard) match stands in
				}
			}
		}
		if !matched {
			name := "Relay"
			if hop != "" {
				name = "Relay " + hop
			}
			nodes = append(nodes, messageNode{Name: name})
		}
	}
	if home := s.homePoint(); home != nil {
		nodes = append(nodes, messageNode{Name: "Your node (KAM)", Located: true, Base: true, Position: fmt.Sprintf("%.5f, %.5f", home.lat, home.lon), lat: home.lat, lon: home.lon})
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
			legs = append(legs, messageLeg{From: a.Name, To: b.Name, Distance: formatDistance(distance), Direction: formatBearing(bearing)})
		}
		prev = i
	}
	return legs
}

// routePoints returns the distinct [lon, lat] points of the located nodes, in
// travel order.
func routePoints(nodes []messageNode) [][2]float64 {
	points := make([][2]float64, 0, len(nodes))
	for _, node := range nodes {
		if !node.Located {
			continue
		}
		point := [2]float64{node.lon, node.lat}
		if len(points) == 0 || points[len(points)-1] != point {
			points = append(points, point)
		}
	}
	return points
}

// messageGeoJSON marshals the route as one LineString plus one Point per node.
// It carries no radio text, so the map stays numbers-only (rule 5).
func messageGeoJSON(points [][2]float64) string {
	if len(points) < 2 {
		return ""
	}
	features := make([]any, 0, len(points)+1)
	features = append(features, map[string]any{
		"type":       "Feature",
		"geometry":   map[string]any{"type": "LineString", "coordinates": points},
		"properties": map[string]any{"kind": "route"},
	})
	for i, point := range points {
		features = append(features, map[string]any{
			"type":       "Feature",
			"geometry":   map[string]any{"type": "Point", "coordinates": point},
			"properties": map[string]any{"kind": "node", "number": i + 1},
		})
	}
	raw, err := json.Marshal(map[string]any{"type": "FeatureCollection", "features": features})
	if err != nil {
		return ""
	}
	return string(raw)
}

// haversineKm is the great-circle distance between two points in kilometres.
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

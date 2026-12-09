package web

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"kammon.bytecoder.nl/internal/i18n"
	"kammon.bytecoder.nl/internal/kam"
	"kammon.bytecoder.nl/internal/view"
)

// advertMapNotes is what the map says about itself: the configured node, the reset label the
// client's button shows and the located dots by activity. The camera values ride the map
// container's data attributes; none of them is radio text.
type advertMapNotes struct {
	Reset                string
	Active, Silent       int // located dots, by activity
	Anchor               string
	CenterLat, CenterLon float64
	HasCenter            bool
	HomeLat, HomeLon     float64
	HasHome              bool
}

// mapPoint is a latitude and longitude, as adverts and kammon.yml give them.
type mapPoint struct{ lat, lon float64 }

// locatedNode is an advert that may be drawn: its advertised position and the table's last-heard
// class. Only these nodes become GeoJSON features; a node without a position or with a no-fix
// coordinate is counted, never guessed onto the map (MON-AD-6/7, D43, D48).
type locatedNode struct {
	lat, lon float64
	number   int
	fresh    string
	name     string
	key      string       // the advertised public key, for matching hop hashes
	hops     []string     // the stored advert's per-hop path hashes (API-AD-4)
	route    [][2]float64 // probable path [lon, lat]: sender, located hops, base (D59)
	// routeNodes lists the row numbers the probable path passes through: the sender and each located
	// hop. The client shows exactly these dots and hides the rest while the line is drawn (D59, D64).
	routeNodes []int
}

// The GeoJSON written to the page. Names ride as properties, never as markup: the client writes
// them to the DOM as text, so radio text still never reaches the chart exception (rule 5, D57).
type mapFeatureCollection struct {
	Type     string       `json:"type"`
	Features []mapFeature `json:"features"`
}

type mapFeature struct {
	Type       string        `json:"type"`
	ID         int           `json:"id"`
	Geometry   mapGeometry   `json:"geometry"`
	Properties mapProperties `json:"properties"`
}

type mapGeometry struct {
	Type        string     `json:"type"`
	Coordinates [2]float64 `json:"coordinates"` // longitude, latitude
}

type mapProperties struct {
	Number   int    `json:"number"`
	Activity string `json:"activity"`
	Name     string `json:"name"`
	// Route is the probable path the advert travelled, [lon, lat] points from the sender through
	// the located hop stations to the base. The client draws it as the line to base (D59).
	Route [][2]float64 `json:"route,omitempty"`
	// RouteNodes carries the row numbers of the sender and each located hop on that path, so the
	// client can show only the nodes on the line and hide every other dot (D59, D64).
	RouteNodes []int `json:"routeNodes,omitempty"`
}

// advertMap turns the located adverts into the page's GeoJSON and the words around it. The map
// opens on a 100 km radius around the configured node (the located nodes' centre without one, a
// whole-world view without either); MapLibre draws the Positron basemap and the client script keeps
// the camera (MON-AD-6, MON-AD-15, D57).
func (s *Server) advertMap(lang string, list []kam.Advert, nowKAM time.Time) (string, bool, advertMapNotes) {
	home := (*mapPoint)(nil)
	if s.cfg.Location != nil && s.cfg.Location.Latitude != nil && s.cfg.Location.Longitude != nil {
		home = &mapPoint{lat: *s.cfg.Location.Latitude, lon: *s.cfg.Location.Longitude}
	}

	var located []locatedNode
	for i, advert := range list {
		if advert.HasLocation && advert.Latitude != nil && advert.Longitude != nil {
			if math.Abs(*advert.Latitude) <= noFixDegrees && math.Abs(*advert.Longitude) <= noFixDegrees {
				continue // an advert without a fix, not a place (MON-AD-6, D43)
			}
			located = append(located, locatedNode{
				lat: *advert.Latitude, lon: *advert.Longitude, number: i + 1,
				fresh: view.Activity(lang, nowKAM, &advert.LastReceivedAt).Class,
				name:  advertName(lang, advert),
				key:   advert.PublicKey, hops: advert.HopStations,
			})
		}
		// No advertised position: kept in the table, never guessed onto the map (MON-AD-7, D48).
	}

	// Resolve each advert's hop path once every position is known, so a hop can match any located
	// node (D59).
	for i := range located {
		located[i].route, located[i].routeNodes = hopRoute(located[i], located, home)
	}

	notes := advertMapNotes{}
	notes.Active, notes.Silent = 0, 0
	for _, node := range located {
		if node.fresh == "stale" {
			notes.Silent++
		} else {
			notes.Active++
		}
	}

	// The opening view's centre: the configured node, else the located nodes' mean position, else
	// none, which the client draws as a whole-world view (MON-AD-15, D50).
	if home != nil {
		notes.HomeLat, notes.HomeLon, notes.HasHome = home.lat, home.lon, true
		notes.CenterLat, notes.CenterLon, notes.HasCenter = home.lat, home.lon, true
		notes.Anchor = fmt.Sprintf("home|%.5f|%.5f|%.0f", home.lat, home.lon, viewRadiusKm)
	} else if len(located) > 0 {
		var latSum, lonSum float64
		for _, node := range located {
			latSum += node.lat
			lonSum += node.lon
		}
		notes.CenterLat, notes.CenterLon = latSum/float64(len(located)), lonSum/float64(len(located))
		notes.HasCenter = true
		notes.Anchor = fmt.Sprintf("nodes|%.5f|%.5f|%.0f", notes.CenterLat, notes.CenterLon, viewRadiusKm)
	} else {
		notes.Anchor = fmt.Sprintf("world|0|0|%.0f", viewRadiusKm)
	}
	if len(located) == 0 {
		notes.Reset = i18n.Lookup(lang, "Reset view")
	} else if notes.HasHome {
		notes.Reset = fmt.Sprintf(i18n.Lookup(lang, "Reset to the %s km view around your node"), thousands(int(viewRadiusKm)))
	} else if len(located) > 0 {
		notes.Reset = fmt.Sprintf(i18n.Lookup(lang, "Reset to the %s km view"), thousands(int(viewRadiusKm)))
	}
	return advertGeoJSON(located), len(list) > 0, notes
}

// advertGeoJSON marshals the located adverts as a FeatureCollection. encoding/json escapes HTML
// characters, and the template escapes the attribute again, so a nickname can never break out of
// the data attribute; the client parses it and writes names as text, never as inner HTML.
func advertGeoJSON(located []locatedNode) string {
	list := mapFeatureCollection{Type: "FeatureCollection", Features: make([]mapFeature, 0, len(located))}
	for _, node := range located {
		list.Features = append(list.Features, mapFeature{
			Type:     "Feature",
			ID:       node.number,
			Geometry: mapGeometry{Type: "Point", Coordinates: [2]float64{node.lon, node.lat}},
			Properties: mapProperties{
				Number:     node.number,
				Activity:   node.fresh,
				Name:       node.name,
				Route:      node.route,
				RouteNodes: node.routeNodes,
			},
		})
	}
	raw, err := json.Marshal(list)
	if err != nil { // impossible for these plain values, but never hand a half-written map to the page
		return `{"type":"FeatureCollection","features":[]}`
	}
	return string(raw)
}

// hopRoute builds the probable path an advert travelled: from the sender's advertised position,
// through each hop station that matches a located node's public-key prefix, to the configured base.
// Hop stations are per-hop hashes and node hashes collide, so a match names one node that fits, not
// a proven relay (API-AD-4, D59). Empty hops and hops with no located node are skipped, so the line
// joins only coordinates the nodes chose, never an estimate. It also returns the row numbers of the
// nodes the path passes through, so the client can show just those dots while the line is drawn
// (D64); the base has no advert row, so it is never in that list.
func hopRoute(node locatedNode, located []locatedNode, home *mapPoint) ([][2]float64, []int) {
	route := make([][2]float64, 0, len(node.hops)+2)
	nodes := make([]int, 0, len(node.hops)+1)
	appendPoint := func(point [2]float64) {
		if n := len(route); n > 0 && route[n-1] == point {
			return
		}
		route = append(route, point)
	}
	appendNode := func(number int) {
		for _, seen := range nodes {
			if seen == number {
				return // one dot per node, even if the path revisits it
			}
		}
		nodes = append(nodes, number)
	}
	appendPoint([2]float64{node.lon, node.lat})
	appendNode(node.number)
	for _, hop := range node.hops {
		hop = strings.ToLower(strings.TrimSpace(hop))
		if hop == "" {
			continue // an empty hop slot carries no station
		}
		for _, candidate := range located {
			if candidate.key == node.key {
				continue // the sender is the start of the path, not one of its hops
			}
			if strings.HasPrefix(strings.ToLower(candidate.key), hop) {
				appendPoint([2]float64{candidate.lon, candidate.lat})
				appendNode(candidate.number)
				break // hops are ambiguous: the first (newest heard) matching node stands in
			}
		}
	}
	if home != nil {
		appendPoint([2]float64{home.lon, home.lat})
	}
	if len(route) < 2 {
		return nil, nil // a single point is not a line
	}
	return route, nodes
}
